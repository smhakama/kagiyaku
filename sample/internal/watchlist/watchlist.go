// Package watchlist は、見守りの「正しい一覧」を作り、署名し、確かめる。
// 一覧は 2 つある。プログラムの一覧は人の鍵で、公開鍵の一覧は内側の鍵で署名する。
// 内側の鍵は、人の鍵が期限を付けて認める。
//
// 検討中の見本であり、専門家の点検を受けていない。見本では、署名の鍵をファイルに置く (取り出せない置き場は示さない)。
// spec: docs/spec/design-skeleton.md §10.2・§10.3
package watchlist

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	KindPrograms    = "programs"
	KindPubKeys     = "pubkeys"
	KindEndorsement = "endorsement"

	// 署名する文字列の頭に付ける。種類の違う一覧に、署名を使い回せないようにする。
	signaturePrefix = "kagiyaku-watch/v1/"
	hpkeKeyBytes    = 32
)

var (
	ErrSignature = errors.New("watchlist: 署名が合わない")
	ErrExpired   = errors.New("watchlist: 期限が切れている")
	ErrShop      = errors.New("watchlist: 別の店の一覧")
	ErrFormat    = errors.New("watchlist: 形が正しくない")
	ErrMismatch  = errors.New("watchlist: 一覧と食い違う")
	ErrNotListed = errors.New("watchlist: 一覧に無い")

	hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// 受け口の宛先は、読み込みの制限 (CSP) の頭に入るので、決まった形だけを通す。
	receiverPattern = regexp.MustCompile(`^https?://[A-Za-z0-9.\-]{1,200}(:[0-9]{1,5})?$`)

	// 画面のファイルと、配る道の対応。外向きのサーバー (internal/outer の Handler) と同じにしておく。
	screenFiles = map[string]string{
		"/": "index.html", "/app.js": "app.js", "/seal.mjs": "seal.mjs", "/style.css": "style.css",
		"/watch.mjs": "watch.mjs", "/watch-verify.mjs": "watch-verify.mjs",
	}
	vendorDirs = []string{"core/esm", "common/esm"}
)

// Signed は、署名の付いた一覧。Payload は、署名した JSON のバイト列を base64 にしたもの。
// バイト列そのものに署名するので、JSON の書き方をそろえる決まりは要らない。
type Signed struct {
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
}

// Programs は、プログラムの一覧。Files は、配る道ごとの SHA-256 (16 進)。
type Programs struct {
	Kind      string            `json:"kind"`
	Shop      string            `json:"shop"`
	Version   int               `json:"version"`
	IssuedAt  time.Time         `json:"issued_at"`
	ExpiresAt time.Time         `json:"expires_at"`
	Files     map[string]string `json:"files"`
}

// Key は、封をするための公開鍵の 1 つ。
type Key struct {
	KeyID     string `json:"key_id"`
	Purpose   string `json:"purpose"`
	PublicKey string `json:"public_key"`
}

// PubKeys は、公開鍵の一覧。
type PubKeys struct {
	Kind      string    `json:"kind"`
	Shop      string    `json:"shop"`
	IssuedAt  time.Time `json:"issued_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Keys      []Key     `json:"keys"`
}

// Endorsement は、人の鍵が「内側の署名の鍵を、この期限まで認める」と書いたもの。
type Endorsement struct {
	Kind           string    `json:"kind"`
	Shop           string    `json:"shop"`
	InnerPublicKey string    `json:"inner_public_key"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// PubKeyBundle は、公開鍵の一覧と、それに署名した内側の鍵を認める書き付けの組。
type PubKeyBundle struct {
	List        Signed `json:"list"`
	Endorsement Signed `json:"endorsement"`
}

// HashHex は、SHA-256 を 16 進で返す。
func HashHex(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func message(kind string, payload []byte) []byte {
	return append([]byte(signaturePrefix+kind+"\n"), payload...)
}

// Sign は、payload を JSON にして署名する。
func Sign(kind string, payload any, key ed25519.PrivateKey) (Signed, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Signed{}, err
	}
	return Signed{
		Payload:   base64.StdEncoding.EncodeToString(raw),
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, message(kind, raw))),
	}, nil
}

