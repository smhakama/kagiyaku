package front

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

const testToken = "halt-token"

type fixture struct {
	front *httptest.Server
	hits  *atomic.Int64
	dir   string
}

func newFixture(t *testing.T, dir string) fixture {
	t.Helper()
	hits := &atomic.Int64{}
	outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, "outer:"+r.URL.Path)
	}))
	t.Cleanup(outer.Close)
	target, _ := url.Parse(outer.URL)
	server, err := New(target, dir, testToken)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.Handler())
	t.Cleanup(srv.Close)
	return fixture{front: srv, hits: hits, dir: dir}
}

func (f fixture) do(t *testing.T, method, path, token string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, f.front.URL+path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func TestPassesToOuterWhenNotHalted(t *testing.T) {
	f := newFixture(t, t.TempDir())
	if code, body := f.do(t, http.MethodGet, "/api/pubkey", ""); code != http.StatusOK || body != "outer:/api/pubkey" {
		t.Fatalf("got %d %q", code, body)
	}
}

func TestHaltStopsEverythingBeforeOuter(t *testing.T) {
	f := newFixture(t, t.TempDir())
	if code, _ := f.do(t, http.MethodPost, "/front-admin/halt", testToken); code != http.StatusNoContent {
		t.Fatal(code)
	}
	before := f.hits.Load()
	for _, path := range []string{"/", "/app.js", "/api/pubkey"} {
		code, body := f.do(t, http.MethodGet, path, "")
		if code != http.StatusServiceUnavailable || !strings.Contains(body, "受付を止めています") {
			t.Errorf("%s: got %d %q", path, code, body)
		}
	}
	if code, _ := f.do(t, http.MethodPost, "/api/orders", ""); code != http.StatusServiceUnavailable {
		t.Errorf("止めた後に、注文が通った: %d", code)
	}
	if f.hits.Load() != before {
		t.Fatalf("止めた後に、外向きのサーバーへ %d 回通した", f.hits.Load()-before)
	}
}

func TestHaltSurvivesRestartAndResumeNeedsCommand(t *testing.T) {
	dir := t.TempDir()
	first := newFixture(t, dir)
	first.do(t, http.MethodPost, "/front-admin/halt", testToken)
	second := newFixture(t, dir)
	if code, _ := second.do(t, http.MethodGet, "/", ""); code != http.StatusServiceUnavailable {
		t.Fatalf("起こし直したら、受付が戻った: %d", code)
	}
	if code, _ := second.do(t, http.MethodPost, "/front-admin/resume", testToken); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if code, _ := second.do(t, http.MethodGet, "/", ""); code != http.StatusOK {
		t.Fatalf("再開の後も止まっている: %d", code)
	}
}

func TestAdminNeedsToken(t *testing.T) {
	f := newFixture(t, t.TempDir())
	for _, token := range []string{"", "wrong"} {
		for _, path := range []string{"/front-admin/halt", "/front-admin/resume"} {
			if code, _ := f.do(t, http.MethodPost, path, token); code != http.StatusUnauthorized {
				t.Errorf("%s を合言葉 %q で動かせた: %d", path, token, code)
			}
		}
	}
	if code, _ := f.do(t, http.MethodGet, "/", ""); code != http.StatusOK {
		t.Fatalf("合言葉なしで止められた: %d", code)
	}
}

func TestInnerPathsAreNotForwarded(t *testing.T) {
	f := newFixture(t, t.TempDir())
	for _, path := range []string{"/inner/pending", "/inner", "/front-admin/other"} {
		if code, _ := f.do(t, http.MethodGet, path, ""); code != http.StatusNotFound {
			t.Errorf("%s: got %d", path, code)
		}
	}
	if f.hits.Load() != 0 {
		t.Fatal("内側の口への要求を、外向きのサーバーへ通した")
	}
}
