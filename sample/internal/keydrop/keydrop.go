// Package keydrop は、配送の鍵のうち、捨ててよいものを決めて捨てる。
//
// 発送用の鍵は、発送の月の末日から、店が決めた日数が過ぎたら捨てる。
// 注文用の鍵は、その月の注文がすべて発送された後に捨てる。
// 確かめられないことがあるときは、捨てない側に倒す。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §4・§5.2
package keydrop

import (
	"context"
	"errors"
	"fmt"

	"sealedcheckout.example/sample/internal/innerstore"
	"sealedcheckout.example/sample/internal/keyring"
	"sealedcheckout.example/sample/internal/puller"
)

// Decision は、鍵 1 つについての判断。
type Decision struct {
	Name string
	Drop bool
	Why  string
	// Orders は、捨てない理由になった、未発送の注文の番号。
	Orders []string
}

// Rotate は、今月の注文用の鍵を (無ければ) 作り、公開鍵を外向きのサーバーへ届ける。
// 届けた後、外向きのサーバーは、前の月の鍵の封を受けない。
func Rotate(ctx context.Context, ring *keyring.Ring, client *puller.OuterClient) (string, error) {
	name, pub, err := ring.Current(keyring.KindOrder)
	if err != nil {
		return "", err
	}
	return name, client.PublishKey(ctx, name, pub)
}

// collect は、前の月までの鍵の封が、外向きのサーバーに残っていないことを確かめる。取り込みの結果も返す。
// 先に今月の鍵へ切り替えるので、確かめた後に、前の月の鍵の封が新しく入ることは、ふつうは無い
// (遅れて届いた切り替えが公開鍵を戻す場合は別。sample/README.md の「弱い所」)。
func collect(ctx context.Context, ring *keyring.Ring, client *puller.OuterClient, store *innerstore.Store) (puller.Result, error) {
	if _, err := Rotate(ctx, ring, client); err != nil {
		return puller.Result{}, err
	}
	result, err := puller.Pull(ctx, client, store)
	if err != nil {
		return result, err
	}
	unreadable, err := client.Unreadable(ctx)
	if err != nil {
		return result, err
	}
	if unreadable > 0 { // 守り:外向きの読めない注文
		return result, fmt.Errorf("keydrop: 外向きのサーバーに、読めない注文のファイルがある (%d 件)", unreadable)
	}
	pending, err := client.Pending(ctx)
	if err != nil {
		return result, err
	}
	if len(pending) > 0 { // 守り:外向きに残った封
		return result, fmt.Errorf("keydrop: 外向きのサーバーに、取り込めない封が残っている (%d 件以上)", len(pending))
	}
	return result, nil
}

// Check は、置いてある鍵の 1 つずつについて、捨ててよいかを決める。鍵は捨てない。
// 注文用の鍵を調べるために、今月の鍵への切り替えと、封の取り込みは行う。取り込みの結果も返す (呼ぶ側が人に見せる)。
// 外向きのサーバーに届かないときなど、確かめられなかったことがあっても、発送用の鍵の判断は返す。
// 確かめられなかったことは、3 つ目の値で返す (呼ぶ側が人に知らせる)。
func Check(ctx context.Context, ring *keyring.Ring, client *puller.OuterClient, store *innerstore.Store, days int) ([]Decision, puller.Result, error, error) {
	if !keyring.ValidDays(days) {
		return nil, puller.Result{}, nil, keyring.ErrBadDays
	}
	pulled, collectErr := collect(ctx, ring, client, store)
	byKey, storeErr := store.OrdersByKey()
	unsure := errors.Join(collectErr, storeErr)
	names, err := ring.Names()
	if err != nil {
		return nil, pulled, unsure, err
	}
	decisions := make([]Decision, 0, len(names))
	for _, name := range names {
		d, err := decide(ring, name, days, byKey[name], unsure)
		if err != nil {
			return nil, pulled, unsure, err
		}
		decisions = append(decisions, d)
	}
	return decisions, pulled, unsure, nil
}

func decide(ring *keyring.Ring, name string, days int, unshipped []string, unsure error) (Decision, error) {
	gone, err := ring.IsDestroyed(name)
	if err != nil {
		return Decision{}, err
	}
	// 前の回が、捨てたと記録した後、ファイルを消す前に止まった鍵。もう使えないので、条件を見ずに消す。
	if gone { // 守り:消し残した鍵
		return Decision{Name: name, Drop: true, Why: "捨てたと記録したのに、ファイルが残っている"}, nil
	}
	if keyring.IsShipKey(name) {
		return decideShip(ring, name, days)
	}
	return decideOrder(ring, name, unshipped, unsure)
}

func decideShip(ring *keyring.Ring, name string, days int) (Decision, error) {
	due, err := keyring.ShipKeyDue(name, days, ring.Now())
	if err != nil {
		return Decision{}, err
	}
	if !due { // 守り:期限の前
		return Decision{Name: name, Why: fmt.Sprintf("発送の月の末日から %d 日が過ぎていない", days)}, nil
	}
	return Decision{Name: name, Drop: true, Why: fmt.Sprintf("発送の月の末日から %d 日が過ぎた", days)}, nil
}

func decideOrder(ring *keyring.Ring, name string, unshipped []string, orderErr error) (Decision, error) {
	past, err := keyring.IsPast(name, ring.Now())
	if err != nil {
		return Decision{}, err
	}
	if !past {
		return Decision{Name: name, Why: "今月か先の月の鍵"}, nil
	}
	if orderErr != nil { // 守り:確かめられなければ捨てない
		return Decision{Name: name, Why: "未発送の注文が無いことを確かめられない: " + orderErr.Error()}, nil
	}
	if len(unshipped) > 0 { // 守り:未発送の注文
		return Decision{Name: name, Why: "未発送の注文がある", Orders: unshipped}, nil
	}
	return Decision{Name: name, Drop: true, Why: "その月の注文がすべて発送された"}, nil
}

// Apply は、捨てると決めた鍵を捨て、捨てた鍵の名前を返す。戻せない。
func Apply(ring *keyring.Ring, decisions []Decision) ([]string, error) {
	var dropped []string
	var errs []error
	for _, d := range decisions {
		if !d.Drop {
			continue
		}
		if err := ring.Destroy(d.Name); err != nil {
			errs = append(errs, err)
			continue
		}
		dropped = append(dropped, d.Name)
	}
	return dropped, errors.Join(errs...)
}
