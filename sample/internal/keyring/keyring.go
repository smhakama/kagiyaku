// Package keyring は、配送の鍵を月ごとに作り、使い、捨てる。
// 注文用の鍵 (端末が封をする) と、発送用の鍵 (発送のときに封をし直す) を分ける。
//
// 見本の限界: 鍵を捨てる処理は、ファイルを消すだけである。記憶装置やバックアップに残った写しは消えない。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §4・§5.2
package keyring

import (
	"bytes"
	"crypto/hpke"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"sealedcheckout.example/sample/internal/envelope"
)

// Kind は鍵の種類。鍵の名前の前半になる。
type Kind string

const (
	KindOrder Kind = "order"
	KindShip  Kind = "ship"

	monthLayout   = "200601"
	destroyedFile = "destroyed.jsonl"
	tmpPattern    = ".key-*"
	// recordTmpPattern は、捨てた記録を書き直すときの、書きかけの名前。
	recordTmpPattern = ".destroyed-*"
	// leftoverAge は、書きかけを「前の回の残り」と見なすまでの時間。
	leftoverAge = time.Hour
	// MaxRetentionDays は、日数の打ち間違いを断るための上限。
	MaxRetentionDays = 3650
)

var (
	namePattern = regexp.MustCompile(`^(order|ship)-([0-9]{6})$`)

	ErrNoKey     = errors.New("keyring: その名前の鍵が無い")
	ErrDestroyed = errors.New("keyring: その鍵は捨ててある")
	ErrInUse     = errors.New("keyring: 今月か先の月の鍵は捨てない")
	ErrCorrupt   = errors.New("keyring: 鍵か、捨てた記録の形が正しくない")
	ErrOldLayout = errors.New("keyring: 第 1 段の見本の鍵 (current.json) が残っている。引き継がないので、鍵と封の置き場を消してから始める")
	ErrBadDays   = errors.New("keyring: 日数が正しくない")
)

type storedKey struct {
	KeyID      string `json:"key_id"`
	PrivateKey string `json:"private_key"`
	// Created は、鍵を作った時刻。封の保管場所が、この鍵より前からあるかを確かめるために使う。
	Created string `json:"created,omitempty"`
}

type destroyedRecord struct {
	KeyID string `json:"key_id"`
	Time  string `json:"time"`
}

// Ring は鍵の置き場。1 つの鍵に 1 つのファイル。
type Ring struct {
	dir string
	now func() time.Time
	// record は、鍵を捨てたことを記録する。試験で、書けない場合を作るために差し替えられる。
	record func(name string) error
}

func New(dir string, now func() time.Time) (*Ring, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("keyring: 置き場を作れない: %w", err)
	}
	// 置き場を作ったことを、親の置き場に書き切る (親より上を作った場合は見ていない)。
	// 前の回に書き切れなかった場合もあるので、毎回行う。
	if err := syncDir(filepath.Dir(dir)); err != nil {
		return nil, err
	}
	_, err := os.Stat(filepath.Join(dir, "current.json"))
	if err == nil {
		return nil, ErrOldLayout
	}
	if !errors.Is(err, os.ErrNotExist) { // 守り:第 1 段の鍵を調べられなければ始めない
		return nil, fmt.Errorf("keyring: 第 1 段の鍵が残っていないかを調べられない: %w", err)
	}
	// 前に途中で止まったときの書きかけ (秘密鍵の写し) を消す。いま書いている最中のものは消さない。
	leftovers, err := tempFiles(dir, tmpPattern, recordTmpPattern)
	if err != nil {
		return nil, err
	}
	for _, path := range leftovers {
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) || (err == nil && time.Since(info.ModTime()) < leftoverAge) { // 守り:新しい書きかけは消さない
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("keyring: 書きかけを消せない: %w", err)
		}
	}
	ring := &Ring{dir: dir, now: now}
	ring.record = ring.recordDestroyed
	return ring, nil
}

// Parse は鍵の名前を、種類と月の初めの時刻に分ける。
func Parse(name string, loc *time.Location) (Kind, time.Time, error) {
	m := namePattern.FindStringSubmatch(name)
	if m == nil { // 守り:鍵の名前の形
		return "", time.Time{}, ErrNoKey
	}
	month, err := time.ParseInLocation(monthLayout, m[2], loc)
	if err != nil {
		return "", time.Time{}, ErrNoKey
	}
	return Kind(m[1]), month, nil
}

// IsShipKey は、発送用の鍵の名前かを返す。
func IsShipKey(name string) bool {
	kind, _, err := Parse(name, time.UTC)
	return err == nil && kind == KindShip
}

// IsOrderKey は、注文用の鍵の名前かを返す。
func IsOrderKey(name string) bool {
	kind, _, err := Parse(name, time.UTC)
	return err == nil && kind == KindOrder
}

