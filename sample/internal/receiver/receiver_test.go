package receiver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

const testToken = "receiver-token"

func validReport() Report {
	return Report{
		ID: strings.Repeat("ab", 16), Shop: "http://127.0.0.1:8098", Kind: KindMismatch, Path: "/app.js",
		SHA256: strings.Repeat("0", 64), ListVersion: 2, At: time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC),
	}
}

func post(t *testing.T, url string, body any) int {
	t.Helper()
	raw, ok := body.([]byte)
	if !ok {
		raw, _ = json.Marshal(body)
	}
	resp, err := http.Post(url+"/reports", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func list(t *testing.T, url, token string, after string) (int, Page) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url+"/inner/reports?after="+after, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var page Page
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode, page
}

func newServer(t *testing.T, dir string) *httptest.Server {
	t.Helper()
	server, err := New(dir, testToken)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.Handler())
	t.Cleanup(srv.Close)
	return srv
}

func TestKeepsReportAndHandsItToInner(t *testing.T) {
	srv := newServer(t, t.TempDir())
	if code := post(t, srv.URL, validReport()); code != http.StatusNoContent {
		t.Fatalf("知らせを受けなかった: %d", code)
	}
	code, page := list(t, srv.URL, testToken, "0")
	if code != http.StatusOK || len(page.Reports) != 1 || page.Next != 1 || page.Reports[0].Path != "/app.js" {
		t.Fatalf("got %d %+v", code, page)
	}
	if _, page := list(t, srv.URL, testToken, "1"); len(page.Reports) != 0 || page.Next != 1 {
		t.Fatalf("取り終えた後に、また渡した: %+v", page)
	}
}

func TestResentReportIsNotKeptTwice(t *testing.T) {
	srv := newServer(t, t.TempDir())
	for range 2 {
		if code := post(t, srv.URL, validReport()); code != http.StatusNoContent {
			t.Fatalf("got %d", code)
		}
	}
	if _, page := list(t, srv.URL, testToken, "0"); len(page.Reports) != 1 {
		t.Fatalf("同じ番号の知らせを %d 件預かった", len(page.Reports))
	}
}

func TestRejectsMalformedReports(t *testing.T) {
	srv := newServer(t, t.TempDir())
	change := func(f func(r *Report)) Report { r := validReport(); f(&r); return r }
	withExtra := []byte(`{"id":"` + strings.Repeat("ab", 16) + `","shop":"http://127.0.0.1:8098","kind":"mismatch","path":"/app.js","sha256":"","list_version":1,"at":"2026-12-29T00:00:00Z","address":"東京都"}`)
	cases := map[string]any{
		"番号の形":          change(func(r *Report) { r.ID = "1" }),
		"店の形":           change(func(r *Report) { r.Shop = "javascript:alert(1)" }),
		"知らない種類":        change(func(r *Report) { r.Kind = "order" }),
		"道の形":           change(func(r *Report) { r.Path = "app.js" }),
		"ハッシュの形":        change(func(r *Report) { r.SHA256 = "zz" }),
		"時刻が無い":         change(func(r *Report) { r.At = time.Time{} }),
		"決めていない項目 (住所)": withExtra,
		"大きすぎる":         bytes.Repeat([]byte("a"), maxBodyBytes+1),
	}
	for name, body := range cases {
		if code := post(t, srv.URL, body); code != http.StatusBadRequest {
			t.Errorf("%s: got %d", name, code)
		}
	}
	if _, page := list(t, srv.URL, testToken, "0"); len(page.Reports) != 0 {
		t.Fatalf("形の正しくない知らせを預かった: %+v", page)
	}
}

func TestListNeedsInnerToken(t *testing.T) {
	srv := newServer(t, t.TempDir())
	post(t, srv.URL, validReport())
	for _, token := range []string{"", "wrong"} {
		if code, _ := list(t, srv.URL, token, "0"); code != http.StatusUnauthorized {
			t.Errorf("合言葉 %q で読めた: %d", token, code)
		}
	}
}

func TestEmptyTokenServerRefusesList(t *testing.T) {
	server, err := New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.Handler())
	defer srv.Close()
	if code, _ := list(t, srv.URL, "", "0"); code != http.StatusUnauthorized {
		t.Fatalf("合言葉が空の受け口が、知らせを渡した: %d", code)
	}
}

func TestReportsSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	first := newServer(t, dir)
	post(t, first.URL, validReport())
	second := newServer(t, dir)
	if _, page := list(t, second.URL, testToken, "0"); len(page.Reports) != 1 {
		t.Fatalf("起こし直したら、知らせが %d 件になった", len(page.Reports))
	}
	if code := post(t, second.URL, validReport()); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if _, page := list(t, second.URL, testToken, "0"); len(page.Reports) != 1 {
		t.Fatal("起こし直した後に、同じ知らせを二重に預かった")
	}
}

func TestRefusesBeyondLimit(t *testing.T) {
	server, err := New(t.TempDir(), testToken)
	if err != nil {
		t.Fatal(err)
	}
	// 上限まで詰めた形を、直に作る (1 万件を送ると遅い)。
	server.reports = make([]Report, MaxReports)
	srv := httptest.NewServer(server.Handler())
	defer srv.Close()
	if code := post(t, srv.URL, validReport()); code != http.StatusTooManyRequests {
		t.Fatalf("上限を超えて預かった: %d", code)
	}
}

func TestListIsPaged(t *testing.T) {
	server, err := New(t.TempDir(), testToken)
	if err != nil {
		t.Fatal(err)
	}
	for i := range pageSize + 3 {
		r := validReport()
		r.ID = fmt.Sprintf("%032x", i)
		server.reports = append(server.reports, r)
	}
	srv := httptest.NewServer(server.Handler())
	defer srv.Close()
	_, first := list(t, srv.URL, testToken, "0")
	if len(first.Reports) != pageSize || first.Next != pageSize {
		t.Fatalf("1 回目: %d 件・次は %d", len(first.Reports), first.Next)
	}
	_, second := list(t, srv.URL, testToken, strconv.Itoa(first.Next))
	if len(second.Reports) != 3 || second.Next != pageSize+3 || second.Reports[2].ID != fmt.Sprintf("%032x", pageSize+2) {
		t.Fatalf("2 回目: %d 件・次は %d", len(second.Reports), second.Next)
	}
	if _, past := list(t, srv.URL, testToken, "999999"); len(past.Reports) != 0 || past.Next != pageSize+3 {
		t.Fatalf("終わりより先を聞いたとき: %+v", past.Next)
	}
}
