package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"kagiyaku.example/sample/internal/watchlist"
)

const shop = "http://127.0.0.1:8098"

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) (dir, keyPath string, pub ed25519.PublicKey) {
	t.Helper()
	dir = t.TempDir()
	keyPath = filepath.Join(dir, "root.key")
	if err := run([]string{"keygen", "-key", keyPath}); err != nil {
		t.Fatal(err)
	}
	key, err := watchlist.LoadKeyFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	return dir, keyPath, key.Public().(ed25519.PublicKey)
}

func TestProgramsListVerifiesWithRootKey(t *testing.T) {
	dir, keyPath, pub := setup(t)
	web := filepath.Join(dir, "web")
	if err := os.MkdirAll(web, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "app.js", "seal.mjs", "style.css", "watch.mjs", "watch-verify.mjs"} {
		if err := os.WriteFile(filepath.Join(web, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out", "programs.json")
	if err := run([]string{"programs", "-key", keyPath, "-web", web, "-shop", shop, "-version", "7", "-days", "30", "-out", out}); err != nil {
		t.Fatal(err)
	}
	var signed watchlist.Signed
	readJSON(t, out, &signed)
	list, err := watchlist.VerifyPrograms(signed, pub, shop, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if list.Version != 7 || list.Check("/app.js", []byte("app.js")) != nil || list.Check("/", []byte("index.html")) != nil {
		t.Fatalf("一覧の中身が違う: %+v", list)
	}
	if _, err := watchlist.VerifyPrograms(signed, pub, shop, time.Now().AddDate(0, 0, 31)); err == nil {
		t.Fatal("期限の後も通った")
	}
}

func TestEndorseAndRegistry(t *testing.T) {
	dir, keyPath, pub := setup(t)
	innerPub, innerPriv, _ := ed25519.GenerateKey(nil)
	out := filepath.Join(dir, "endorsement.json")
	if err := run([]string{"endorse", "-key", keyPath, "-shop", shop, "-inner-pub", base64.StdEncoding.EncodeToString(innerPub), "-days", "40", "-out", out}); err != nil {
		t.Fatal(err)
	}
	var endorsement watchlist.Signed
	readJSON(t, out, &endorsement)
	list, err := watchlist.Sign(watchlist.KindPubKeys, watchlist.PubKeys{
		Kind: watchlist.KindPubKeys, Shop: shop, ExpiresAt: time.Now().Add(time.Hour),
		Keys: []watchlist.Key{{KeyID: "k", Purpose: "shipping", PublicKey: base64.StdEncoding.EncodeToString(make([]byte, 32))}},
	}, innerPriv)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := watchlist.VerifyPubKeys(watchlist.PubKeyBundle{List: list, Endorsement: endorsement}, pub, shop, time.Now()); err != nil {
		t.Fatalf("認めた内側の鍵の一覧を確かめられない: %v", err)
	}

	regPath := filepath.Join(dir, "registry.json")
	if err := run([]string{"registry", "-key", keyPath, "-shop", shop, "-receivers", "http://127.0.0.1:1", "-out", regPath}); err == nil {
		t.Fatal("受け口が 1 つの登録簿を作った")
	}
	if err := run([]string{"registry", "-key", keyPath, "-shop", shop, "-receivers", "http://127.0.0.1:1,http://127.0.0.1:1", "-out", regPath}); err == nil {
		t.Fatal("同じ受け口を 2 回書いた登録簿を、断らなかった")
	}
	if err := run([]string{"registry", "-key", keyPath, "-shop", shop, "-receivers", "http://127.0.0.1:1,", "-out", regPath}); err == nil {
		t.Fatal("空の受け口を、1 つと数えた")
	}
	if err := run([]string{"registry", "-key", keyPath, "-shop", shop, "-receivers", "http://127.0.0.1:1,http://127.0.0.1:2", "-out", regPath}); err != nil {
		t.Fatal(err)
	}
	var reg Registry
	readJSON(t, regPath, &reg)
	if got := reg.Shops[shop]; got.RootPublicKey != base64.StdEncoding.EncodeToString(pub) || len(got.Receivers) != 2 {
		t.Fatalf("登録簿の中身が違う: %+v", reg)
	}
}

func TestRefusesBadArgs(t *testing.T) {
	dir, keyPath, _ := setup(t)
	out := filepath.Join(dir, "x.json")
	cases := map[string][]string{
		"命令が無い":    {},
		"知らない命令":   {"sign", "-key", keyPath},
		"鍵の指定が無い":  {"programs", "-shop", shop, "-days", "1", "-out", out},
		"期限が無い":    {"programs", "-key", keyPath, "-shop", shop, "-out", out},
		"期限が長すぎる":  {"endorse", "-key", keyPath, "-shop", shop, "-inner-pub", base64.StdEncoding.EncodeToString(make([]byte, 32)), "-days", "401", "-out", out},
		"内側の公開鍵の形": {"endorse", "-key", keyPath, "-shop", shop, "-inner-pub", "AAAA", "-days", "1", "-out", out},
		"余った引数":    {"pubkey", "-key", keyPath, "extra"},
		"鍵を作り直さない": {"keygen", "-key", keyPath},
	}
	for name, args := range cases {
		if err := run(args); err == nil {
			t.Errorf("%s: 断らなかった", name)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("断ったのに、ファイルを出した")
	}
}

func TestPageConfigIsListedInProgramsAsServedModule(t *testing.T) {
	dir, keyPath, pub := setup(t)
	web := filepath.Join(dir, "web")
	if err := os.MkdirAll(web, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "app.js", "seal.mjs", "style.css", "watch.mjs", "watch-verify.mjs"} {
		if err := os.WriteFile(filepath.Join(web, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	configPath := filepath.Join(dir, "page-config.json")
	if err := run([]string{"page-config", "-key", keyPath, "-receivers", "http://127.0.0.1:1", "-out", configPath}); err == nil {
		t.Fatal("受け口が 1 つの設定を作れた")
	}
	if err := run([]string{"page-config", "-key", keyPath, "-receivers", "http://127.0.0.1:1,http://a b", "-out", configPath}); err == nil {
		t.Fatal("形の違う受け口の宛先で、設定を作れた")
	}
	if err := run([]string{"page-config", "-key", keyPath, "-receivers", "http://127.0.0.1:1,http://127.0.0.1:2", "-out", configPath}); err != nil {
		t.Fatal(err)
	}
	var config watchlist.PageConfig
	readJSON(t, configPath, &config)
	if config.RootPublicKey != base64.StdEncoding.EncodeToString(pub) || len(config.Receivers) != 2 {
		t.Fatalf("設定が期待と違う: %+v", config)
	}
	out := filepath.Join(dir, "programs.json")
	if err := run([]string{"programs", "-key", keyPath, "-web", web, "-shop", shop, "-days", "30", "-out", out, "-page-config", configPath}); err != nil {
		t.Fatal(err)
	}
	var signed watchlist.Signed
	readJSON(t, out, &signed)
	list, err := watchlist.VerifyPrograms(signed, pub, shop, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	module, err := watchlist.PageConfigModule(config)
	if err != nil {
		t.Fatal(err)
	}
	if list.Files[watchlist.PageConfigPath] != watchlist.HashHex(module) {
		t.Fatal("一覧に、設定 (配る形) のハッシュが載っていない")
	}
	if err := run([]string{"programs", "-key", keyPath, "-web", web, "-shop", shop, "-days", "30", "-out", out, "-page-config", filepath.Join(dir, "none.json")}); err == nil {
		t.Fatal("設定のファイルが無いのに、一覧を作れた")
	}
}