// IsPast は、鍵の月が今の月より前かを返す。
func IsPast(name string, now time.Time) (bool, error) {
	_, month, err := Parse(name, now.Location())
	if err != nil {
		return false, err
	}
	return !now.Before(month.AddDate(0, 1, 0)), nil
}

// ValidDays は、店が決める日数として受け付ける範囲かを返す。
func ValidDays(days int) bool { return days >= 1 && days <= MaxRetentionDays }

// ShipKeyDue は、発送用の鍵を捨ててよい時期かを返す。日数は、鍵の月の末日から数える。
func ShipKeyDue(name string, days int, now time.Time) (bool, error) {
	kind, month, err := Parse(name, now.Location())
	if err != nil {
		return false, err
	}
	if kind != KindShip {
		return false, ErrNoKey
	}
	if !ValidDays(days) {
		return false, ErrBadDays
	}
	return !now.Before(month.AddDate(0, 1, days)), nil
}

func (r *Ring) path(name string) string { return filepath.Join(r.dir, name+".json") }

// Now は、この置き場が使う時計の今の時刻。
func (r *Ring) Now() time.Time { return r.now() }

// destroyed は、捨てた鍵の名前を返す。記録を読めないときは、鍵を使わせない。
func (r *Ring) destroyed() (map[string]bool, error) {
	raw, err := os.ReadFile(filepath.Join(r.dir, destroyedFile))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("keyring: 捨てた記録を読めない: %w", err)
	}
	names := map[string]bool{}
	for line := range bytes.Lines(raw) {
		var rec destroyedRecord
		if json.Unmarshal(line, &rec) != nil || !namePattern.MatchString(rec.KeyID) || !bytes.HasSuffix(line, []byte("\n")) {
			return nil, fmt.Errorf("%w: %s", ErrCorrupt, destroyedFile)
		}
		names[rec.KeyID] = true
	}
	return names, nil
}

// IsDestroyed は、その名前の鍵を、捨てたと記録してあるかを返す。
func (r *Ring) IsDestroyed(name string) (bool, error) {
	gone, err := r.destroyed()
	return gone[name], err
}

// PrivateKey は、名前の鍵を返す。名前は封に書かれて外から来るので、信用しない。
func (r *Ring) PrivateKey(name string) (hpke.PrivateKey, error) {
	if _, _, err := Parse(name, time.UTC); err != nil {
		return nil, err
	}
	gone, err := r.destroyed()
	if err != nil {
		return nil, err
	}
	if gone[name] { // 守り:捨てた鍵を使わない
		return nil, fmt.Errorf("%w: %s", ErrDestroyed, name)
	}
	raw, err := os.ReadFile(r.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoKey
	}
	if err != nil {
		return nil, fmt.Errorf("keyring: 鍵を読めない: %w", err)
	}
	var stored storedKey
	if json.Unmarshal(raw, &stored) != nil || stored.KeyID != name { // 守り:鍵の名前の一致
		return nil, ErrCorrupt
	}
	rawKey, err := base64.StdEncoding.DecodeString(stored.PrivateKey)
	if err != nil {
		return nil, ErrCorrupt
	}
	return envelope.ParsePrivateKey(rawKey)
}

// Created は、その名前の鍵を作った時刻を返す。書いていない鍵と、読めない鍵は、ErrCorrupt を返す。
func (r *Ring) Created(name string) (time.Time, error) {
	raw, err := os.ReadFile(r.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return time.Time{}, ErrNoKey
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("keyring: 鍵を読めない: %w", err)
	}
	var stored storedKey
	if json.Unmarshal(raw, &stored) != nil || stored.KeyID != name {
		return time.Time{}, ErrCorrupt
	}
	created, err := time.Parse(time.RFC3339, stored.Created)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: 鍵を作った時刻が無い", ErrCorrupt)
	}
	return created, nil
}

// Current は、今月の鍵の名前と公開鍵を返す。まだ無ければ作る。
func (r *Ring) Current(kind Kind) (string, []byte, error) {
	name := string(kind) + "-" + r.now().Format(monthLayout)
	priv, err := r.PrivateKey(name)
	if errors.Is(err, ErrNoKey) {
		if err := r.create(name); err != nil {
			return "", nil, err
		}
		priv, err = r.PrivateKey(name)
	}
	if err != nil {
		return "", nil, err
	}
	// 鍵を置いたことを書き切ってから渡す。別のプログラムが作った直後の鍵で封をして、鍵だけ失うことを避ける。
	if err := r.sync(); err != nil {
		return "", nil, err
	}
	return name, priv.PublicKey().Bytes(), nil
}

// ShipKey は、いま発送する注文の封をし直すための、今月の発送用の鍵を返す。
func (r *Ring) ShipKey() (string, []byte, error) { return r.Current(KindShip) }

