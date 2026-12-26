package puller_test

// 注文 1 件の流れを、プロセスを分けずに通しで確かめる試験。
// 端末の役は Go で代える (ブラウザ側の部品との互換は envelope の interop の試験で確かめる)。

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"sealedcheckout.example/sample/internal/envelope"
	"sealedcheckout.example/sample/internal/innerstore"
	"sealedcheckout.example/sample/internal/keyring"
	"sealedcheckout.example/sample/internal/ledger"
	"sealedcheckout.example/sample/internal/opener"
	"sealedcheckout.example/sample/internal/outer"
	"sealedcheckout.example/sample/internal/puller"
)

const (
	innerToken  = "inner-token"
	ledgerToken = "ledger-token"
)

type world struct {
	t          *testing.T
	outerURL   string
	outerDir   string
	innerDir   string
	ledgerPath string
	client     *puller.OuterClient
	store      *innerstore.Store
	opener     *opener.Opener
}

func clock() time.Time { return time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC) }

func newWorld(t *testing.T, limit int) world {
	t.Helper()
	outerDir, innerDir := t.TempDir(), t.TempDir()
	outerServer, err := outer.New(outerDir, t.TempDir(), innerToken, clock)
	if err != nil {
		t.Fatal(err)
	}
	outerHTTP := httptest.NewServer(outerServer.Handler())
	t.Cleanup(outerHTTP.Close)

	ledgerPath := filepath.Join(t.TempDir(), "ledger.jsonl")
	l, err := ledger.Open(ledgerPath, limit, clock)
	if err != nil {
		t.Fatal(err)
	}
	ledgerHTTP := httptest.NewServer(ledger.Handler(l, ledgerToken))
	t.Cleanup(ledgerHTTP.Close)

	keys, err := keyring.New(t.TempDir(), clock)
	if err != nil {
		t.Fatal(err)
	}
	keyID, pub, err := keys.Current(keyring.KindOrder)
	if err != nil {
		t.Fatal(err)
	}
	store, err := innerstore.New(innerDir)
	if err != nil {
		t.Fatal(err)
	}
	client := puller.NewOuterClient(outerHTTP.URL, innerToken)
	if err := client.PublishKey(context.Background(), keyID, pub); err != nil {
		t.Fatal(err)
	}
	return world{
		t: t, outerURL: outerHTTP.URL, outerDir: outerDir, innerDir: innerDir, ledgerPath: ledgerPath,
		client: client, store: store,
		opener: opener.New(keys, store, ledger.NewClient(ledgerHTTP.URL, ledgerToken)),
	}
}

