package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kagiyaku.example/sample/internal/envelope"
	"kagiyaku.example/sample/internal/watchlist"
)

const watchTestShop = "http://127.0.0.1:8098"

func getOuter(t *testing.T, path string) (int, []byte) {
	t.Helper()
	resp, err := http.Get(os.Getenv("KY_OUTER_URL") + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

// prepareWatch は、内側の署名の鍵を作り、人の鍵で認めた書き付けを置く。人の公開鍵を返す。
func prepareWatch(t *testing.T, expiresAt time.Time) ed25519.PublicKey {
	t.Helper()
	t.Setenv("KY_WATCH_SHOP", watchTestShop)
	if err := watchKey(); err != nil {
		t.Fatal(err)
	}
	inner, err := watchlist.LoadKeyFile(watchKeyPath())
	if err != nil {
		t.Fatal(err)
	}
	rootPub, rootPriv, _ := ed25519.GenerateKey(nil)
	signed, err := watchlist.Sign(watchlist.KindEndorsement, watchlist.Endorsement{
		Kind: watchlist.KindEndorsement, Shop: watchTestShop,
		InnerPublicKey: base64.StdEncoding.EncodeToString(inner.Public().(ed25519.PublicKey)), ExpiresAt: expiresAt,
	}, rootPriv)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(signed)
	if err := os.WriteFile(endorsementPath(), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return rootPub
}

func TestRotateWithoutWatchShopPublishesNoList(t *testing.T) {
	useOuter(t)
	t.Setenv("KY_WATCH_SHOP", "")
	if err := rotate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if code, _ := getOuter(t, "/watch/pubkeys.json"); code != http.StatusNotFound {
		t.Fatalf("見守りを使わない店なのに、一覧が出ている: %d", code)
	}
}

// 内側が届けた一覧が、人の公開鍵から確かめられ、画面が受け取る公開鍵と合う。
func TestRotatePublishesPubKeyListThatVerifiesAndMatchesServedKey(t *testing.T) {
	useOuter(t)
	rootPub := prepareWatch(t, time.Now().Add(24*time.Hour))
	if err := rotate(context.Background()); err != nil {
		t.Fatal(err)
	}
	code, raw := getOuter(t, "/watch/pubkeys.json")
	var bundle watchlist.PubKeyBundle
	if code != http.StatusOK || json.Unmarshal(raw, &bundle) != nil {
		t.Fatalf("一覧を読めない: %d %s", code, raw)
	}
	list, err := watchlist.VerifyPubKeys(bundle, rootPub, watchTestShop, time.Now())
	if err != nil {
		t.Fatalf("一覧を確かめられない: %v", err)
	}
	_, raw = getOuter(t, "/api/pubkey")
	var served struct {
		KeyID     string `json:"key_id"`
		PublicKey string `json:"public_key"`
	}
	if err := json.Unmarshal(raw, &served); err != nil {
		t.Fatal(err)
	}
	if err := list.Check(served.KeyID, envelope.PurposeShipping, served.PublicKey); err != nil {
		t.Fatalf("配っている公開鍵が、一覧と合わない: %v", err)
	}
	// 別の人の鍵からは、確かめられない。
	otherPub, _, _ := ed25519.GenerateKey(nil)
	if _, err := watchlist.VerifyPubKeys(bundle, otherPub, watchTestShop, time.Now()); !errors.Is(err, watchlist.ErrSignature) {
		t.Fatalf("別の人の鍵で通った: %v", err)
	}
}

func TestRotateFailsWhenWatchIsOnButNotPrepared(t *testing.T) {
	useOuter(t)
	t.Setenv("KY_WATCH_SHOP", watchTestShop)
	if err := rotate(context.Background()); err == nil {
		t.Fatal("署名の鍵が無いのに、成功で終わった")
	}
	if code, _ := getOuter(t, "/watch/pubkeys.json"); code != http.StatusNotFound {
		t.Fatalf("署名していない一覧が出ている: %d", code)
	}
	// 一覧を作れないときは、公開鍵も届けない (一覧を先に届ける順序。公開鍵だけが配られると、誤って受付が止まる)。
	if code, _ := getOuter(t, "/api/pubkey"); code == http.StatusOK {
		t.Fatal("一覧を作れなかったのに、公開鍵だけが届いている")
	}
}

func TestWatchKeyDoesNotOverwrite(t *testing.T) {
	useOuter(t)
	if err := watchKey(); err != nil {
		t.Fatal(err)
	}
	if err := watchKey(); err == nil {
		t.Fatal("すでにある署名の鍵を作り直した")
	}
}

// 受付を止める札が立っている間は、封を取りに行かない。
// 2026-12-29 の 2 回目の点検 (B2): 月が替わって最初の命令が drop-keys でも、公開鍵の一覧を届ける。
func TestDropKeysPublishesPubKeyListThatMatchesServedKey(t *testing.T) {
	useOuter(t)
	rootPub := prepareWatch(t, time.Now().Add(24*time.Hour))
	if err := pull(context.Background()); err != nil { // 封の保管場所を用意する
		t.Fatal(err)
	}
	if err := dropKeys(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	code, raw := getOuter(t, "/watch/pubkeys.json")
	var bundle watchlist.PubKeyBundle
	if code != http.StatusOK || json.Unmarshal(raw, &bundle) != nil {
		t.Fatalf("drop-keys の後に、一覧が出ていない: %d %s", code, raw)
	}
	list, err := watchlist.VerifyPubKeys(bundle, rootPub, watchTestShop, time.Now())
	if err != nil {
		t.Fatalf("一覧を確かめられない: %v", err)
	}
	_, raw = getOuter(t, "/api/pubkey")
	var served struct {
		KeyID     string `json:"key_id"`
		PublicKey string `json:"public_key"`
	}
	if err := json.Unmarshal(raw, &served); err != nil {
		t.Fatal(err)
	}
	if err := list.Check(served.KeyID, envelope.PurposeShipping, served.PublicKey); err != nil {
		t.Fatalf("配っている公開鍵が、一覧と合わない: %v", err)
	}
}

// 2026-12-29 の 3 回目の点検 (C1): 一覧を届けられなくても、鍵を捨てる調べは最後まで進み、失敗として終わる
// (一覧の失敗で、発送用の鍵を捨てる処理まで止めない)。
func TestDropKeysGoesOnAndFailsWhenWatchListCannotBePublished(t *testing.T) {
	useOuter(t)
	if err := pull(context.Background()); err != nil { // 封の保管場所を用意する
		t.Fatal(err)
	}
	t.Setenv("KY_WATCH_SHOP", watchTestShop) // 見守りは有効だが、署名の鍵と書き付けが無い
	if code, _ := getOuter(t, "/api/pubkey"); code == http.StatusOK {
		t.Fatal("前提: まだ公開鍵は届いていないはず")
	}
	err := dropKeys(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "公開鍵の一覧を届けられなかった") {
		t.Fatalf("一覧を届けられなかったのに、失敗として知らせない: %v", err)
	}
	// 調べ (今月の鍵への切り替え) まで進んでいる。
	if code, _ := getOuter(t, "/api/pubkey"); code != http.StatusOK {
		t.Fatalf("鍵を捨てる調べが、一覧の失敗で止まった: %d", code)
	}
}

func TestPullAndDropKeysRefuseWhileHalted(t *testing.T) {
	dir := useOuter(t)
	if err := pull(context.Background()); err != nil {
		t.Fatalf("前提: 札が無ければ取りに行ける: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "watch"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "watch", "halted"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := pull(context.Background()); !errors.Is(err, errHalted) {
		t.Fatalf("pull: got %v", err)
	}
	if err := dropKeys(context.Background(), nil); !errors.Is(err, errHalted) {
		t.Fatalf("drop-keys: got %v", err)
	}
}