// open は、署名を確かめてから中身を読む。確かめる前の中身は、使わない。
func open(kind string, signed Signed, key ed25519.PublicKey, out any) error {
	raw, err := base64.StdEncoding.DecodeString(signed.Payload)
	if err != nil {
		return fmt.Errorf("%w: payload", ErrFormat)
	}
	sig, err := base64.StdEncoding.DecodeString(signed.Signature)
	if err != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, message(kind, raw), sig) { // 守り:署名を確かめる
		return ErrSignature
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%w: %v", ErrFormat, err)
	}
	return nil
}

func checkCommon(kind, wantKind, shop, wantShop string, expiresAt, now time.Time) error {
	if kind != wantKind {
		return fmt.Errorf("%w: 種類が %q", ErrFormat, kind)
	}
	if shop != wantShop { // 守り:別の店の一覧を通さない
		return ErrShop
	}
	if !now.Before(expiresAt) { // 守り:期限が切れた一覧を通さない
		return ErrExpired
	}
	return nil
}

// VerifyPrograms は、人の鍵の署名・店・期限・形を確かめて、プログラムの一覧を返す。
func VerifyPrograms(signed Signed, root ed25519.PublicKey, shop string, now time.Time) (Programs, error) {
	var p Programs
	if err := open(KindPrograms, signed, root, &p); err != nil {
		return Programs{}, err
	}
	if err := checkCommon(p.Kind, KindPrograms, p.Shop, shop, p.ExpiresAt, now); err != nil {
		return Programs{}, err
	}
	if len(p.Files) == 0 || p.Version < 1 {
		return Programs{}, fmt.Errorf("%w: ファイルか版が無い", ErrFormat)
	}
	for path, hash := range p.Files {
		if !strings.HasPrefix(path, "/") || !hashPattern.MatchString(hash) {
			return Programs{}, fmt.Errorf("%w: %q", ErrFormat, path)
		}
	}
	return p, nil
}

// Check は、届いた中身を一覧と比べる。
func (p Programs) Check(path string, body []byte) error {
	want, ok := p.Files[path]
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotListed, path)
	}
	if HashHex(body) != want { // 守り:ハッシュを比べる
		return fmt.Errorf("%w: %s", ErrMismatch, path)
	}
	return nil
}

// VerifyPubKeys は、人の鍵が認めた内側の鍵で、公開鍵の一覧の署名を確かめる。
func VerifyPubKeys(bundle PubKeyBundle, root ed25519.PublicKey, shop string, now time.Time) (PubKeys, error) {
	var e Endorsement
	if err := open(KindEndorsement, bundle.Endorsement, root, &e); err != nil {
		return PubKeys{}, err
	}
	if err := checkCommon(e.Kind, KindEndorsement, e.Shop, shop, e.ExpiresAt, now); err != nil {
		return PubKeys{}, err
	}
	inner, err := base64.StdEncoding.DecodeString(e.InnerPublicKey)
	if err != nil || len(inner) != ed25519.PublicKeySize {
		return PubKeys{}, fmt.Errorf("%w: 内側の公開鍵", ErrFormat)
	}
	var list PubKeys
	if err := open(KindPubKeys, bundle.List, ed25519.PublicKey(inner), &list); err != nil {
		return PubKeys{}, err
	}
	if err := checkCommon(list.Kind, KindPubKeys, list.Shop, shop, list.ExpiresAt, now); err != nil {
		return PubKeys{}, err
	}
	if len(list.Keys) == 0 {
		return PubKeys{}, fmt.Errorf("%w: 鍵が無い", ErrFormat)
	}
	for _, key := range list.Keys {
		raw, err := base64.StdEncoding.DecodeString(key.PublicKey)
		if err != nil || len(raw) != hpkeKeyBytes || key.KeyID == "" || key.Purpose == "" {
			return PubKeys{}, fmt.Errorf("%w: 鍵 %q", ErrFormat, key.KeyID)
		}
	}
	return list, nil
}

