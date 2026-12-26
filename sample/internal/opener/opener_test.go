package opener

import (
	"context"
	"crypto/hpke"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sealedcheckout.example/sample/internal/envelope"
	"sealedcheckout.example/sample/internal/innerstore"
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

type fixture struct {
	priv       hpke.PrivateKey
	pub        []byte
	store      *innerstore.Store
	ledger     *ledger.Ledger
	ledgerPath string
}

func newFixture(t *testing.T, limit int) fixture {
	t.Helper()
	priv, pub, err := envelope.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	store, err := innerstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ledger.jsonl")
	l, err := ledger.Open(path, limit, func() time.Time { return time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	return fixture{priv: priv, pub: pub, store: store, ledger: l, ledgerPath: path}
}

func (f fixture) put(t *testing.T, id string, content any) {
	t.Helper()
	raw, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	env, err := envelope.Seal(f.pub, envelope.PurposeShipping, "k1", id, raw)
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
	o := New(f.priv, f.store, localPermitter{f.ledger})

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
	o := New(f.priv, f.store, down)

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
	o := New(f.priv, f.store, localPermitter{f.ledger})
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
	o := New(f.priv, f.store, localPermitter{f.ledger})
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
	o := New(f.priv, f.store, localPermitter{f.ledger})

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
			o := New(f.priv, f.store, localPermitter{f.ledger})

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
	o := New(f.priv, f.store, down)

	_, err := o.Open(context.Background(), staff("order-9999-zzzz"))

	if !errors.Is(err, innerstore.ErrNotFound) || down.calls != 0 {
		t.Fatalf("無い注文で許可を求めた: err=%v calls=%d", err, down.calls)
	}
}
