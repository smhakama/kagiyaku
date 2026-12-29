package outer

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kagiyaku.example/sample/internal/watchlist"
)

func TestWatchListsAre404UntilPlaced(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/watch/programs.json", "/watch/pubkeys.json"} {
		if code, _ := f.do(http.MethodGet, path, "", nil); code != http.StatusNotFound {
			t.Errorf("%s: got %d", path, code)
		}
	}
}

func TestServesProgramsListPlacedInDataDir(t *testing.T) {
	f := newFixture(t)
	if err := os.MkdirAll(filepath.Join(f.dataDir, "watch"), 0o700); err != nil {
		t.Fatal(err)
	}
	want := `{"payload":"e30=","signature":"AA=="}`
	if err := os.WriteFile(filepath.Join(f.dataDir, "watch", "programs.json"), []byte(want), 0o600); err != nil {
		t.Fatal(err)
	}
	code, body := f.do(http.MethodGet, "/watch/programs.json", "", nil)
	if code != http.StatusOK || string(body) != want {
		t.Fatalf("got %d %q", code, body)
	}
}

func TestInnerPublishesWatchPubKeys(t *testing.T) {
	f := newFixture(t)
	bundle := watchlist.PubKeyBundle{
		List:        watchlist.Signed{Payload: "bGlzdA==", Signature: "c2ln"},
		Endorsement: watchlist.Signed{Payload: "ZW5k", Signature: "c2ln"},
	}
	if code, _ := f.do(http.MethodPut, "/inner/watch/pubkeys", "wrong", bundle); code != http.StatusUnauthorized {
		t.Fatalf("合言葉が違っても預かった: %d", code)
	}
	if code, _ := f.do(http.MethodPut, "/inner/watch/pubkeys", token, map[string]string{"extra": "x"}); code != http.StatusBadRequest {
		t.Fatalf("形の違う一覧を預かった: %d", code)
	}
	if code, _ := f.do(http.MethodPut, "/inner/watch/pubkeys", token, bundle); code != http.StatusNoContent {
		t.Fatalf("got %d", code)
	}
	code, body := f.do(http.MethodGet, "/watch/pubkeys.json", "", nil)
	var got watchlist.PubKeyBundle
	if code != http.StatusOK || json.Unmarshal(body, &got) != nil || got != bundle {
		t.Fatalf("got %d %s", code, body)
	}
}

// プログラムの一覧に載る道は、外向きのサーバーが配る道と、同じ中身でなければならない。
// 一覧の作り方 (watchlist.CollectFiles) と、配る道 (Handler) がずれたら、ここで落ちる。
func TestEveryListedProgramPathIsServedWithListedHash(t *testing.T) {
	webDir := t.TempDir()
	files := map[string]string{
		"index.html": `<html><script type="importmap">{"imports":{}}</script></html>`,
		"app.js":     "// app", "seal.mjs": "// seal", "style.css": "body{}",
		"watch.mjs": "// watch", "watch-verify.mjs": "// verify",
		"node_modules/@hpke/core/esm/mod.js":       "// core",
		"node_modules/@hpke/core/esm/src/inner.js": "// inner",
		"node_modules/@hpke/common/esm/mod.js":     "// common",
	}
	for rel, content := range files {
		path := filepath.Join(webDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	server, err := New(t.TempDir(), webDir, token, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.Handler())
	defer srv.Close()
	listed, err := watchlist.CollectFiles(webDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != len(files) {
		t.Fatalf("一覧に載った数が違う: %d (want %d)", len(listed), len(files))
	}
	for path, hash := range listed {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || watchlist.HashHex(body) != hash {
			t.Errorf("%s: status %d。配った中身が、一覧のハッシュと違う", path, resp.StatusCode)
		}
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: 手元に残せる形で配っている (%q)", path, resp.Header.Get("Cache-Control"))
		}
	}
}

func getPage(t *testing.T, f fixture, path string) (int, string, string) {
	t.Helper()
	resp, err := http.Get(f.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body), resp.Header.Get("Content-Security-Policy")
}

func placePageConfig(t *testing.T, f fixture, raw string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(f.dataDir, "watch"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dataDir, "watch", "page-config.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
}

// 画面の検査の設定を置いていない置き場 (第 1 段・第 2 段の見本) では、設定を配らず、読み込みの制限も変えない。
func TestWithoutPageConfigNothingChanges(t *testing.T) {
	f := newFixture(t)
	// 「設定なし」を、読み込める形で配る (404 にすると、画面が、配らないことと見分けられない)。
	if code, body, _ := getPage(t, f, watchlist.PageConfigPath); code != http.StatusOK || body != "export default null;\n" {
		t.Fatalf("設定が無い置き場で、「設定なし」を配っていない: %d %q", code, body)
	}
	code, _, csp := getPage(t, f, "/")
	if code != http.StatusOK || !strings.Contains(csp, "; connect-src 'self'; style-src 'self';") {
		t.Fatalf("設定が無いのに、送り先の制限が変わった: %d %q", code, csp)
	}
}

func TestPageConfigIsServedAsListedModuleAndWidensOnlyConnectSrc(t *testing.T) {
	f := newFixture(t)
	_, _, before := getPage(t, f, "/")
	config := watchlist.PageConfig{
		RootPublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		Receivers:     []string{"http://127.0.0.1:8099", "http://127.0.0.1:8100"},
	}
	raw, _ := json.Marshal(config)
	placePageConfig(t, f, string(raw))
	want, err := watchlist.PageConfigModule(config)
	if err != nil {
		t.Fatal(err)
	}
	code, body, _ := getPage(t, f, watchlist.PageConfigPath)
	if code != http.StatusOK || body != string(want) {
		t.Fatalf("配った設定が、一覧に載せる形と違う: %d %q", code, body)
	}
	_, _, after := getPage(t, f, "/")
	wantCSP := strings.Replace(before, "connect-src 'self';", "connect-src 'self' http://127.0.0.1:8099 http://127.0.0.1:8100;", 1)
	if after != wantCSP || after == before {
		t.Fatalf("読み込みの制限が期待と違う:\n got %q\nwant %q", after, wantCSP)
	}
}

// 形の違う設定 (受け口の宛先に、読み込みの制限を書き足す文字がある) は、配らず、画面も出さない。
func TestBadPageConfigIsNotServed(t *testing.T) {
	f := newFixture(t)
	placePageConfig(t, f, `{"root_public_key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=","receivers":["http://a","http://b; script-src *"]}`)
	for _, path := range []string{watchlist.PageConfigPath, "/", "/app.js"} {
		code, body, csp := getPage(t, f, path)
		if code == http.StatusOK || strings.Contains(csp, "script-src *") || strings.Contains(body, "script-src *") {
			t.Errorf("%s: 形の違う設定のまま配った: %d %q", path, code, csp)
		}
	}
}