func (w world) post(path string, body any) (int, []byte) {
	w.t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(w.outerURL+path, "application/json", bytes.NewReader(raw))
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

// deviceOrders は端末の役: 公開鍵を取り、注文の番号をもらい、届け先に封をして、注文を送る。
func (w world) deviceOrders(addr opener.Address) string {
	w.t.Helper()
	resp, err := http.Get(w.outerURL + "/api/pubkey")
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	var key outer.PublicKey
	if err := json.NewDecoder(resp.Body).Decode(&key); err != nil {
		w.t.Fatal(err)
	}
	pub, _ := base64.StdEncoding.DecodeString(key.PublicKey)

	_, raw := w.post("/api/order-id", nil)
	var issued struct {
		OrderID string `json:"order_id"`
	}
	if err := json.Unmarshal(raw, &issued); err != nil {
		w.t.Fatal(err)
	}
	addr.OrderID = issued.OrderID
	plaintext, _ := json.Marshal(addr)
	env, err := envelope.Seal(pub, envelope.PurposeShipping, key.KeyID, issued.OrderID, plaintext)
	if err != nil {
		w.t.Fatal(err)
	}
	order := outer.Order{OrderID: issued.OrderID, Items: []outer.Item{{SKU: "tea-001", Qty: 1}}, Prefecture: "東京都", Amount: 1200, Envelope: &env}
	if code, body := w.post("/api/orders", order); code != http.StatusCreated {
		w.t.Fatalf("注文を送れない: %d %s", code, body)
	}
	return issued.OrderID
}

func dirBytes(t *testing.T, dir string) string {
	t.Helper()
	var all strings.Builder
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		all.Write(raw)
		// 封は base64 で入っているので、戻した中身も足す (base64 にしただけの平文を見つけるため)。
		for _, m := range sealedPattern.FindAllSubmatch(raw, -1) {
			if decoded, derr := base64.StdEncoding.DecodeString(string(m[1])); derr == nil {
				all.Write(decoded)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all.String()
}

var sealedPattern = regexp.MustCompile(`"sealed":"([^"]+)"`)

func staffRequest(id string) opener.Request {
	return opener.Request{OrderID: id, Actor: "sato", Role: "shipping", Reason: "今日の出荷", Ref: "ship-20261225"}
}

var address = opener.Address{Name: "試験 太郎", Postal: "100-0001", Address: "東京都千代田区 secret-banchi-777", Phone: "03-0000-0000"}

func TestOrderFlowsFromDeviceToOpenerWithoutPlaintextAtRest(t *testing.T) {
	w := newWorld(t, 5)
	ctx := context.Background()
	id := w.deviceOrders(address)

	result, err := puller.Pull(ctx, w.client, w.store)
	if err != nil || len(result.Taken) != 1 || result.Taken[0] != id {
		t.Fatalf("内側が封を取れない: %+v %v", result, err)
	}
	got, err := w.opener.Open(ctx, staffRequest(id))
	if err != nil {
		t.Fatalf("開封係が開けない: %v", err)
	}
	if err := w.client.SetStatus(ctx, id, outer.StatusShipped); err != nil {
		t.Fatal(err)
	}

	want := address
	want.OrderID = id
	if got != want {
		t.Fatalf("届け先が違う: %+v", got)
	}
	for name, dir := range map[string]string{"外向きのサーバー": w.outerDir, "内側の保管場所": w.innerDir} {
		stored := dirBytes(t, dir)
		if strings.Contains(stored, "secret-banchi-777") || strings.Contains(stored, "試験 太郎") {
			t.Fatalf("%sの置き場に、届け先の平文がある", name)
		}
	}
	if !strings.Contains(dirBytes(t, w.innerDir), id) {
		t.Fatal("試験の前提が成り立っていない: 内側の保管場所に封が無い")
	}
	if strings.Contains(dirBytes(t, w.outerDir), `"sealed"`) {
		t.Fatal("内側が取り終えた封が、外向きのサーバーに残っている")
	}
	ledgerText, _ := os.ReadFile(w.ledgerPath)
	if !strings.Contains(string(ledgerText), id) || strings.Contains(string(ledgerText), "secret-banchi-777") {
		t.Fatal("開封の記録に注文の番号が無いか、届け先の平文が入っている")
	}
	resp, err := http.Get(w.outerURL + "/api/orders/" + id)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), `"status":"shipped"`) || strings.Contains(string(body), "secret-banchi") {
		t.Fatalf("本人向けの返事が期待と違う: %s", body)
	}
}

func TestSecondPullTakesNothing(t *testing.T) {
	w := newWorld(t, 5)
	ctx := context.Background()
	w.deviceOrders(address)
	if _, err := puller.Pull(ctx, w.client, w.store); err != nil {
		t.Fatal(err)
	}

	result, err := puller.Pull(ctx, w.client, w.store)

	if err != nil || len(result.Taken)+len(result.AlreadyStored)+len(result.Duplicates)+len(result.Invalid) != 0 {
		t.Fatalf("2 度目の取り込みで何かを受けた: %+v %v", result, err)
	}
}

// 乗っ取られた外向きのサーバーが、同じ番号で別の封や、形の正しくない封を渡してきても受けない。
func TestPullRefusesReplayedAndMalformedEnvelopesFromHostileOuter(t *testing.T) {
	_, pub, _ := envelope.GenerateKey()
	first, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0001-abcd", []byte("first"))
	replay, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0001-abcd", []byte("attacker"))
	mismatch, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0002-abcd", []byte("x"))
	// 内側は、移せるものが無くなるまで一覧を取りに来る。1 回の取り込みごとに、一覧と空の返事を 1 つずつ用意する。
	responses := [][]puller.PendingOrder{
		{{OrderID: "order-0001-abcd", Envelope: &first}},
		{},
		{
			{OrderID: "order-0001-abcd", Envelope: &replay},
			{OrderID: "order-0003-abcd", Envelope: &mismatch},
			{OrderID: "order-0004-abcd", Envelope: nil},
		},
		{},
	}
	calls := 0
	hostile := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/inner/pending" {
			next := []puller.PendingOrder{}
			if calls < len(responses) {
				next = responses[calls]
			}
			calls++
			_ = json.NewEncoder(rw).Encode(next)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	}))
	defer hostile.Close()
	store, _ := innerstore.New(t.TempDir())
	client := puller.NewOuterClient(hostile.URL, innerToken)
	ctx := context.Background()
	if _, err := puller.Pull(ctx, client, store); err != nil {
		t.Fatal(err)
	}

	result, err := puller.Pull(ctx, client, store)

	if err != nil {
		t.Fatal(err)
	}
	if len(result.Taken) != 0 || len(result.AlreadyStored) != 0 || len(result.Duplicates) != 1 || len(result.Invalid) != 2 {
		t.Fatalf("受けてはいけない封を受けた: %+v", result)
	}
	if kept, _ := store.Get("order-0001-abcd"); kept != first {
		t.Fatal("2 度目の封で、前の封が書き換えられた")
	}
	if calls != 4 {
		t.Fatalf("試験の前提が成り立っていない: 一覧を取りに来た回数=%d", calls)
	}
}

