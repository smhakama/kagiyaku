package opener

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sealedcheckout.example/sample/internal/envelope"
	"sealedcheckout.example/sample/internal/innerstore"
	"sealedcheckout.example/sample/internal/keyring"
	"sealedcheckout.example/sample/internal/ledger"
)

const orderID = "order-0001-abcd"

// localPermitter は、試験の中で数えて記録する所を直接呼ぶ。
type localPermitter struct{ l *ledger.Ledger }

func (p localPermitter) Permit(_ context.Context, req ledger.Request) (ledger.Record, error) {
	return p.l.Permit(req)
}

// downPermitter は、数えて記録する所が止まっている場合を表す。
type downPermitter struct{ calls int }

func (p *downPermitter) Permit(context.Context, ledger.Request) (ledger.Record, error) {
	p.calls++
	return ledger.Record{}, ledger.ErrUnavailable
}

// testClock は、試験の中で月を進めるための時計。
type testClock struct{ t time.Time }

func (c *testClock) now() time.Time { return c.t }

type fixture struct {
	clock      *testClock
	keys       *keyring.Ring
	store      *innerstore.Store
	ledger     *ledger.Ledger
	ledgerPath string
}

func newFixture(t *testing.T, limit int) fixture {
	t.Helper()
	clock := &testClock{time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)}
	keys, err := keyring.New(t.TempDir(), clock.now)
	if err != nil {
		t.Fatal(err)
	}
	store, err := innerstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ledger.jsonl")
	l, err := ledger.Open(path, limit, clock.now)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{clock: clock, keys: keys, store: store, ledger: l, ledgerPath: path}
}

