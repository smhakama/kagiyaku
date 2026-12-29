package outer

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"kagiyaku.example/sample/internal/envelope"
)

const (
	token        = "inner-test-token"
	secretInSeal = "tokyo-secret-address-12345"
)

type fixture struct {
	t       *testing.T
	srv     *httptest.Server
	dataDir string
	pub     []byte
}

// newFixture は、試験用の固定の画面のファイルと、公開鍵を届けた外向きのサーバーを用意する。
func newFixture(t *testing.T) fixture {
	t.Helper()
	dataDir := t.TempDir()
	webDir := t.TempDir()
	vendorDir := filepath.Join(webDir, "node_modules", "@hpke", "core", "esm")
	if err := os.MkdirAll(vendorDir, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(webDir, "index.html"):  `<html><script type="importmap">{"imports":{}}</script><script type="module" src="/app.js"></script></html>`,
		filepath.Join(webDir, "app.js"):      "// app",
		filepath.Join(vendorDir, "mod.js"):   "// vendor",
		filepath.Join(vendorDir, "notes.md"): "not served",
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	server, err := New(dataDir, webDir, token, func() time.Time { return time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.Handler())
	t.Cleanup(srv.Close)
	_, pub, err := envelope.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{t: t, srv: srv, dataDir: dataDir, pub: pub}
	key := PublicKey{KeyID: "k1", PublicKey: base64.StdEncoding.EncodeToString(pub)}
	if code, _ := f.do(http.MethodPut, "/inner/pubkey", token, key); code != http.StatusNoContent {
		t.Fatalf("公開鍵を届けられない: %d", code)
	}
	return f
}

func (f fixture) do(method, path, bearer string, body any) (int, []byte) {
	f.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			f.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, f.srv.URL+path, reader)
	if err != nil {
		f.t.Fatal(err)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

func (f fixture) issueID() string {
	f.t.Helper()
	code, raw := f.do(http.MethodPost, "/api/order-id", "", nil)
	var out struct {
		OrderID string `json:"order_id"`
	}
	if code != http.StatusOK || json.Unmarshal(raw, &out) != nil || out.OrderID == "" {
		f.t.Fatalf("注文の番号が出ない: %d %s", code, raw)
	}
	return out.OrderID
}

func (f fixture) order(id string) Order {
	f.t.Helper()
	env, err := envelope.Seal(f.pub, envelope.PurposeShipping, "k1", id, []byte(secretInSeal))
	if err != nil {
		f.t.Fatal(err)
	}
	return Order{OrderID: id, Items: []Item{{SKU: "tea-001", Qty: 2}}, Prefecture: "東京都", Amount: 2400, Envelope: &env}
}

func (f fixture) place() string {
	f.t.Helper()
	id := f.issueID()
	if code, raw := f.do(http.MethodPost, "/api/orders", "", f.order(id)); code != http.StatusCreated {
		f.t.Fatalf("注文を預けられない: %d %s", code, raw)
	}
	return id
}

// allStoredBytes は、置き場のファイルを全部つなげて返す。
// 封は base64 で入っているので、base64 から戻した中身も足す。
// (暗号化せずに base64 にしただけの封でも、平文が見つかるようにするため。)
func (f fixture) allStoredBytes() string {
	f.t.Helper()
	var all strings.Builder
	err := filepath.WalkDir(f.dataDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		all.Write(raw)
		for _, m := range sealedPattern.FindAllSubmatch(raw, -1) {
			if decoded, derr := base64.StdEncoding.DecodeString(string(m[1])); derr == nil {
				all.Write(decoded)
			}
		}
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return all.String()
}

var sealedPattern = regexp.MustCompile(`"sealed":"([^"]+)"`)

func TestPlacedOrderIsVisibleWithoutEnvelope(t *testing.T) {
	f := newFixture(t)
	id := f.place()

	code, raw := f.do(http.MethodGet, "/api/orders/"+id, "", nil)

	var got OrderView
	if code != http.StatusOK || json.Unmarshal(raw, &got) != nil {
		t.Fatalf("注文を見られない: %d %s", code, raw)
	}
	if got.Status != StatusReceived || got.Amount != 2400 || got.OrderID != id {
		t.Fatalf("状態と金額が違う: %+v", got)
	}
	for _, mustNotAppear := range []string{"sealed", "envelope", "東京都", "tea-001"} {
		if strings.Contains(string(raw), mustNotAppear) {
			t.Fatalf("注文の番号を知る人への返事に、状態と金額のほかのもの (%s) が入っている: %s", mustNotAppear, raw)
		}
	}
}

// 外向きのサーバーの置き場を丸ごと読んでも、封の中身は出てこない。
func TestOuterDataDirNeverContainsSealedPlaintext(t *testing.T) {
	f := newFixture(t)
	id := f.place()

	stored := f.allStoredBytes()

	if !strings.Contains(stored, id) {
		t.Fatal("試験の前提が成り立っていない: 注文が置き場に無い")
	}
	if strings.Contains(stored, secretInSeal) {
		t.Fatal("外向きのサーバーの置き場に、封の中身が平文である")
	}
}

func TestCreateOrderRejectsBadInput(t *testing.T) {
	f := newFixture(t)
	cases := map[string]func(Order) any{
		"発行していない番号": func(o Order) any {
			return f.order("o-00000000000000000000000000000000")
		},
		"封の番号が注文と違う": func(o Order) any {
			other := f.order(f.issueID())
			o.Envelope = other.Envelope
			return o
		},
		"今の鍵の名前でない": func(o Order) any {
			env, _ := envelope.Seal(f.pub, envelope.PurposeShipping, "k2", o.OrderID, []byte("x"))
			o.Envelope = &env
			return o
		},
		"都道府県でない":   func(o Order) any { o.Prefecture = "東京都千代田区 1-2-3"; return o },
		"金額が 0":     func(o Order) any { o.Amount = 0; return o },
		"品目が無い":     func(o Order) any { o.Items = nil; return o },
		"数量が多すぎる":   func(o Order) any { o.Items = []Item{{SKU: "tea-001", Qty: 100}}; return o },
		"封が無い":      func(o Order) any { o.Envelope = nil; return o },
		"状態を自分で決める": func(o Order) any { o.Status = StatusShipped; return o },
		"知らない項目": func(o Order) any {
			raw, _ := json.Marshal(o)
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			m["address"] = "平文の住所"
			return m
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			body := mutate(f.order(f.issueID()))

			code, _ := f.do(http.MethodPost, "/api/orders", "", body)

			if code != http.StatusBadRequest {
				t.Fatalf("はじかれるべき注文が通った: %d", code)
			}
		})
	}
}

func TestCreateOrderTwiceWithSameIDConflicts(t *testing.T) {
	f := newFixture(t)
	id := f.place()

	code, _ := f.do(http.MethodPost, "/api/orders", "", f.order(id))

	if code != http.StatusConflict {
		t.Fatalf("同じ番号の注文を 2 度受けた: %d", code)
	}
}

func TestInnerEndpointsRequireToken(t *testing.T) {
	f := newFixture(t)
	id := f.place()
	calls := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/inner/pending", nil},
		{http.MethodGet, "/inner/unreadable", nil},
		{http.MethodPost, "/inner/ack", map[string]string{"order_id": id}},
		{http.MethodPost, "/inner/status", map[string]string{"order_id": id, "status": StatusShipped}},
		{http.MethodPut, "/inner/pubkey", PublicKey{KeyID: "evil", PublicKey: base64.StdEncoding.EncodeToString(make([]byte, 32))}},
	}
	for _, c := range calls {
		for _, bearer := range []string{"", "wrong-token"} {
			if code, _ := f.do(c.method, c.path, bearer, c.body); code != http.StatusUnauthorized {
				t.Fatalf("%s %s が合言葉 %q で通った: %d", c.method, c.path, bearer, code)
			}
		}
	}
	if _, raw := f.do(http.MethodGet, "/api/pubkey", "", nil); !strings.Contains(string(raw), `"k1"`) {
		t.Fatal("合言葉なしで公開鍵を書き換えられた")
	}
}

func TestInnerTakesEnvelopeThenOuterForgetsIt(t *testing.T) {
	f := newFixture(t)
	id := f.place()

	code, raw := f.do(http.MethodGet, "/inner/pending", token, nil)
	var pending []Order
	if code != http.StatusOK || json.Unmarshal(raw, &pending) != nil || len(pending) != 1 || pending[0].Envelope == nil {
		t.Fatalf("内側が封を取れない: %d %s", code, raw)
	}
	if code, _ := f.do(http.MethodPost, "/inner/ack", token, map[string]string{"order_id": id}); code != http.StatusNoContent {
		t.Fatalf("受け取りを知らせられない: %d", code)
	}

	_, raw = f.do(http.MethodGet, "/inner/pending", token, nil)
	if strings.TrimSpace(string(raw)) != "[]" {
		t.Fatalf("取り終えた封がまだ残っている: %s", raw)
	}
	if strings.Contains(f.allStoredBytes(), pending[0].Envelope.Sealed) {
		t.Fatal("取り終えた封が、外向きのサーバーの置き場に残っている")
	}
	_, raw = f.do(http.MethodGet, "/api/orders/"+id, "", nil)
	if !strings.Contains(string(raw), `"status":"taken"`) {
		t.Fatalf("状態が変わっていない: %s", raw)
	}
}

func TestInnerSetsOnlyKnownStatuses(t *testing.T) {
	f := newFixture(t)
	id := f.place()

	if code, _ := f.do(http.MethodPost, "/inner/status", token, map[string]string{"order_id": id, "status": "東京都千代田区"}); code != http.StatusBadRequest {
		t.Fatalf("決まっていない状態を受け付けた: %d", code)
	}
	if code, _ := f.do(http.MethodPost, "/inner/status", token, map[string]string{"order_id": id, "status": StatusShipped}); code != http.StatusNoContent {
		t.Fatalf("状態を返せない: %d", code)
	}
	_, raw := f.do(http.MethodGet, "/api/orders/"+id, "", nil)
	if !strings.Contains(string(raw), `"status":"shipped"`) {
		t.Fatalf("状態が反映されていない: %s", raw)
	}
}

func TestUnknownOrPathLikeOrderIsNotFound(t *testing.T) {
	f := newFixture(t)
	// "..%2Fpubkey" は、置き場の中に実在するファイル (pubkey.json) を指す。
	// 番号の形の確かめが無ければ、置き場の外の名前のファイルを読みに行く。
	// 読んでも、ファイルの中の注文の番号が合わないので断るが、そのときは 404 でなく 500 になる。
	if _, err := os.Stat(filepath.Join(f.dataDir, "pubkey.json")); err != nil {
		t.Fatalf("試験の前提が成り立っていない: %v", err)
	}
	for _, id := range []string{"o-ffffffffffffffffffffffffffffffff", "..%2Fpubkey"} {
		if code, raw := f.do(http.MethodGet, "/api/orders/"+id, "", nil); code != http.StatusNotFound {
			t.Fatalf("%q: 見つからないはず: %d %s", id, code, raw)
		}
	}
}

func TestPageHasPolicyThatAllowsOnlyOwnScriptsAndTheImportMap(t *testing.T) {
	f := newFixture(t)
	resp, err := http.Get(f.srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sum := sha256.Sum256([]byte(`{"imports":{}}`))
	wantHash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"

	csp := resp.Header.Get("Content-Security-Policy")

	if resp.StatusCode != http.StatusOK || !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, wantHash) ||
		!strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("画面の読み込みの制限が期待と違う: %d %q", resp.StatusCode, csp)
	}
	if strings.Contains(csp, "unsafe-inline") {
		t.Fatal("画面の中に書いたスクリプトを、何でも許している")
	}
}

func TestVendorServesOnlyScriptFiles(t *testing.T) {
	f := newFixture(t)
	want := map[string]int{
		"/vendor/@hpke/core/esm/mod.js":   http.StatusOK,
		"/vendor/@hpke/core/esm/notes.md": http.StatusNotFound,
		"/vendor/@hpke/core/esm/":         http.StatusNotFound,
		"/vendor/@hpke/":                  http.StatusNotFound,
	}
	for path, code := range want {
		if got, _ := f.do(http.MethodGet, path, "", nil); got != code {
			t.Fatalf("%s: %d (期待 %d)", path, got, code)
		}
	}
}

// 封を「base64 にしただけ」で預けたら、置き場の検査が見つけることを確かめる (検査が空振りしていないことの確認)。
func TestStoredBytesCheckFindsBase64OnlyPlaintext(t *testing.T) {
	f := newFixture(t)
	id := f.issueID()
	order := f.order(id)
	notSealed := *order.Envelope
	notSealed.Sealed = base64.StdEncoding.EncodeToString([]byte(secretInSeal))
	order.Envelope = &notSealed
	if code, raw := f.do(http.MethodPost, "/api/orders", "", order); code != http.StatusCreated {
		t.Fatalf("試験の前提が成り立っていない: %d %s", code, raw)
	}

	if !strings.Contains(f.allStoredBytes(), secretInSeal) {
		t.Fatal("base64 にしただけの平文を、置き場の検査が見つけられない")
	}
}

func TestPendingReturnsAtMostOnePageAndRestAfterAck(t *testing.T) {
	f := newFixture(t)
	total := maxPending + 3
	for range total {
		f.place()
	}

	_, raw := f.do(http.MethodGet, "/inner/pending", token, nil)
	var first []Order
	if json.Unmarshal(raw, &first) != nil || len(first) != maxPending {
		t.Fatalf("1 回に返す件数が上限と違う: %d", len(first))
	}
	for _, order := range first {
		f.do(http.MethodPost, "/inner/ack", token, map[string]string{"order_id": order.OrderID})
	}
	_, raw = f.do(http.MethodGet, "/inner/pending", token, nil)
	var rest []Order

	if json.Unmarshal(raw, &rest) != nil || len(rest) != 3 {
		t.Fatalf("残りの件数が違う: %d", len(rest))
	}
}

func TestPageIsNotServedWithoutPolicy(t *testing.T) {
	dataDir, webDir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(webDir, "app.js"), []byte("// app"), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := New(dataDir, webDir, token, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/app.js")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		t.Fatal("読み込みの制限を付けられないのに、画面のプログラムを配った")
	}
}

func TestStartupRemovesLeftoverTempFiles(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dataDir, "orders"), 0o700); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(dataDir, "orders", "o-0001.json.tmp")
	if err := os.WriteFile(leftover, []byte(`{"envelope":{"sealed":"x"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := New(dataDir, t.TempDir(), token, time.Now); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Fatal("書きかけのファイルが残っている")
	}
}

// 画面のプログラムが読み込めないまま送信されても、封をしていない届け先がサーバーへ送られないようにする。
// 読み込みの制限で form の送信を止める。試験用の画面でなく、配る画面そのものも確かめる。
func TestPageForbidsPlainFormSubmission(t *testing.T) {
	f := newFixture(t)
	resp, err := http.Get(f.srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'none'") {
		t.Fatalf("form の送信を止めていない: %q", csp)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "web", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(raw)
	if !strings.Contains(page, `<form id="order-form" method="post">`) ||
		!strings.Contains(page, `<button type="submit" id="submit-button" autocomplete="off" disabled>`) {
		t.Fatal("配る画面の form が、プログラム無しでも送れる形になっている")
	}
	// プログラムを読み込めないときに、ボタンが押せない理由が画面に出ている。
	if !strings.Contains(page, `<p id="message" role="status">画面の準備ができるまで、注文できません。`) {
		t.Fatal("プログラムを読み込めないときの知らせが、配る画面に無い")
	}
}

// 読めない注文のファイルが 1 つあっても、ほかの注文は内側へ渡す。
func TestPendingSkipsUnreadableOrderFile(t *testing.T) {
	f := newFixture(t)
	if err := os.WriteFile(filepath.Join(f.dataDir, "orders", "o-00000000.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	id := f.place()

	code, raw := f.do(http.MethodGet, "/inner/pending", token, nil)

	if code != http.StatusOK || !strings.Contains(string(raw), id) {
		t.Fatalf("読めないファイルのせいで、ほかの注文を渡せない: %d %s", code, raw)
	}
}

// 読めない注文のファイルは預かりの一覧に出ない。内側が見誤らないように、数を返す。
func TestUnreadableCountsBrokenOrderFiles(t *testing.T) {
	f := newFixture(t)
	id := f.place()
	if code, raw := f.do(http.MethodGet, "/inner/unreadable", token, nil); code != http.StatusOK || !strings.Contains(string(raw), `"unreadable":0`) {
		t.Fatalf("読めない注文が無いのに 0 でない: %d %s", code, raw)
	}
	if err := os.WriteFile(filepath.Join(f.dataDir, "orders", id+".json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, raw := f.do(http.MethodGet, "/inner/unreadable", token, nil)

	if code != http.StatusOK || !strings.Contains(string(raw), `"unreadable":1`) {
		t.Fatalf("読めない注文を数えていない: %d %s", code, raw)
	}
}

// 中の番号がファイルの名前と違う注文のファイルは、正しい注文として返さない。
func TestOrderFileWithOtherIDInsideIsNotServed(t *testing.T) {
	f := newFixture(t)
	const id = "o-00000000000000000000000000000001"
	for name, raw := range map[string]string{"別の番号": `{"order_id":"o-00000000000000000000000000000002","status":"received"}`, "空": `{}`} {
		if err := os.MkdirAll(filepath.Join(f.dataDir, "orders"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(f.dataDir, "orders", id+".json"), []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}

		resp, err := http.Get(f.srv.URL + "/api/orders/" + id)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			t.Fatalf("%s: 中の番号が違うファイルを、注文として返した", name)
		}
	}
}

// 置き場の名前に、ファイルの名前の照合で特別な意味を持つ記号があっても、書きかけを消す。
func TestStartupRemovesLeftoverTempFilesWhenDirNameHasPatternChars(t *testing.T) {
	for _, name := range []string{"a[1]", "a[", "a*b", "a?b"} {
		t.Run(name, func(t *testing.T) {
			dataDir := filepath.Join(t.TempDir(), name)
			if err := os.MkdirAll(filepath.Join(dataDir, "orders"), 0o700); err != nil {
				t.Fatal(err)
			}
			leftover := filepath.Join(dataDir, "orders", "o-0001.json.tmp")
			if err := os.WriteFile(leftover, []byte(`{"envelope":{"sealed":"x"}}`), 0o600); err != nil {
				t.Fatal(err)
			}
			keep := filepath.Join(dataDir, "orders", "o-0002.json")
			if err := os.WriteFile(keep, []byte(`{}`), 0o600); err != nil {
				t.Fatal(err)
			}

			if _, err := New(dataDir, t.TempDir(), token, time.Now); err != nil {
				t.Fatalf("置き場を開けない: %v", err)
			}

			if _, err := os.Stat(leftover); !os.IsNotExist(err) {
				t.Fatal("書きかけのファイルが残っている")
			}
			if _, err := os.Stat(keep); err != nil {
				t.Fatalf("書きかけでないファイルを消した: %v", err)
			}
		})
	}
}
