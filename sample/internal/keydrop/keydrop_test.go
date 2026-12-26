package keydrop

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

const token = "inner-token"

type permitter struct{ l *ledger.Ledger }

func (p permitter) Permit(_ context.Context, req ledger.Request) (ledger.Record, error) {
	return p.l.Permit(req)
}

type world struct {
	t       *testing.T
	at      time.Time
	ring    *keyring.Ring
	store   *innerstore.Store
	client  *puller.OuterClient
	opener  *opener.Opener
	server  *httptest.Server
	keyDir  string
	envDir  string
	outerDB string
	// pulled は、最後の Check が返した取り込みの結果。
	pulled puller.Result
	// unsure は、最後の Check が確かめられなかったこと。
	unsure error
}

func (w *world) now() time.Time { return w.at }

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 10, 0, 0, 0, time.UTC) }

func newWorld(t *testing.T, at time.Time) *world {
	t.Helper()
	w := &world{t: t, at: at, keyDir: t.TempDir(), envDir: t.TempDir(), outerDB: t.TempDir()}
	server, err := outer.New(w.outerDB, t.TempDir(), token, w.now)
	if err != nil {
		t.Fatal(err)
	}
	w.server = httptest.NewServer(server.Handler())
	t.Cleanup(w.server.Close)
	w.client = puller.NewOuterClient(w.server.URL, token)
	if w.ring, err = keyring.New(w.keyDir, w.now); err != nil {
		t.Fatal(err)
	}
	if w.store, err = innerstore.New(w.envDir); err != nil {
		t.Fatal(err)
	}
	// 本物の命令と同じに、鍵を作る前に、保管場所の目印を置く。
	if _, err := w.store.Since(w.now()); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.jsonl"), 100, w.now)
	if err != nil {
		t.Fatal(err)
	}
	w.opener = opener.New(w.ring, w.store, permitter{l})
	w.rotate()
	return w
}

func (w *world) rotate() {
	w.t.Helper()
	if _, err := Rotate(context.Background(), w.ring, w.client); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) call(method, path string, body, into any) int {
	w.t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, w.server.URL+path, bytes.NewReader(raw))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	if into != nil {
		if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
			w.t.Fatal(err)
		}
	}
	return resp.StatusCode
}

func (w *world) publicKey() outer.PublicKey {
	var key outer.PublicKey
	w.call(http.MethodGet, "/api/pubkey", nil, &key)
	return key
}

// send は端末の役。key で封をした注文を送り、注文の番号と、返事の status を返す。
func (w *world) send(key outer.PublicKey) (string, int) {
	w.t.Helper()
	var issued struct {
		OrderID string `json:"order_id"`
	}
	w.call(http.MethodPost, "/api/order-id", nil, &issued)
	pub, _ := base64.StdEncoding.DecodeString(key.PublicKey)
	plaintext, _ := json.Marshal(opener.Address{OrderID: issued.OrderID, Name: "試験 太郎", Address: "東京都千代田区 1-2-3"})
	env, err := envelope.Seal(pub, envelope.PurposeShipping, key.KeyID, issued.OrderID, plaintext)
	if err != nil {
		w.t.Fatal(err)
	}
	return issued.OrderID, w.call(http.MethodPost, "/api/orders", outer.Order{
		OrderID: issued.OrderID, Items: []outer.Item{{SKU: "tea-001", Qty: 1}}, Prefecture: "東京都", Amount: 1200, Envelope: &env,
	}, nil)
}

func (w *world) order() string {
	w.t.Helper()
	id, code := w.send(w.publicKey())
	if code != http.StatusCreated {
		w.t.Fatalf("注文を送れない: %d", code)
	}
	return id
}

// sendUntakable は、内側が「形が正しくない」と断る封の注文を、外向きのサーバーに置く。
func (w *world) sendUntakable(key outer.PublicKey) {
	w.t.Helper()
	id, code := w.send(key)
	if code != http.StatusCreated {
		w.t.Fatalf("注文を送れない: %d", code)
	}
	path := filepath.Join(w.outerDB, "orders", id+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		w.t.Fatal(err)
	}
	broken := strings.Replace(string(raw), `"v":1`, `"v":9`, 1)
	if broken == string(raw) {
		w.t.Fatal("前提が成り立たない: 封を壊せていない")
	}
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) pull() {
	w.t.Helper()
	if _, err := puller.Pull(context.Background(), w.client, w.store); err != nil {
		w.t.Fatal(err)
	}
}

