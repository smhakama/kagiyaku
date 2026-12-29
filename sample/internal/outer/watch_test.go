package outer

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