func (f fixture) put(t *testing.T, id string, content any) {
	t.Helper()
	raw, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	name, pub, err := f.keys.Current(keyring.KindOrder)
	if err != nil {
		t.Fatal(err)
	}
	env, err := envelope.Seal(pub, envelope.PurposeShipping, name, id, raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.Put(env); err != nil {
		t.Fatal(err)
	}
}

func goodAddress(id string) Address {
	return Address{OrderID: id, Name: "試験 太郎", Postal: "100-0001", Address: "東京都千代田区 1-2-3", Phone: "03-0000-0000"}
}

func staff(id string) Request {
	return Request{OrderID: id, Actor: "sato", Role: "shipping", Reason: "今日の出荷", Ref: "ship-20261225"}
}

func TestOpenReturnsAddressAndLeavesRecord(t *testing.T) {
	f := newFixture(t, 5)
	f.put(t, orderID, goodAddress(orderID))
	o := New(f.keys, f.store, localPermitter{f.ledger})

	got, err := o.Open(context.Background(), staff(orderID))

	if err != nil {
		t.Fatalf("開けない: %v", err)
	}
	if got != goodAddress(orderID) {
		t.Fatalf("中身が違う: %+v", got)
	}
	if n, verr := ledger.VerifyFile(f.ledgerPath); verr != nil || n != 1 {
		t.Fatalf("開いたのに記録が 1 件になっていない: n=%d err=%v", n, verr)
	}
}

// 数えて記録する所が止まっていたら、開かない。
func TestOpenDoesNotOpenWhenLedgerIsDown(t *testing.T) {
	f := newFixture(t, 5)
	f.put(t, orderID, goodAddress(orderID))
	down := &downPermitter{}
	o := New(f.keys, f.store, down)

	got, err := o.Open(context.Background(), staff(orderID))

	if !errors.Is(err, ErrNotPermitted) {
		t.Fatalf("記録を書けないのに開いた: %v", err)
	}
	if got != (Address{}) {
		t.Fatalf("エラーなのに中身が返った: %+v", got)
	}
	if down.calls != 1 {
		t.Fatalf("試験の前提が成り立っていない: 許可を求めた回数=%d", down.calls)
	}
}

func TestOpenStopsAtDailyLimit(t *testing.T) {
	f := newFixture(t, 2)
	ids := []string{"order-0001-abcd", "order-0002-abcd", "order-0003-abcd"}
	for _, id := range ids {
		f.put(t, id, goodAddress(id))
	}
	o := New(f.keys, f.store, localPermitter{f.ledger})
	for _, id := range ids[:2] {
		if _, err := o.Open(context.Background(), staff(id)); err != nil {
			t.Fatal(err)
		}
	}

	got, err := o.Open(context.Background(), staff(ids[2]))

	if !errors.Is(err, ErrNotPermitted) || !errors.Is(err, ledger.ErrOverLimit) {
		t.Fatalf("上限を超えたのに開いた: %v", err)
	}
	if got != (Address{}) {
		t.Fatal("上限を超えたのに中身が返った")
	}
}

func TestOpenRequiresReasonAndRefForStaff(t *testing.T) {
	f := newFixture(t, 5)
	f.put(t, orderID, goodAddress(orderID))
	o := New(f.keys, f.store, localPermitter{f.ledger})
	req := staff(orderID)
	req.Ref = ""

	_, err := o.Open(context.Background(), req)

	if !errors.Is(err, ErrNotPermitted) {
		t.Fatalf("突き合わせる値が無いのに開いた: %v", err)
	}
}

// 封の中の注文の番号が、頼まれた注文と違えば、中身を返さない。
func TestOpenRejectsContentForAnotherOrder(t *testing.T) {
	f := newFixture(t, 5)
	f.put(t, orderID, goodAddress("order-9999-zzzz"))
	o := New(f.keys, f.store, localPermitter{f.ledger})

	got, err := o.Open(context.Background(), staff(orderID))

	if !errors.Is(err, ErrBadContent) || got != (Address{}) {
		t.Fatalf("中の注文の番号が違うのに中身が返った: %v %+v", err, got)
	}
}

// 封の中身は外から来た入力である。仕込みのある中身は受け付けない。
func TestOpenRejectsMaliciousContent(t *testing.T) {
	cases := map[string]any{
		"制御文字 (端末の画面を書き換える文字)": Address{OrderID: orderID, Name: "a\x1b[2J", Address: "x"},
		"改行":          Address{OrderID: orderID, Name: "a\nb", Address: "x"},
		"長すぎる値":       Address{OrderID: orderID, Name: strings.Repeat("あ", 201), Address: "x"},
		"知らない項目":      map[string]string{"order_id": orderID, "name": "a", "address": "x", "extra": "y"},
		"名前が無い":       Address{OrderID: orderID, Address: "x"},
		"JSON でない":    "just a string",
		"表示の向きを変える文字": Address{OrderID: orderID, Name: "abc\u202Etxt", Address: "x"},
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, 5)
			f.put(t, orderID, content)
			o := New(f.keys, f.store, localPermitter{f.ledger})

			got, err := o.Open(context.Background(), staff(orderID))

			if !errors.Is(err, ErrBadContent) || got != (Address{}) {
				t.Fatalf("受け付けてはいけない中身が通った: %v %+v", err, got)
			}
		})
	}
}

func TestOpenUnknownOrderDoesNotAskLedger(t *testing.T) {
	f := newFixture(t, 5)
	down := &downPermitter{}
	o := New(f.keys, f.store, down)

	_, err := o.Open(context.Background(), staff("order-9999-zzzz"))

	if !errors.Is(err, innerstore.ErrNotFound) || down.calls != 0 {
		t.Fatalf("無い注文で許可を求めた: err=%v calls=%d", err, down.calls)
	}
}

func TestShipResealsWithShipMonthKeyAndLeavesOneRecord(t *testing.T) {
	f := newFixture(t, 5)
	f.put(t, orderID, goodAddress(orderID))
	before, _ := f.store.Get(orderID)
	f.clock.t = time.Date(2027, 1, 5, 10, 0, 0, 0, time.UTC) // 注文の次の月に発送する
	o := New(f.keys, f.store, localPermitter{f.ledger})

	got, resealed, err := o.Ship(context.Background(), staff(orderID))

	if err != nil || !resealed || got != goodAddress(orderID) {
		t.Fatalf("発送できない: %+v %v %v", got, resealed, err)
	}
	after, err := f.store.Get(orderID)
	if err != nil || before.KeyID != "order-202612" || after.KeyID != "ship-202701" || after.Sealed == before.Sealed {
		t.Fatalf("発送の月の鍵で封をし直していない: %s → %s %v", before.KeyID, after.KeyID, err)
	}
	if n, verr := ledger.VerifyFile(f.ledgerPath); verr != nil || n != 1 {
		t.Fatalf("記録が 1 件になっていない: n=%d err=%v", n, verr)
	}
	// し直した封の中身が、元と同じであること。
	if again, err := o.Open(context.Background(), staff(orderID)); err != nil || again != got {
		t.Fatalf("し直した封の中身が違う: %+v %v", again, err)
	}
}