func request(id string) opener.Request {
	return opener.Request{OrderID: id, Actor: "sato", Role: "shipping", Reason: "今日の出荷", Ref: "r-1"}
}

func (w *world) ship(id string) {
	w.t.Helper()
	if _, resealed, err := w.opener.Ship(context.Background(), request(id)); err != nil || !resealed {
		w.t.Fatalf("発送できない: %v %v", resealed, err)
	}
}

func (w *world) check(days int) map[string]Decision {
	w.t.Helper()
	report, err := Check(context.Background(), w.ring, w.client, w.store, days)
	if err != nil {
		w.t.Fatal(err)
	}
	list := report.Decisions
	w.pulled, w.unsure = report.Pulled, report.Unsure
	got := map[string]Decision{}
	for _, d := range list {
		got[d.Name] = d
	}
	return got
}

func (w *world) drop(days int) []string {
	w.t.Helper()
	report, err := Check(context.Background(), w.ring, w.client, w.store, days)
	if err != nil {
		w.t.Fatal(err)
	}
	list := report.Decisions
	w.pulled, w.unsure = report.Pulled, report.Unsure
	dropped, err := Apply(w.ring, list)
	if err != nil {
		w.t.Fatal(err)
	}
	return dropped
}

// この段で示したいこと: 封の写しが残っていても、鍵のファイルを消した後は、この置き場からは開けない
// (鍵の写しが残っていれば開く)。
func TestCopiedEnvelopesCannotBeOpenedAfterKeysAreDropped(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	w.pull()
	copyOfOrder, err := w.store.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	w.at = date(2027, 1, 5)
	w.ship(id)
	copyOfShip, err := w.store.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	copies := []envelope.Envelope{copyOfOrder, copyOfShip}
	// 前提: 捨てる前は、どちらの写しも開ける。
	for _, env := range copies {
		priv, err := w.ring.PrivateKey(env.KeyID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := envelope.Open(priv, env); err != nil {
			t.Fatalf("前提が成り立たない: 捨てる前の写しを開けない (%s): %v", env.KeyID, err)
		}
	}

	// 捨てる前の鍵の中身を控える。途中で止まったときに残る、書きかけの写しも置いておく。
	secrets := map[string]string{}
	for _, env := range copies {
		raw, err := os.ReadFile(filepath.Join(w.keyDir, env.KeyID+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var stored struct {
			PrivateKey string `json:"private_key"`
		}
		if err := json.Unmarshal(raw, &stored); err != nil || stored.PrivateKey == "" {
			t.Fatalf("前提が成り立たない: 鍵の中身を読めない: %v", err)
		}
		secrets[env.KeyID] = stored.PrivateKey
		if err := os.WriteFile(filepath.Join(w.keyDir, ".key-left-"+env.KeyID), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	w.at = date(2027, 5, 2) // 1 月の末日から 90 日が過ぎた後
	dropped := w.drop(90)

	if !slices.Equal(dropped, []string{"order-202612", "ship-202701"}) {
		t.Fatalf("捨てた鍵が違う: %v", dropped)
	}
	for _, env := range copies {
		if _, err := w.ring.PrivateKey(env.KeyID); !errors.Is(err, keyring.ErrDestroyed) {
			t.Fatalf("捨てた鍵がまだ使える (%s): %v", env.KeyID, err)
		}
	}
	// 鍵の置き場のどのファイルにも (書きかけの写しを含む)、捨てた鍵の中身が無い。
	entries, err := os.ReadDir(w.keyDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("前提が成り立たない: 鍵の置き場を読めない: %v", err)
	}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(w.keyDir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for name, secret := range secrets {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("捨てた鍵 %s の中身が、%s に残っている", name, entry.Name())
			}
		}
	}
	if _, err := w.opener.Open(context.Background(), request(id)); !errors.Is(err, keyring.ErrDestroyed) {
		t.Fatalf("鍵を捨てた注文の届け先を開いた: %v", err)
	}
}

func TestShipKeyIsKeptUntilLastDayAndDroppedAfter(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	w.pull()
	w.ship(id)

	w.at = time.Date(2027, 3, 31, 23, 59, 59, 0, time.UTC)
	if d := w.check(90)["ship-202612"]; d.Drop || d.Name == "" {
		t.Fatalf("期限の前日に捨てると決めた: %+v", d)
	}
	w.at = time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)
	if d := w.check(180)["ship-202612"]; d.Drop || d.Name == "" {
		t.Fatalf("180 日の店で、90 日で捨てると決めた: %+v", d)
	}
	if d := w.check(90)["ship-202612"]; !d.Drop {
		t.Fatalf("期限が来たのに捨てないと決めた: %+v", d)
	}
}

func TestOrderKeyIsKeptWhileAnyOrderIsUnshipped(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	shipped, waiting := w.order(), w.order()
	w.pull()
	w.ship(shipped)
	if d := w.check(90)["order-202612"]; d.Drop || d.Name == "" {
		t.Fatalf("今月の注文用の鍵を捨てると決めた: %+v", d)
	}
	w.at = date(2027, 1, 5)

	d := w.check(90)["order-202612"]
	if d.Drop || !slices.Equal(d.Orders, []string{waiting}) {
		t.Fatalf("未発送の注文があるのに捨てると決めたか、番号が違う: %+v", d)
	}
	w.ship(waiting)
	if d := w.check(90)["order-202612"]; !d.Drop {
		t.Fatalf("全部発送したのに捨てない: %+v", d)
	}
}

// 外向きのサーバーがまだ預かっている前の月の封は、判断の前に取り込む。
func TestOrderKeyIsKeptForEnvelopeStillAtOuter(t *testing.T) {
	w := newWorld(t, date(2026, 12, 31))
	id := w.order()
	w.at = date(2027, 1, 1)

	d := w.check(90)["order-202612"]

	if d.Drop || !slices.Equal(d.Orders, []string{id}) {
		t.Fatalf("外向きに封が残っていた注文を見落とした: %+v", d)
	}
	if !slices.Equal(w.pulled.Taken, []string{id}) {
		t.Fatalf("調べるときの取り込みの結果を返していない: %+v", w.pulled)
	}
}

func TestOuterRefusesOldKeyAfterCheck(t *testing.T) {
	w := newWorld(t, date(2026, 12, 31))
	oldKey := w.publicKey()
	w.at = date(2027, 1, 1)
	w.check(90)

	if _, code := w.send(oldKey); code != http.StatusBadRequest {
		t.Fatal("切り替えた後に、前の月の鍵の封を受けた")
	}
	if _, code := w.send(w.publicKey()); code != http.StatusCreated {
		t.Fatalf("新しい鍵の封を受けない: %d", code)
	}
}

// 取り込めない封が外向きに残っていれば、その封の鍵は分からない。注文用の鍵は捨てない。
func TestOrderKeyIsKeptWhenOuterHoldsEnvelopeThatCannotBeTaken(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	path := filepath.Join(w.outerDB, "orders", id+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// 版の数字を変えて、内側が「形が正しくない」と断る封にする。
	broken := strings.Replace(string(raw), `"v":1`, `"v":9`, 1)
	if broken == string(raw) {
		t.Fatal("前提が成り立たない: 封を壊せていない")
	}
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	w.at = date(2027, 1, 5)

	d := w.check(90)["order-202612"]

	if d.Drop || !strings.Contains(d.Why, "取り込めない封") {
		t.Fatalf("外向きに封が残っているのに捨てると決めた: %+v", d)
	}
}

// 外向きのサーバーが読めない注文は、預かりの一覧に出ない。その封の鍵は分からないので、注文用の鍵は捨てない。
func TestOrderKeyIsKeptWhenOuterHasUnreadableOrderFile(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	if err := os.WriteFile(filepath.Join(w.outerDB, "orders", id+".json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.at = date(2027, 1, 5)

	d := w.check(90)["order-202612"]

	if d.Drop || !strings.Contains(d.Why, "読めない注文") {
		t.Fatalf("外向きに読めない注文があるのに捨てると決めた: %+v", d)
	}
}

func TestOnlyShipKeysAreDroppedWhenOuterIsDown(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	w.pull()
	w.ship(id)
	w.server.Close()
	w.at = date(2027, 6, 1)

	if dropped := w.drop(90); !slices.Equal(dropped, []string{"ship-202612"}) {
		t.Fatalf("外向きに届かないときに捨てた鍵が違う: %v", dropped)
	}
	if w.unsure == nil {
		t.Fatal("外向きに届かなかったことを、呼ぶ側に返していない")
	}
}

func TestOrderKeyIsKeptWhenStoredEnvelopeIsUnreadable(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	if err := os.WriteFile(filepath.Join(w.envDir, "order-0001-abcd.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.at = date(2027, 1, 5)

	d := w.check(90)["order-202612"]

	if d.Drop || d.Name == "" {
		t.Fatalf("読めない封があるのに捨てると決めた: %+v", d)
	}
	if w.unsure == nil || !strings.Contains(d.Why, "確かめられない") {
		t.Fatalf("読めない封があることを、呼ぶ側に返していない: unsure=%v why=%q", w.unsure, d.Why)
	}
}

// 発送用の鍵が 1 つも無いときも、日数の打ち間違いを黙って通さない。
func TestCheckRejectsBadDaysWithoutShipKeys(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	for _, days := range []int{0, -1, keyring.MaxRetentionDays + 1} {
		if _, err := Check(context.Background(), w.ring, w.client, w.store, days); !errors.Is(err, keyring.ErrBadDays) {
			t.Fatalf("%d 日を受け付けた: %v", days, err)
		}
	}
}

// 前の回が、捨てたと記録した後、ファイルを消す前に止まった鍵は、期限の前でも消す。
func TestKeyRecordedAsDestroyedIsRemovedEvenBeforeDue(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	w.pull()
	w.ship(id)
	w.at = date(2027, 1, 5)
	if d := w.check(90)["ship-202612"]; d.Drop || d.Name == "" || w.unsure != nil {
		t.Fatalf("前提が成り立たない: 期限の前の鍵を捨てると決めた: %+v %v", d, w.unsure)
	}
	record := `{"key_id":"ship-202612","time":"2027-01-05T10:00:00Z"}` + "\n"
	if err := os.WriteFile(filepath.Join(w.keyDir, "destroyed.jsonl"), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}

	dropped := w.drop(90)

	// 注文用の鍵は、月が過ぎて全部発送したので、ふつうの判断で捨てる。
	if !slices.Equal(dropped, []string{"order-202612", "ship-202612"}) {
		t.Fatalf("消し残した鍵を消していない: %v", dropped)
	}
	if _, err := os.Stat(filepath.Join(w.keyDir, "ship-202612.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("消し残した鍵のファイルが残っている: %v", err)
	}
}

func TestCheckAloneDropsNothingAndRejectsBadDays(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	w.pull()
	w.ship(id)
	w.at = date(2027, 6, 1)

	if got := w.check(90); !got["ship-202612"].Drop || !got["order-202612"].Drop {
		t.Fatalf("前提が成り立たない: 捨てると決めた鍵が無い: %+v", got)
	}
	for _, name := range []string{"ship-202612", "order-202612"} {
		if _, err := w.ring.PrivateKey(name); err != nil {
			t.Fatalf("調べただけなのに鍵が使えない: %v", err)
		}
	}
	if _, err := Check(context.Background(), w.ring, w.client, w.store, 0); !errors.Is(err, keyring.ErrBadDays) {
		t.Fatalf("0 日を受け付けた: %v", err)
	}
}

// afterUnreadable は、外向きのサーバーが「読めない注文の数」を返した直後に、1 度だけ hook を動かす。
// 取り込みが終わってから、残りの封を数えるまでの間に、注文が届く場面を作る。
type afterUnreadable struct {
	hook func()
	done bool
}

func (a *afterUnreadable) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err == nil && !a.done && req.URL.Path == "/inner/unreadable" {
		a.done = true
		a.hook()
	}
	return resp, err
}

func TestOrderArrivingDuringCheckDoesNotKeepLastMonthKey(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	w.pull()
	w.ship(id)
	w.at = date(2027, 1, 5)
	var late string
	hook := &afterUnreadable{hook: func() { late = w.order() }}
	w.client.HTTP = &http.Client{Transport: hook}

	d := w.check(90)["order-202612"]

	if !hook.done || late == "" {
		t.Fatal("前提: 調べている最中に注文が届いていない")
	}
	if !d.Drop || w.unsure != nil {
		t.Fatalf("今月の鍵の注文が届いただけで、前の月の鍵を残した: %+v unsure=%v", d, w.unsure)
	}
	if _, err := w.store.Get(late); !errors.Is(err, innerstore.ErrNotFound) {
		t.Fatalf("前提: 届いた注文は、まだ外向きにあるはず: %v", err)
	}
}

// loseStore は、封の保管場所の中身 (目印を含む) が失われ、空の保管場所が作り直された場面を作る。
func (w *world) loseStore() {
	w.t.Helper()
	if err := os.RemoveAll(w.envDir); err != nil {
		w.t.Fatal(err)
	}
	store, err := innerstore.New(w.envDir)
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := store.Since(w.now()); err != nil {
		w.t.Fatal(err)
	}
}

// 保管場所が失われて作り直されると、失われた封の注文が未発送だったかは分からない。
// その後に今月の注文を取り込んで発送しても、前の月の注文用の鍵は捨てない。
func TestOrderKeyIsKeptWhenStoreWasRemadeAfterKey(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	w.order()
	w.pull()
	w.at = date(2027, 1, 5)
	w.loseStore()
	w.rotate()
	id := w.order()
	w.pull()
	w.ship(id)

	d := w.check(90)["order-202612"]

	if w.unsure != nil {
		t.Fatalf("前提: ほかの理由で残していないこと: %v", w.unsure)
	}
	if d.Drop || !strings.Contains(d.Why, "保管場所") {
		t.Fatalf("保管場所が作り直された後に、前の月の注文用の鍵を捨てると決めた: %+v", d)
	}
	// 作り直した後に作った鍵は、次の月には捨てられる。
	w.at = date(2027, 2, 5)
	if d := w.check(90)["order-202701"]; !d.Drop {
		t.Fatalf("作り直した後の鍵まで残した: %+v", d)
	}
}

// 目印の無い保管場所 (目印を置く前の版で作ったものなど) は、いつからあるか分からない。調べた時を始まりにする。
func TestOrderKeyIsKeptWhenStoreHasNoSinceMark(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	w.pull()
	w.ship(id)
	if err := os.Remove(filepath.Join(w.envDir, ".since")); err != nil {
		t.Fatal(err)
	}
	w.at = date(2027, 1, 5)

	d := w.check(90)["order-202612"]

	if d.Drop || w.unsure != nil || !strings.Contains(d.Why, "保管場所") {
		t.Fatalf("目印が無いのに、前の月の注文用の鍵を捨てると決めたか、理由が違う: %+v unsure=%v", d, w.unsure)
	}
}

// 作った時刻の書いていない鍵は、保管場所より前からあるかを確かめられない。
func TestOrderKeyWithoutCreatedTimeIsKept(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	w.pull()
	w.ship(id)
	path := filepath.Join(w.keyDir, "order-202612.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var key map[string]string
	if err := json.Unmarshal(raw, &key); err != nil || key["created"] == "" {
		t.Fatalf("前提: 鍵に作った時刻が書いてある: %v %v", key, err)
	}
	delete(key, "created")
	raw, _ = json.Marshal(key)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	w.at = date(2027, 1, 5)

	d := w.check(90)["order-202612"]

	if d.Drop || w.unsure != nil || !strings.Contains(d.Why, "作った時刻") {
		t.Fatalf("作った時刻の無い鍵を捨てると決めたか、理由が違う: %+v unsure=%v", d, w.unsure)
	}
}

// 壊れた目印は、確かめられないこととして返す。
func TestBrokenSinceMarkIsReportedAsUnsure(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	w.pull()
	w.ship(id)
	if err := os.WriteFile(filepath.Join(w.envDir, ".since"), []byte("いつか\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.at = date(2027, 1, 5)

	d := w.check(90)["order-202612"]

	if d.Drop || w.unsure == nil {
		t.Fatalf("目印を読めないのに、捨てると決めたか、知らせていない: %+v unsure=%v", d, w.unsure)
	}
}

func TestFileWithUnreadableMonthIsKeptAndDoesNotStopOtherKeys(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	w.pull()
	w.ship(id)
	if err := os.WriteFile(filepath.Join(w.keyDir, "order-202613.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.at = date(2027, 6, 1)

	got := w.check(90)

	if d := got["order-202613"]; d.Drop || !strings.Contains(d.Why, "読めない") {
		t.Fatalf("月を読めない名前のファイルを、捨てると決めた: %+v", d)
	}
	if !got["ship-202612"].Drop || !got["order-202612"].Drop {
		t.Fatalf("月を読めない名前のファイルが 1 つあるだけで、ほかの鍵の判断が止まった: %+v", got)
	}
}

// 調べている間に月が変わっても、この回に公開した鍵は捨てない。その鍵の封が、取り込みの後に届いているかもしれない。
func TestKeyPublishedInThisRunIsKeptWhenMonthChangesDuringCheck(t *testing.T) {
	w := newWorld(t, date(2026, 12, 31))
	id := w.order()
	w.pull()
	w.ship(id)
	var late string
	hook := &afterUnreadable{hook: func() {
		late = w.order()
		w.at = date(2027, 1, 1)
	}}
	w.client.HTTP = &http.Client{Transport: hook}

	d := w.check(90)["order-202612"]

	if late == "" || w.publicKey().KeyID != "order-202612" {
		t.Fatal("前提: 公開中の鍵の注文が、取り込みの後に届いていない")
	}
	if d.Drop {
		t.Fatalf("月が変わったので、公開中の鍵を捨てると決めた: %+v", d)
	}
}

// 一覧が 1 ページ埋まっていると、その後ろに前の月の鍵の封があっても見えない。
func TestOrderKeyIsKeptWhenPendingListIsFull(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	id := w.order()
	w.pull()
	w.ship(id)
	w.at = date(2027, 1, 5)
	w.rotate()
	key := w.publicKey()
	// 内側が受けない封 (版の番号が違う) を、今月の鍵で 1 ページ分ためる。
	for i := 0; i < outerPage; i++ {
		w.sendUntakable(key)
	}

	d := w.check(90)["order-202612"]

	if len(w.pulled.Invalid) < outerPage {
		t.Fatalf("前提: 取り込めない封が 1 ページ分たまっていない: %d 件", len(w.pulled.Invalid))
	}
	if d.Drop || w.unsure == nil {
		t.Fatalf("一覧が埋まっているのに、前の月の鍵を捨てると決めた: %+v unsure=%v", d, w.unsure)
	}
}

// 途中で止まっても、それまでに確かめられなかったことは、呼ぶ側に返す。
func TestCheckKeepsUnsureWhenItFailsHalfway(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	w.server.Close()
	if err := os.WriteFile(filepath.Join(w.keyDir, "destroyed.jsonl"), []byte("{broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	report, err := Check(context.Background(), w.ring, w.client, w.store, 90)

	if err == nil || report.Unsure == nil {
		t.Fatalf("途中で止まったときに、確かめられなかったことを落とした: err=%v unsure=%v", err, report.Unsure)
	}
}

// 目印の無い保管場所で、今月の鍵もまだ無いときは、鍵を作る前に目印を置く。
func TestCheckPutsSinceMarkBeforeMakingThisMonthKey(t *testing.T) {
	w := newWorld(t, date(2026, 12, 20))
	if err := os.Remove(filepath.Join(w.envDir, ".since")); err != nil {
		t.Fatal(err)
	}
	w.at = date(2027, 1, 5)
	// 鍵を作った後、保管してある封を読む前に、時計を進める。目印を後で置く作りなら、目印が鍵より後になる。
	hook := &afterUnreadable{hook: func() { w.at = w.at.Add(time.Minute) }}
	w.client.HTTP = &http.Client{Transport: hook}
	w.check(90)
	if !hook.done {
		t.Fatal("前提: 調べている間に時計を進めていない")
	}
	id := w.order()
	w.pull()
	w.ship(id)
	w.at = date(2027, 2, 5)

	if d := w.check(90)["order-202701"]; !d.Drop {
		t.Fatalf("調べる命令が作った今月の鍵が、捨てられなくなった: %+v", d)
	}
}
