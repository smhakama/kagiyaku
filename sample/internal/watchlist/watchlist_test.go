package watchlist

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testShop = "http://127.0.0.1:8098"

var testNow = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func testPrograms() Programs {
	return Programs{
		Kind: KindPrograms, Shop: testShop, Version: 3,
		IssuedAt: testNow.Add(-time.Hour), ExpiresAt: testNow.Add(24 * time.Hour),
		Files: map[string]string{"/": HashHex([]byte("<html>")), "/app.js": HashHex([]byte("app"))},
	}
}

func signedPrograms(t *testing.T, p Programs, key ed25519.PrivateKey) Signed {
	t.Helper()
	s, err := Sign(KindPrograms, p, key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerifyProgramsAcceptsListSignedByRoot(t *testing.T) {
	pub, priv := newKey(t)
	got, err := VerifyPrograms(signedPrograms(t, testPrograms(), priv), pub, testShop, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 3 || len(got.Files) != 2 {
		t.Fatalf("中身が違う: %+v", got)
	}
}

func TestVerifyProgramsRejects(t *testing.T) {
	pub, priv := newKey(t)
	_, otherPriv := newKey(t)
	good := signedPrograms(t, testPrograms(), priv)

	tampered := good
	raw, _ := base64.StdEncoding.DecodeString(good.Payload)
	tampered.Payload = base64.StdEncoding.EncodeToString([]byte(strings.Replace(string(raw), `"version":3`, `"version":4`, 1)))
	if tampered.Payload == good.Payload {
		t.Fatal("試験の材料が書き換わっていない")
	}

	expired := testPrograms()
	expired.ExpiresAt = testNow
	noFiles := testPrograms()
	noFiles.Files = nil
	badHash := testPrograms()
	badHash.Files = map[string]string{"/": "abc"}
	wrongKind, err := Sign(KindPubKeys, testPrograms(), priv)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		signed Signed
		shop   string
		want   error
	}{
		{"別の鍵の署名", signedPrograms(t, testPrograms(), otherPriv), testShop, ErrSignature},
		{"中身を書き換えた", tampered, testShop, ErrSignature},
		{"署名が空", Signed{Payload: good.Payload}, testShop, ErrSignature},
		{"別の種類として署名した", wrongKind, testShop, ErrSignature},
		{"別の店の一覧", good, "http://127.0.0.1:9999", ErrShop},
		{"期限が切れた", signedPrograms(t, expired, priv), testShop, ErrExpired},
		{"ファイルが 1 つも無い", signedPrograms(t, noFiles, priv), testShop, ErrFormat},
		{"ハッシュの形が違う", signedPrograms(t, badHash, priv), testShop, ErrFormat},
		{"payload が base64 でない", Signed{Payload: "***", Signature: good.Signature}, testShop, ErrFormat},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := VerifyPrograms(c.signed, pub, c.shop, testNow); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestCheckProgram(t *testing.T) {
	p := testPrograms()
	if err := p.Check("/app.js", []byte("app")); err != nil {
		t.Fatal(err)
	}
	if err := p.Check("/app.js", []byte("app2")); !errors.Is(err, ErrMismatch) {
		t.Fatalf("書き換えたファイル: got %v", err)
	}
	if err := p.Check("/evil.js", []byte("app")); !errors.Is(err, ErrNotListed) {
		t.Fatalf("一覧に無いファイル: got %v", err)
	}
}

type bundleParts struct {
	rootPub   ed25519.PublicKey
	rootPriv  ed25519.PrivateKey
	innerPub  ed25519.PublicKey
	innerPriv ed25519.PrivateKey
	list      PubKeys
	endorse   Endorsement
}

func testBundleParts(t *testing.T) bundleParts {
	t.Helper()
	rootPub, rootPriv := newKey(t)
	innerPub, innerPriv := newKey(t)
	return bundleParts{
		rootPub: rootPub, rootPriv: rootPriv, innerPub: innerPub, innerPriv: innerPriv,
		list: PubKeys{
			Kind: KindPubKeys, Shop: testShop, IssuedAt: testNow.Add(-time.Hour), ExpiresAt: testNow.Add(24 * time.Hour),
			Keys: []Key{{KeyID: "order-2026-12", Purpose: "shipping", PublicKey: base64.StdEncoding.EncodeToString(make([]byte, 32))}},
		},
		endorse: Endorsement{
			Kind: KindEndorsement, Shop: testShop, InnerPublicKey: base64.StdEncoding.EncodeToString(innerPub),
			ExpiresAt: testNow.Add(48 * time.Hour),
		},
	}
}

func (b bundleParts) sign(t *testing.T) PubKeyBundle {
	t.Helper()
	list, err := Sign(KindPubKeys, b.list, b.innerPriv)
	if err != nil {
		t.Fatal(err)
	}
	endorse, err := Sign(KindEndorsement, b.endorse, b.rootPriv)
	if err != nil {
		t.Fatal(err)
	}
	return PubKeyBundle{List: list, Endorsement: endorse}
}

func TestVerifyPubKeysAcceptsListSignedByEndorsedInnerKey(t *testing.T) {
	b := testBundleParts(t)
	got, err := VerifyPubKeys(b.sign(t), b.rootPub, testShop, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := got.Check("order-2026-12", "shipping", b.list.Keys[0].PublicKey); err != nil {
		t.Fatal(err)
	}
	other := base64.StdEncoding.EncodeToString(append(make([]byte, 31), 1))
	if err := got.Check("order-2026-12", "shipping", other); !errors.Is(err, ErrMismatch) {
		t.Fatalf("すり替えた公開鍵: got %v", err)
	}
	if err := got.Check("order-2027-01", "shipping", b.list.Keys[0].PublicKey); !errors.Is(err, ErrNotListed) {
		t.Fatalf("一覧に無い鍵の名前: got %v", err)
	}
	if err := got.Check("order-2026-12", "billing", b.list.Keys[0].PublicKey); !errors.Is(err, ErrNotListed) {
		t.Fatalf("用途が違う: got %v", err)
	}
}

func TestVerifyPubKeysRejects(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, b *bundleParts)
		want   error
	}{
		{"認めていない内側の鍵で署名した一覧", func(t *testing.T, b *bundleParts) { _, b.innerPriv = newKey(t) }, ErrSignature},
		{"人の鍵でない鍵が認めた", func(t *testing.T, b *bundleParts) { _, b.rootPriv = newKey(t) }, ErrSignature},
		{"認めた期限が切れた", func(_ *testing.T, b *bundleParts) { b.endorse.ExpiresAt = testNow.Add(-time.Second) }, ErrExpired},
		{"一覧の期限が切れた", func(_ *testing.T, b *bundleParts) { b.list.ExpiresAt = testNow.Add(-time.Second) }, ErrExpired},
		{"別の店のために認めた鍵", func(_ *testing.T, b *bundleParts) { b.endorse.Shop = "http://other.example" }, ErrShop},
		{"別の店の一覧", func(_ *testing.T, b *bundleParts) { b.list.Shop = "http://other.example" }, ErrShop},
		{"鍵が 1 つも無い", func(_ *testing.T, b *bundleParts) { b.list.Keys = nil }, ErrFormat},
		{"公開鍵の長さが違う", func(_ *testing.T, b *bundleParts) { b.list.Keys[0].PublicKey = "AAAA" }, ErrFormat},
		{"内側の公開鍵の形が違う", func(_ *testing.T, b *bundleParts) { b.endorse.InnerPublicKey = "AAAA" }, ErrFormat},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := testBundleParts(t)
			c.change(t, &b)
			if _, err := VerifyPubKeys(b.sign(t), b.rootPub, testShop, testNow); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

// 人の鍵で署名した一覧を、公開鍵の一覧として通さない (鍵を 2 つに分けた意味が無くなるため)。
func TestVerifyPubKeysRejectsListSignedByRootKey(t *testing.T) {
	b := testBundleParts(t)
	bundle := b.sign(t)
	list, err := Sign(KindPubKeys, b.list, b.rootPriv)
	if err != nil {
		t.Fatal(err)
	}
	bundle.List = list
	if _, err := VerifyPubKeys(bundle, b.rootPub, testShop, testNow); !errors.Is(err, ErrSignature) {
		t.Fatalf("got %v", err)
	}
}

func TestCollectFilesMapsWebDirToURLPaths(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "<html>")
	write("app.js", "app")
	write("seal.mjs", "seal")
	write("style.css", "css")
	write("watch.mjs", "watch")
	write("watch-verify.mjs", "verify")
	write("node_modules/@hpke/core/esm/mod.js", "core")
	write("node_modules/@hpke/core/esm/src/a.js", "a")
	write("node_modules/@hpke/core/esm/mod.d.ts", "types")
	write("node_modules/@hpke/common/esm/mod.js", "common")
	write("node_modules/@hpke/core/script/mod.js", "cjs")
	write("package.json", "{}")

	files, err := CollectFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"/": HashHex([]byte("<html>")), "/app.js": HashHex([]byte("app")), "/seal.mjs": HashHex([]byte("seal")),
		"/style.css":                      HashHex([]byte("css")),
		"/watch.mjs":                      HashHex([]byte("watch")),
		"/watch-verify.mjs":               HashHex([]byte("verify")),
		"/vendor/@hpke/core/esm/mod.js":   HashHex([]byte("core")),
		"/vendor/@hpke/core/esm/src/a.js": HashHex([]byte("a")),
		"/vendor/@hpke/common/esm/mod.js": HashHex([]byte("common")),
	}
	if len(files) != len(want) {
		t.Fatalf("件数が違う: got %d (%v), want %d", len(files), files, len(want))
	}
	for path, hash := range want {
		if files[path] != hash {
			t.Errorf("%s: got %q, want %q", path, files[path], hash)
		}
	}
}

func TestCollectFilesFailsWhenScreenFileIsMissing(t *testing.T) {
	if _, err := CollectFiles(t.TempDir()); err == nil {
		t.Fatal("画面のファイルが無いのに、一覧ができた")
	}
}

func TestKeyFileRoundTripAndMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "root.key")
	pub, err := GenerateKeyFile(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("鍵のファイルの権限: %v", info.Mode().Perm())
	}
	priv, err := LoadKeyFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !pub.Equal(priv.Public()) {
		t.Fatal("読み戻した鍵が違う")
	}
	if _, err := GenerateKeyFile(path); err == nil {
		t.Fatal("すでにある鍵を上書きした")
	}
}

func TestPageConfigValidatesKeyAndReceivers(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	good := PageConfig{RootPublicKey: key, Receivers: []string{"http://127.0.0.1:8099", "https://report.example"}}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	module, err := PageConfigModule(good)
	want := `export default {"root_public_key":"` + key + `","receivers":["http://127.0.0.1:8099","https://report.example"]};` + "\n"
	if err != nil || string(module) != want {
		t.Fatalf("配る形が期待と違う: %q %v", module, err)
	}
	bad := map[string]PageConfig{
		"鍵が短い":          {RootPublicKey: base64.StdEncoding.EncodeToString(make([]byte, 31)), Receivers: good.Receivers},
		"鍵が base64 でない": {RootPublicKey: "***", Receivers: good.Receivers},
		"受け口が 1 つ":      {RootPublicKey: key, Receivers: good.Receivers[:1]},
		"受け口が同じもの 2 つ":  {RootPublicKey: key, Receivers: []string{"http://a", "http://a"}},
		"受け口に空白":        {RootPublicKey: key, Receivers: []string{"http://a", "http://b 'unsafe-inline'"}},
		"受け口に区切り":       {RootPublicKey: key, Receivers: []string{"http://a", "http://b;script-src *"}},
		"受け口に道":         {RootPublicKey: key, Receivers: []string{"http://a", "http://b/x"}},
		"受け口が http でない": {RootPublicKey: key, Receivers: []string{"http://a", "data:x"}},
	}
	for name, config := range bad {
		if err := config.Validate(); !errors.Is(err, ErrFormat) {
			t.Errorf("%s: got %v", name, err)
		}
		if _, err := PageConfigModule(config); err == nil {
			t.Errorf("%s: 配る形を作れた", name)
		}
	}
}