// 2 度目の発送で封をし直すと、鍵を捨てる時期が延びてしまう。
func TestShipAgainDoesNotExtendLifetime(t *testing.T) {
	f := newFixture(t, 5)
	f.put(t, orderID, goodAddress(orderID))
	o := New(f.keys, f.store, localPermitter{f.ledger})
	if _, _, err := o.Ship(context.Background(), staff(orderID)); err != nil {
		t.Fatal(err)
	}
	first, _ := f.store.Get(orderID)
	f.clock.t = time.Date(2027, 2, 1, 10, 0, 0, 0, time.UTC)

	got, resealed, err := o.Ship(context.Background(), staff(orderID))

	if err != nil || resealed || got != goodAddress(orderID) {
		t.Fatalf("2 度目の発送の返事が違う: %+v %v %v", got, resealed, err)
	}
	if second, _ := f.store.Get(orderID); second != first {
		t.Fatalf("2 度目の発送で封をし直した: %s", second.KeyID)
	}
}

// failingStore は、置き換えに失敗する保管場所。
type failingStore struct {
	*innerstore.Store
	calls int
}

func (s *failingStore) Replace(_, _ envelope.Envelope) error {
	s.calls++
	return errors.New("書けない")
}

func TestShipDoesNotHandOverAddressWhenResealFails(t *testing.T) {
	f := newFixture(t, 5)
	f.put(t, orderID, goodAddress(orderID))
	store := &failingStore{Store: f.store}
	o := New(f.keys, store, localPermitter{f.ledger})

	got, resealed, err := o.Ship(context.Background(), staff(orderID))

	if !errors.Is(err, ErrNotResealed) || resealed || got != (Address{}) || store.calls != 1 {
		t.Fatalf("封をし直せないのに届け先を渡した: %+v %v %v calls=%d", got, resealed, err, store.calls)
	}
}

// noShipKey は、発送用の鍵を出せない鍵の置き場。
type noShipKey struct{ *keyring.Ring }

func (noShipKey) ShipKey() (string, []byte, error) { return "", nil, errors.New("鍵を作れない") }

func TestShipDoesNotHandOverAddressWhenShipKeyIsUnavailable(t *testing.T) {
	f := newFixture(t, 5)
	f.put(t, orderID, goodAddress(orderID))
	before, _ := f.store.Get(orderID)
	o := New(noShipKey{f.keys}, f.store, localPermitter{f.ledger})

	got, resealed, err := o.Ship(context.Background(), staff(orderID))

	if !errors.Is(err, ErrNotResealed) || resealed || got != (Address{}) {
		t.Fatalf("発送用の鍵が無いのに届け先を渡した: %+v %v %v", got, resealed, err)
	}
	if after, _ := f.store.Get(orderID); after.KeyID != before.KeyID || after.Sealed != before.Sealed {
		t.Fatalf("し直せなかったのに、保管してある封が変わった")
	}
}

func TestShipDoesNothingWhenLedgerIsDown(t *testing.T) {
	f := newFixture(t, 5)
	f.put(t, orderID, goodAddress(orderID))
	before, _ := f.store.Get(orderID)
	down := &downPermitter{}

	got, _, err := New(f.keys, f.store, down).Ship(context.Background(), staff(orderID))

	if !errors.Is(err, ErrNotPermitted) || got != (Address{}) || down.calls != 1 {
		t.Fatalf("許可が無いのに発送した: %v calls=%d", err, down.calls)
	}
	if after, _ := f.store.Get(orderID); after != before {
		t.Fatal("許可が無いのに封が変わった")
	}
}
