package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"kagiyaku.example/sample/internal/clock"
	"kagiyaku.example/sample/internal/envelope"
	"kagiyaku.example/sample/internal/keyring"
	"kagiyaku.example/sample/internal/puller"
	"kagiyaku.example/sample/internal/watchlist"
)

// 見守り (spec: docs/spec/design-skeleton.md §10)。
// 見本では、内側の署名の鍵を、ほかの内側の仕事と同じ置き場のファイルに置く。
// 設計では、開封係に持たせず、取り出せない所に置く (見本は、そこを示さない)。

// watchListDays は、公開鍵の一覧の期限。月ごとに作り直すので、1 か月と少しにする。
const watchListDays = 40

var errHalted = errors.New("受付を止めている。封を取りに行かない (再開は、係が watchdesk resume で行う)")

func watchDir() string        { return filepath.Join(dataDir(), "watch") }
func watchKeyPath() string    { return filepath.Join(watchDir(), "inner-sign.key") }
func endorsementPath() string { return filepath.Join(watchDir(), "endorsement.json") }
func haltMarkPath() string    { return filepath.Join(watchDir(), "halted") }

// checkNotHalted は、受付を止める札が立っていたら、エラーを返す。札を確かめられないときも、止まっているものとして扱う。
func checkNotHalted() error {
	if _, err := os.Stat(haltMarkPath()); !errors.Is(err, os.ErrNotExist) { // 守り:札があれば封を取りに行かない
		return errHalted
	}
	return nil
}

// watchKey は、内側の署名の鍵を作り、公開鍵を表示する。人が、この公開鍵を期限つきで認める (watchsign endorse)。
func watchKey() error {
	pub, err := watchlist.GenerateKeyFile(watchKeyPath())
	if err != nil {
		return err
	}
	fmt.Println(base64.StdEncoding.EncodeToString(pub))
	return nil
}

// buildWatchBundle は、今月の公開鍵の一覧に署名し、人の鍵の書き付けと組にする。
func buildWatchBundle(shop, keyID string, publicKey []byte, now time.Time) (watchlist.PubKeyBundle, error) {
	key, err := watchlist.LoadKeyFile(watchKeyPath())
	if err != nil {
		return watchlist.PubKeyBundle{}, fmt.Errorf("内側の署名の鍵を読めない (先に inner watch-key を行う): %w", err)
	}
	raw, err := os.ReadFile(endorsementPath())
	if err != nil {
		return watchlist.PubKeyBundle{}, fmt.Errorf("人の鍵の書き付けを読めない (watchsign endorse で作って置く): %w", err)
	}
	var endorsement watchlist.Signed
	if err := json.Unmarshal(raw, &endorsement); err != nil {
		return watchlist.PubKeyBundle{}, fmt.Errorf("人の鍵の書き付けの形が正しくない: %w", err)
	}
	now = now.UTC().Truncate(time.Second) // 秒より細かい時刻は、JavaScript の側で読み方が分かれるので、落とす
	list, err := watchlist.Sign(watchlist.KindPubKeys, watchlist.PubKeys{
		Kind: watchlist.KindPubKeys, Shop: shop, IssuedAt: now, ExpiresAt: now.AddDate(0, 0, watchListDays),
		Keys: []watchlist.Key{{KeyID: keyID, Purpose: envelope.PurposeShipping, PublicKey: base64.StdEncoding.EncodeToString(publicKey)}},
	}, key)
	if err != nil {
		return watchlist.PubKeyBundle{}, err
	}
	return watchlist.PubKeyBundle{List: list, Endorsement: endorsement}, nil
}

// publishWatch は、公開鍵の一覧を外向きのサーバーへ届ける。KY_WATCH_SHOP が無ければ、見守りを使わない店として、何もしない。
func publishWatch(ctx context.Context, ring *keyring.Ring, client *puller.OuterClient) error {
	shop := os.Getenv("KY_WATCH_SHOP")
	if shop == "" {
		return nil
	}
	keyID, pub, err := ring.Current(keyring.KindOrder)
	if err != nil {
		return err
	}
	bundle, err := buildWatchBundle(shop, keyID, pub, clock.Now())
	if err != nil {
		return err
	}
	if err := client.PublishWatchKeys(ctx, bundle); err != nil {
		return err
	}
	fmt.Printf("公開鍵の一覧に署名して届けた: %s\n", keyID)
	return nil
}