func (r *Ring) create(name string) error {
	priv, _, err := envelope.GenerateKey()
	if err != nil {
		return err
	}
	rawKey, err := priv.Bytes()
	if err != nil {
		return err
	}
	created := r.now().UTC().Format(time.RFC3339)
	raw, err := json.Marshal(storedKey{KeyID: name, PrivateKey: base64.StdEncoding.EncodeToString(rawKey), Created: created})
	if err != nil {
		return err
	}
	// 別の名前で書き終えてから、鍵の名前を付ける。CreateTemp は、持ち主だけが読める権限で作る。
	tmp, err := os.CreateTemp(r.dir, tmpPattern)
	if err != nil {
		return fmt.Errorf("keyring: 鍵を書けない: %w", err)
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(raw)
	if err := errors.Join(writeErr, tmp.Sync(), tmp.Close()); err != nil {
		return fmt.Errorf("keyring: 鍵を書けない: %w", err)
	}
	// Link は、鍵がすでにあれば失敗する。別のプログラムが先に作っていれば、そちらを使う。
	if err := os.Link(tmp.Name(), r.path(name)); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("keyring: 鍵を置けない: %w", err)
	}
	return r.sync()
}

// Names は、置いてある鍵の名前を、名前の順に返す。捨てたと記録したのに消し残した鍵も含む。
func (r *Ring) Names() ([]string, error) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return nil, fmt.Errorf("keyring: 置き場を読めない: %w", err)
	}
	var names []string
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".json")
		if ok && namePattern.MatchString(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// Destroy は鍵を捨てる。戻せない。捨ててよい時期かは、呼ぶ側 (keydrop) が確かめる。
// 記録を先に書く。途中で止まっても、その鍵は使えず、もう一度行えば消える。
func (r *Ring) Destroy(name string) error {
	past, err := IsPast(name, r.now())
	if err != nil {
		return err
	}
	if !past { // 守り:今月の鍵を捨てない
		return fmt.Errorf("%w: %s", ErrInUse, name)
	}
	if _, err := os.Stat(r.path(name)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNoKey
		}
		return fmt.Errorf("keyring: 鍵を調べられない: %w", err)
	}
	gone, err := r.destroyed()
	if err != nil {
		return err
	}
	if !gone[name] {
		if err := r.record(name); err != nil { // 守り:記録が書けなければ消さない
			return err
		}
	}
	if err := r.removeCopies(name); err != nil {
		return err
	}
	if err := os.Remove(r.path(name)); err != nil { // 守り:鍵のファイルを消す
		return fmt.Errorf("keyring: 鍵を消せない: %w", err)
	}
	return r.sync()
}

// tempFiles は、置き場にある書きかけのファイルを返す。patterns は CreateTemp に渡す形 ("前半*")。
// 置き場の名前に記号があっても動くように、名前の前半を自分で比べる。
func tempFiles(dir string, patterns ...string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("keyring: 置き場を読めない: %w", err)
	}
	var paths []string
	for _, entry := range entries {
		for _, pattern := range patterns {
			if strings.HasPrefix(entry.Name(), strings.TrimSuffix(pattern, "*")) {
				paths = append(paths, filepath.Join(dir, entry.Name()))
			}
		}
	}
	return paths, nil
}

// removeCopies は、途中で止まったときに残った、その鍵の書きかけの写しを消す。
func (r *Ring) removeCopies(name string) error {
	paths, err := tempFiles(r.dir, tmpPattern)
	if err != nil {
		return err
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("keyring: 書きかけを読めない: %w", err)
		}
		var stored storedKey
		if json.Unmarshal(raw, &stored) != nil || stored.KeyID != name {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("keyring: 書きかけを消せない: %w", err)
		}
	}
	return nil
}

// recordDestroyed は、捨てた記録に 1 行を足す。記録の全体を別の名前で書き終えてから、置き換える。
// 途中で止まっても、記録は前のままか、足した後かのどちらかになる (書きかけの行が残らない)。
func (r *Ring) recordDestroyed(name string) error {
	line, err := json.Marshal(destroyedRecord{KeyID: name, Time: r.now().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	path := filepath.Join(r.dir, destroyedFile)
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("keyring: 捨てた記録を読めない: %w", err)
	}
	tmp, err := os.CreateTemp(r.dir, recordTmpPattern)
	if err != nil {
		return fmt.Errorf("keyring: 捨てた記録を書けない: %w", err)
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(append(append(raw, line...), '\n'))
	if err := errors.Join(writeErr, tmp.Sync(), tmp.Close()); err != nil {
		return fmt.Errorf("keyring: 捨てた記録を書けない: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("keyring: 捨てた記録を書けない: %w", err)
	}
	return r.sync()
}

// sync は、ファイルを置いたこと・消したことを、置き場ごと記憶装置に書き切る。
func (r *Ring) sync() error { return syncDir(r.dir) }

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("keyring: 置き場を開けない: %w", err)
	}
	if err := errors.Join(d.Sync(), d.Close()); err != nil {
		return fmt.Errorf("keyring: 置き場を書き切れない: %w", err)
	}
	return nil
}
