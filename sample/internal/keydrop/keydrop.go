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
	"time"

	"sealedcheckout.example/sample/internal/innerstore"
	"sealedcheckout.example/sample/internal/keyring"
	"sealedcheckout.example/sample/internal/puller"
)

// outerPage は、外向きのサーバーが預かりの一覧を 1 回に返す件数 (outer の maxPending と同じ)。
const outerPage = 100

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

// Report は、Check の結果。
type Report struct {
	Decisions []Decision
	// Pulled は、調べるときに行った取り込みの結果 (呼ぶ側が人に見せる)。
	Pulled puller.Result
	// Unsure は、確かめられなかったこと。nil でなければ、過去の月の注文用の鍵は残してある (呼ぶ側が人に知らせる)。
	Unsure error
}

// collect は、前の月までの鍵の封が、外向きのサーバーに残っていないことを確かめる。取り込みの結果も返す。
// 先に今月の鍵へ切り替えるので、確かめた後に、前の月の鍵の封が新しく入ることは、ふつうは無い
// (遅れて届いた切り替えが公開鍵を戻す場合は別。sample/README.md の「弱い所」)。
// 1 つ目の値は、公開した今月の注文用の鍵の名前 (切り替えられなかったときは空)。
func collect(ctx context.Context, ring *keyring.Ring, client *puller.OuterClient, store *innerstore.Store) (string, puller.Result, error) {
	current, err := Rotate(ctx, ring, client)
	if err != nil {
		return "", puller.Result{}, err
	}
	result, err := puller.Pull(ctx, client, store)
	return current, result, errors.Join(err, leftAtOuter(ctx, client, current))
}

// leftAtOuter は、取り込みの後に、前の月までの鍵の封が外向きのサーバーに残っていれば、エラーを返す。
func leftAtOuter(ctx context.Context, client *puller.OuterClient, current string) error {
	unreadable, err := client.Unreadable(ctx)
	if err != nil {
		return err
	}
	if unreadable > 0 { // 守り:外向きの読めない注文
		return fmt.Errorf("keydrop: 外向きのサーバーに、読めない注文のファイルがある (%d 件)", unreadable)
	}
	pending, err := client.Pending(ctx)
	if err != nil {
		return err
	}
	// 一覧が 1 ページ埋まっていると、その後ろにある封が見えない。
	if len(pending) >= outerPage { // 守り:一覧が埋まっていれば確かめられない
		return fmt.Errorf("keydrop: 外向きのサーバーに、取り込めない封が %d 件以上残っている", len(pending))
	}
	// 取り込みの後に届いた、今月の鍵の封は数えない。前の月の鍵を捨ててよいかには関わらない。
	left := 0
	for _, p := range pending {
		if p.Envelope == nil || p.Envelope.KeyID != current { // 守り:今月の鍵の封だけ数えない
			left++
		}
	}
	if left > 0 { // 守り:外向きに残った封
		return fmt.Errorf("keydrop: 外向きのサーバーに、取り込めない封が残っている (%d 件以上)", left)
	}
	return nil
}

// stored は、保管してある封を、封をした鍵の名前ごとに返す。
// 読む前に、保管場所を書き切る。前の回が封の置き換えを書き切れずに止まっていても、書き切った封だけを根拠にするため。
func stored(store *innerstore.Store) (map[string][]string, error) {
	if err := store.Sync(); err != nil {
		return nil, err
	}
	return store.OrdersByKey()
}

// Check は、置いてある鍵の 1 つずつについて、捨ててよいかを決める。鍵は捨てない。
// 注文用の鍵を調べるために、今月の鍵への切り替えと、封の取り込みは行う。
// 外向きのサーバーに届かないときなど、確かめられなかったことがあっても、発送用の鍵の判断は返す。
func Check(ctx context.Context, ring *keyring.Ring, client *puller.OuterClient, store *innerstore.Store, days int) (Report, error) {
	if !keyring.ValidDays(days) {
		return Report{}, keyring.ErrBadDays
	}
	// 目印は、今月の鍵を作る (collect) より前に見る。目印が無ければ、ここで置かれる。
	since, sinceErr := store.Since(ring.Now())
	current, pulled, collectErr := collect(ctx, ring, client, store)
	byKey, storeErr := stored(store)
	report := Report{Pulled: pulled, Unsure: errors.Join(sinceErr, collectErr, storeErr)}
	names, err := ring.Names()
	if err != nil {
		return report, err
	}
	for _, name := range names {
		d, err := decide(ring, name, days, orders{unshipped: byKey[name], since: since, unsure: report.Unsure, current: current})
		if err != nil {
			return report, fmt.Errorf("keydrop: 鍵 %q を調べられない: %w", name, err)
		}
		report.Decisions = append(report.Decisions, d)
	}
	return report, nil
}

// orders は、注文用の鍵を捨ててよいかを決める材料。
type orders struct {
	unshipped []string
	// since は、封の保管場所をいつから使っているか。
	since  time.Time
	unsure error
	// current は、この回に公開した今月の注文用の鍵の名前。
	current string
}

func decide(ring *keyring.Ring, name string, days int, o orders) (Decision, error) {
	// 月が正しくない名前のファイル (人が置いたもの) は、残す。ほかの鍵の判断は止めない。
	if _, _, err := keyring.Parse(name, ring.Now().Location()); err != nil { // 守り:名前を読めない鍵は残す
		return Decision{Name: name, Why: "鍵の名前の月を読めない"}, nil
	}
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
	return decideOrder(ring, name, o)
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

func decideOrder(ring *keyring.Ring, name string, o orders) (Decision, error) {
	past, err := keyring.IsPast(name, ring.Now())
	if err != nil {
		return Decision{}, err
	}
	if !past {
		return Decision{Name: name, Why: "今月か先の月の鍵"}, nil
	}
	// 調べている間に月が変わっても、この回に公開した鍵と、それより後の月の鍵は捨てない。名前は年月の順に並ぶ。
	if o.current != "" && name >= o.current { // 守り:公開した鍵は捨てない
		return Decision{Name: name, Why: "この回に公開した鍵か、それより後の月の鍵"}, nil
	}
	if o.unsure != nil { // 守り:確かめられなければ捨てない
		return Decision{Name: name, Why: "未発送の注文が無いことを確かめられない: " + o.unsure.Error()}, nil
	}
	if len(o.unshipped) > 0 { // 守り:未発送の注文
		return Decision{Name: name, Why: "未発送の注文がある", Orders: o.unshipped}, nil
	}
	// 保管場所が鍵より後に作られていれば、その鍵の封を全部は持っていないかもしれない (失われて作り直された場合)。
	created, err := ring.Created(name)
	if err != nil { // 守り:作った時刻を読めない鍵は捨てない
		return Decision{Name: name, Why: "鍵を作った時刻を読めない。鍵のファイルを確かめる: " + err.Error()}, nil
	}
	if created.Before(o.since) { // 守り:保管場所が鍵より新しければ捨てない
		return Decision{Name: name, Why: "封の保管場所が、この鍵を作った後にできている。保管場所を確かめる"}, nil
	}
	return Decision{Name: name, Drop: true, Why: "その鍵の封が、保管場所にも外向きのサーバーにも見つからなかった"}, nil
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