// Check は、届いた公開鍵を一覧と比べる。
func (l PubKeys) Check(keyID, purpose, publicKey string) error {
	for _, key := range l.Keys {
		if key.KeyID != keyID || key.Purpose != purpose {
			continue
		}
		if key.PublicKey != publicKey { // 守り:公開鍵を比べる
			return fmt.Errorf("%w: 公開鍵 %s", ErrMismatch, keyID)
		}
		return nil
	}
	return fmt.Errorf("%w: 公開鍵 %s (%s)", ErrNotListed, keyID, purpose)
}

// PageConfigPath は、画面に入れる検査の設定を配る道。プログラムの一覧に載せる。
const PageConfigPath = "/watch-config.mjs"

// NoPageConfigModule は、見守りを入れていない置き場で配る、「設定なし」のプログラム。
const NoPageConfigModule = "export default null;\n"

// PageConfig は、画面に入れる検査の設定。元になる公開鍵 (人の鍵の公開鍵) と、知らせの受け口の宛先。
// 画面と一緒に配るので、画面ごと替えられると、設定ごと替えられる (docs/spec/design-skeleton.md §10.2)。
type PageConfig struct {
	RootPublicKey string   `json:"root_public_key"`
	Receivers     []string `json:"receivers"`
}

// Validate は、設定の形を確かめる。
func (c PageConfig) Validate() error {
	raw, err := base64.StdEncoding.DecodeString(c.RootPublicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return fmt.Errorf("%w: 人の公開鍵", ErrFormat)
	}
	distinct := map[string]bool{}
	for _, receiver := range c.Receivers {
		if !receiverPattern.MatchString(receiver) { // 守り:受け口の宛先の形
			return fmt.Errorf("%w: 受け口の宛先", ErrFormat)
		}
		distinct[receiver] = true
	}
	if len(distinct) < 2 { // 守り:画面の検査の受け口は 2 つ以上
		return fmt.Errorf("%w: 知らせの受け口は、別々のものを 2 つ以上にする", ErrFormat)
	}
	return nil
}

// PageConfigModule は、設定を、画面が読み込むプログラム (JavaScript の module) の形にする。
// 配る側 (internal/outer) と、一覧に署名する側 (cmd/watchsign) が、同じバイト列を作るために、ここに置く。
func PageConfigModule(c PageConfig) ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	return []byte("export default " + string(raw) + ";\n"), nil
}

// CollectFiles は、画面のファイルの場所から、配る道ごとのハッシュを作る。
// 外の部品 (HPKE) は、画面が読み込む esm のフォルダの .js だけを入れる。
func CollectFiles(webDir string) (map[string]string, error) {
	files := map[string]string{}
	for urlPath, name := range screenFiles {
		raw, err := os.ReadFile(filepath.Join(webDir, name))
		if err != nil {
			return nil, err
		}
		files[urlPath] = HashHex(raw)
	}
	vendorRoot := filepath.Join(webDir, "node_modules", "@hpke")
	for _, dir := range vendorDirs {
		root := filepath.Join(vendorRoot, filepath.FromSlash(dir))
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".js") {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(vendorRoot, path)
			if err != nil {
				return err
			}
			files["/vendor/@hpke/"+filepath.ToSlash(rel)] = HashHex(raw)
			return nil
		})
		if errors.Is(err, fs.ErrNotExist) {
			continue // 部品を取得していない置き場。画面は動かないが、一覧は作れる。
		}
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// GenerateKeyFile は、署名の鍵を作ってファイルに置く。すでにあれば、上書きしない。
func GenerateKeyFile(path string) (ed25519.PublicKey, error) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(priv.Seed()) + "\n"); err != nil {
		f.Close()
		return nil, err
	}
	return pub, f.Close()
}

// LoadKeyFile は、署名の鍵を読む。
func LoadKeyFile(path string) (ed25519.PrivateKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("%w: 署名の鍵のファイル", ErrFormat)
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