func TestOpenerStopsWhenStaffLimitIsReachedOverHTTP(t *testing.T) {
	w := newWorld(t, 1)
	ctx := context.Background()
	first, second := w.deviceOrders(address), w.deviceOrders(address)
	if _, err := puller.Pull(ctx, w.client, w.store); err != nil {
		t.Fatal(err)
	}
	if _, err := w.opener.Open(ctx, staffRequest(first)); err != nil {
		t.Fatal(err)
	}

	got, err := w.opener.Open(ctx, staffRequest(second))

	if !errors.Is(err, ledger.ErrOverLimit) || got != (opener.Address{}) {
		t.Fatalf("上限を超えたのに開いたか、上限とは別の理由で止まった: %v %+v", err, got)
	}
}

// hostileOuter は、決めた一覧を返し、「取り終えた」と知らされた注文を数える、試験用の外向きのサーバー。
type hostileOuter struct {
	srv     *httptest.Server
	pending []puller.PendingOrder
	acked   []string
	// failAck に入っている注文の「取り終えた」には、500 を返す。
	failAck map[string]bool
	// keepAfterAck が true なら、「取り終えた」と知らされても一覧から消さない。
	keepAfterAck bool
}

func newHostileOuter(t *testing.T, pending []puller.PendingOrder) *hostileOuter {
	t.Helper()
	h := &hostileOuter{pending: pending}
	h.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/inner/pending":
			_ = json.NewEncoder(rw).Encode(h.pending)
		case "/inner/ack":
			var body struct {
				OrderID string `json:"order_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if h.failAck[body.OrderID] {
				rw.WriteHeader(http.StatusInternalServerError)
				return
			}
			h.acked = append(h.acked, body.OrderID)
			if h.keepAfterAck {
				rw.WriteHeader(http.StatusNoContent)
				return
			}
			h.pending = slices.DeleteFunc(h.pending, func(p puller.PendingOrder) bool { return p.OrderID == body.OrderID })
			rw.WriteHeader(http.StatusNoContent)
		default:
			rw.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(h.srv.Close)
	return h
}

// 保管場所に壊れたファイルがあるとき、外向きのサーバーの封を消させない。
// (消させると、正しい封がどこにも無くなり、届け先を開けなくなる。)
func TestPullKeepsOuterEnvelopeWhenStoredOneIsUnreadable(t *testing.T) {
	_, pub, _ := envelope.GenerateKey()
	env, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0001-abcd", []byte("x"))
	dir := t.TempDir()
	store, _ := innerstore.New(dir)
	if err := os.WriteFile(filepath.Join(dir, "order-0001-abcd.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	hostile := newHostileOuter(t, []puller.PendingOrder{{OrderID: "order-0001-abcd", Envelope: &env}})

	result, err := puller.Pull(context.Background(), puller.NewOuterClient(hostile.srv.URL, innerToken), store)

	if err == nil {
		t.Fatalf("保管済みの封を読めないのに、エラーにならない: %+v", result)
	}
	if len(hostile.acked) != 0 {
		t.Fatalf("読めない封があるのに、外向きのサーバーに封を消させた: %v", hostile.acked)
	}
}

// 保管は済んだが、知らせる前に止まった場合のやり直し。同じ封なら、保管済みとして知らせ直す。
func TestPullAcksAgainWhenSameEnvelopeIsAlreadyStored(t *testing.T) {
	_, pub, _ := envelope.GenerateKey()
	env, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0001-abcd", []byte("x"))
	store, _ := innerstore.New(t.TempDir())
	if err := store.Put(env); err != nil {
		t.Fatal(err)
	}
	hostile := newHostileOuter(t, []puller.PendingOrder{{OrderID: "order-0001-abcd", Envelope: &env}})

	result, err := puller.Pull(context.Background(), puller.NewOuterClient(hostile.srv.URL, innerToken), store)

	if err != nil || len(result.AlreadyStored) != 1 || len(result.Duplicates) != 0 || len(hostile.acked) != 1 {
		t.Fatalf("保管済みの同じ封を、やり直しとして扱えていない: %+v %v acked=%v", result, err, hostile.acked)
	}
}

// 外向きのサーバーが大きすぎる返事を返したら、黙って切り捨てずに止まる。
func TestPullFailsLoudlyOnOversizedResponse(t *testing.T) {
	huge := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		_, _ = rw.Write([]byte("["))
		_, _ = rw.Write([]byte(strings.Repeat(" ", 5*1024*1024)))
		_, _ = rw.Write([]byte("]"))
	}))
	defer huge.Close()
	store, _ := innerstore.New(t.TempDir())

	_, err := puller.Pull(context.Background(), puller.NewOuterClient(huge.URL, innerToken), store)

	if !errors.Is(err, puller.ErrResponseTooLarge) {
		t.Fatalf("大きすぎる返事で、はっきり止まらない: %v", err)
	}
}

// 預かりが 1 回分より多くても、無くなるまで取りに行く。
func TestPullTakesMoreThanOnePage(t *testing.T) {
	w := newWorld(t, 5)
	const total = 103
	for range total {
		w.deviceOrders(address)
	}

	result, err := puller.Pull(context.Background(), w.client, w.store)

	if err != nil || len(result.Taken) != total {
		t.Fatalf("全部を取れていない: %d 件 %v", len(result.Taken), err)
	}
}

// 保管場所のファイルが JSON としては読めても、封の形でなければ、外向きのサーバーの封を消させない。
func TestPullKeepsOuterEnvelopeWhenStoredOneIsNotAnEnvelope(t *testing.T) {
	_, pub, _ := envelope.GenerateKey()
	env, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0001-abcd", []byte("x"))
	dir := t.TempDir()
	store, _ := innerstore.New(dir)
	if err := os.WriteFile(filepath.Join(dir, "order-0001-abcd.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	hostile := newHostileOuter(t, []puller.PendingOrder{{OrderID: "order-0001-abcd", Envelope: &env}})

	result, err := puller.Pull(context.Background(), puller.NewOuterClient(hostile.srv.URL, innerToken), store)

	if err == nil || len(result.Failed) != 1 || len(result.Duplicates) != 0 {
		t.Fatalf("封の形でない保管ファイルを、保管済みの封として扱った: %+v %v", result, err)
	}
	if len(hostile.acked) != 0 {
		t.Fatalf("保管済みの封が壊れているのに、外向きのサーバーに封を消させた: %v", hostile.acked)
	}
}

// 読めない保管ファイルが 1 つあっても、その後ろの注文は取り込む。
func TestPullContinuesPastUnreadableStoredEnvelope(t *testing.T) {
	_, pub, _ := envelope.GenerateKey()
	broken, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0001-abcd", []byte("x"))
	good, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0002-abcd", []byte("y"))
	dir := t.TempDir()
	store, _ := innerstore.New(dir)
	if err := os.WriteFile(filepath.Join(dir, "order-0001-abcd.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	hostile := newHostileOuter(t, []puller.PendingOrder{
		{OrderID: "order-0001-abcd", Envelope: &broken},
		{OrderID: "order-0002-abcd", Envelope: &good},
	})

	result, err := puller.Pull(context.Background(), puller.NewOuterClient(hostile.srv.URL, innerToken), store)

	if err == nil {
		t.Fatal("読めない封があったことを、エラーで知らせていない")
	}
	if !slices.Equal(result.Taken, []string{"order-0002-abcd"}) || !slices.Equal(result.Failed, []string{"order-0001-abcd"}) {
		t.Fatalf("後ろの注文を取り込めていない、または同じ失敗を 2 度数えた: %+v", result)
	}
	if !slices.Equal(hostile.acked, []string{"order-0002-abcd"}) {
		t.Fatalf("消させた注文が期待と違う: %v", hostile.acked)
	}
}

// 外向きのサーバーが別の宛先へ回しても、内側はついて行かない (合言葉を別の宛先へ送らない)。
func TestOuterClientFollowsNoRedirect(t *testing.T) {
	reached := false
	target := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		reached = true
		_, _ = rw.Write([]byte("[]"))
	}))
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		http.Redirect(rw, r, target.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()
	store, _ := innerstore.New(t.TempDir())

	_, err := puller.Pull(context.Background(), puller.NewOuterClient(redirector.URL, innerToken), store)

	if err == nil || reached {
		t.Fatalf("別の宛先へ回されて、ついて行った: err=%v reached=%v", err, reached)
	}
}

// 外向きのサーバーが、1 つの注文の「取り終えた」だけを断っても、その後ろの注文は取り込む。
func TestPullContinuesWhenAckForOneOrderIsRefused(t *testing.T) {
	_, pub, _ := envelope.GenerateKey()
	first, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0001-abcd", []byte("x"))
	second, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0002-abcd", []byte("y"))
	store, _ := innerstore.New(t.TempDir())
	hostile := newHostileOuter(t, []puller.PendingOrder{
		{OrderID: "order-0001-abcd", Envelope: &first},
		{OrderID: "order-0002-abcd", Envelope: &second},
	})
	hostile.failAck = map[string]bool{"order-0001-abcd": true}

	result, err := puller.Pull(context.Background(), puller.NewOuterClient(hostile.srv.URL, innerToken), store)

	if err == nil {
		t.Fatal("知らせられなかったことを、エラーで知らせていない")
	}
	if !slices.Equal(result.Taken, []string{"order-0001-abcd", "order-0002-abcd"}) ||
		!slices.Equal(result.AckFailed, []string{"order-0001-abcd"}) {
		t.Fatalf("後ろの注文を取り込めていない、または同じ失敗を 2 度数えた: %+v", result)
	}
	if !slices.Equal(hostile.acked, []string{"order-0002-abcd"}) {
		t.Fatalf("消させた注文が期待と違う: %v", hostile.acked)
	}
}

// 合言葉が通らないときは、全部に効く失敗なので、続けずに止まる。
func TestPullStopsWhenAckIsUnauthorized(t *testing.T) {
	_, pub, _ := envelope.GenerateKey()
	first, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0001-abcd", []byte("x"))
	second, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0002-abcd", []byte("y"))
	pending := []puller.PendingOrder{
		{OrderID: "order-0001-abcd", Envelope: &first},
		{OrderID: "order-0002-abcd", Envelope: &second},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/inner/pending" {
			_ = json.NewEncoder(rw).Encode(pending)
			return
		}
		rw.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	store, _ := innerstore.New(t.TempDir())

	result, err := puller.Pull(context.Background(), puller.NewOuterClient(srv.URL, innerToken), store)

	if err == nil || len(result.Taken) != 1 {
		t.Fatalf("合言葉が通らないのに、次の注文へ進んだ: %+v %v", result, err)
	}
}

// 外向きのサーバーが、いつまでも同じ封を返し続けるときは、回数の上限で止まり、エラーで知らせる。
func TestPullStopsAtRoundLimit(t *testing.T) {
	_, pub, _ := envelope.GenerateKey()
	env, _ := envelope.Seal(pub, envelope.PurposeShipping, "order-202612", "order-0001-abcd", []byte("x"))
	store, _ := innerstore.New(t.TempDir())
	hostile := newHostileOuter(t, []puller.PendingOrder{{OrderID: "order-0001-abcd", Envelope: &env}})
	hostile.keepAfterAck = true

	_, err := puller.Pull(context.Background(), puller.NewOuterClient(hostile.srv.URL, innerToken), store)

	if !errors.Is(err, puller.ErrTooManyRounds) {
		t.Fatalf("同じ封を返し続ける相手に、回数の上限で止まらない: %v", err)
	}
}

// 1 回の返事に預かりが多すぎるときは、処理せずに止まる。
func TestPullRefusesTooManyPendingInOneResponse(t *testing.T) {
	many := make([]puller.PendingOrder, 1001)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(rw).Encode(many)
	}))
	defer srv.Close()
	store, _ := innerstore.New(t.TempDir())

	result, err := puller.Pull(context.Background(), puller.NewOuterClient(srv.URL, innerToken), store)

	if !errors.Is(err, puller.ErrResponseTooLarge) || len(result.Invalid) != 0 {
		t.Fatalf("多すぎる預かりを処理した: %+v %v", result, err)
	}
}

// 取り終えた知らせが届く前に発送した注文は、外向きに元の封が残る。差し替えとは分けて知らせ、外向きの封は消させる。
func TestPullReportsLeftoverEnvelopeOfShippedOrderSeparately(t *testing.T) {
	w := newWorld(t, 5)
	ctx := context.Background()
	id := w.deviceOrders(address)
	pending, err := w.client.Pending(ctx)
	if err != nil || len(pending) != 1 {
		t.Fatalf("前提が成り立たない: 預かりが 1 件でない: %v", err)
	}
	if err := w.store.Put(*pending[0].Envelope); err != nil {
		t.Fatal(err)
	}
	if _, resealed, err := w.opener.Ship(ctx, staffRequest(id)); err != nil || !resealed {
		t.Fatalf("前提が成り立たない: 発送できない: %v", err)
	}

	result, err := puller.Pull(ctx, w.client, w.store)

	if err != nil || !slices.Equal(result.AfterShip, []string{id}) || len(result.Duplicates) != 0 || len(result.Taken) != 0 {
		t.Fatalf("発送済みの注文の封を、分けて知らせていない: %+v %v", result, err)
	}
	if strings.Contains(dirBytes(t, w.outerDir), `"sealed"`) {
		t.Fatal("発送済みの注文の元の封が、外向きのサーバーに残っている")
	}
	if kept, _ := w.store.Get(id); !keyring.IsShipKey(kept.KeyID) {
		t.Fatalf("保管の封が、発送用の鍵の封でなくなった: %s", kept.KeyID)
	}
}

// 端末が封をするのは注文用の鍵だけである。ほかの名前の鍵を名乗る封は受けず、外向きにも消させない。
func TestPullRefusesEnvelopeNotSealedWithOrderKey(t *testing.T) {
	_, pub, _ := envelope.GenerateKey()
	for _, keyID := range []string{"ship-202612", "k1"} {
		env, err := envelope.Seal(pub, envelope.PurposeShipping, keyID, "order-0001-abcd", []byte("x"))
		if err != nil {
			t.Fatal(err)
		}
		store, _ := innerstore.New(t.TempDir())
		hostile := newHostileOuter(t, []puller.PendingOrder{{OrderID: "order-0001-abcd", Envelope: &env}})

		result, err := puller.Pull(context.Background(), puller.NewOuterClient(hostile.srv.URL, innerToken), store)

		if err != nil || len(result.Invalid) != 1 || len(result.Taken) != 0 || len(hostile.acked) != 0 {
			t.Fatalf("%s: 注文用の鍵でない封を受けた: %+v %v", keyID, result, err)
		}
		if _, err := store.Get("order-0001-abcd"); !errors.Is(err, innerstore.ErrNotFound) {
			t.Fatalf("%s: 注文用の鍵でない封を保管した: %v", keyID, err)
		}
	}
}

// 読めない注文の数の返事が、形の正しくないものなら、0 件として扱わない。
func TestUnreadableRejectsMalformedResponse(t *testing.T) {
	for _, body := range []string{`{}`, `{"unreadable":-1}`, `[]`, `{"unreadable":"0"}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(rw, body)
		}))
		if n, err := puller.NewOuterClient(srv.URL, innerToken).Unreadable(context.Background()); err == nil {
			t.Fatalf("%s: 形の正しくない返事を受け付けた: %d", body, n)
		}
		srv.Close()
	}
}
