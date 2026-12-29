// Package puller は、内側が外向きのサーバーへ「取りに行く」処理を持つ。
// つなぐ向きは、いつも内側から外向きへである。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §2・§5.1
package puller

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"kagiyaku.example/sample/internal/envelope"
	"kagiyaku.example/sample/internal/innerstore"
	"kagiyaku.example/sample/internal/keyring"
)

const (
	maxResponseBytes = 4 * 1024 * 1024
	// maxRounds は、1 回の取り込みで外向きのサーバーへ聞きに行く回数の上限。
	maxRounds = 1000
	// maxPendingPerResponse は、1 回の返事で受け付ける預かりの件数の上限。外向きのサーバーは 100 件ずつ返す。
	maxPendingPerResponse = 1000
)

var (
	ErrResponseTooLarge = errors.New("puller: 外向きのサーバーの返事が大きすぎる")
	ErrTooManyRounds    = errors.New("puller: 聞きに行く回数の上限に達した。まだ残りがあるかもしれない")
)

// StatusError は、外向きのサーバーが、期待と違う status を返したことを表す。
type StatusError struct {
	Method string
	Path   string
	Code   int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("puller: %s %s が status %d を返した", e.Method, e.Path, e.Code)
}

// OuterClient は、外向きのサーバーの「内側からの口」を呼ぶ道具。
type OuterClient struct {
	URL   string
	Token string
	HTTP  *http.Client
}

func NewOuterClient(url, token string) *OuterClient {
	return &OuterClient{URL: url, Token: token, HTTP: &http.Client{
		Timeout: 10 * time.Second,
		// 別の宛先へ回されても、ついて行かない (合言葉を別の宛先へ送らない)。
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // 守り:取り込みは回送に従わない
	}}
}

// PublishWatchKeys は、署名した公開鍵の一覧を外向きのサーバーへ届ける (見守り)。body は watchlist.PubKeyBundle。
func (c *OuterClient) PublishWatchKeys(ctx context.Context, bundle any) error {
	_, err := c.call(ctx, http.MethodPut, "/inner/watch/pubkeys", bundle, http.StatusNoContent)
	return err
}

// PendingOrder は、外向きのサーバーが預かっている封 1 件。
type PendingOrder struct {
	OrderID  string             `json:"order_id"`
	Envelope *envelope.Envelope `json:"envelope"`
}

func (c *OuterClient) call(ctx context.Context, method, path string, body any, wantStatus int) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("puller: 外向きのサーバーに届かない: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("puller: 返事を読めない: %w", err)
	}
	if len(raw) > maxResponseBytes {
		// 黙って切り捨てると、読めない一覧を何度も取りに行くことになる。はっきり止める。
		return nil, ErrResponseTooLarge
	}
	if resp.StatusCode != wantStatus {
		return nil, &StatusError{Method: method, Path: path, Code: resp.StatusCode}
	}
	return raw, nil
}

// PublishKey は、封をするための公開鍵を外向きのサーバーへ届ける。
func (c *OuterClient) PublishKey(ctx context.Context, keyID string, publicKey []byte) error {
	body := map[string]string{"key_id": keyID, "public_key": base64.StdEncoding.EncodeToString(publicKey)}
	_, err := c.call(ctx, http.MethodPut, "/inner/pubkey", body, http.StatusNoContent)
	return err
}

// Pending は、外向きのサーバーが預かっている封の一覧を取る。
func (c *OuterClient) Pending(ctx context.Context) ([]PendingOrder, error) {
	raw, err := c.call(ctx, http.MethodGet, "/inner/pending", nil, http.StatusOK)
	if err != nil {
		return nil, err
	}
	var pending []PendingOrder
	if err := json.Unmarshal(raw, &pending); err != nil {
		return nil, fmt.Errorf("puller: 一覧を読めない: %w", err)
	}
	if len(pending) > maxPendingPerResponse {
		return nil, ErrResponseTooLarge
	}
	return pending, nil
}

// Ack は、封を取り終えたことを知らせる。外向きのサーバーは、その封を消す。
func (c *OuterClient) Ack(ctx context.Context, orderID string) error {
	_, err := c.call(ctx, http.MethodPost, "/inner/ack", map[string]string{"order_id": orderID}, http.StatusNoContent)
	return err
}

// Unreadable は、外向きのサーバーが読めなかった注文のファイルの数を取る。
// 読めない注文は預かりの一覧に出ないので、一覧が空でも「残りは無い」とは言えない。
func (c *OuterClient) Unreadable(ctx context.Context) (int, error) {
	raw, err := c.call(ctx, http.MethodGet, "/inner/unreadable", nil, http.StatusOK)
	if err != nil {
		return 0, err
	}
	var body struct {
		Unreadable *int `json:"unreadable"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.Unreadable == nil || *body.Unreadable < 0 {
		return 0, errors.New("puller: 読めない注文の数の返事を読めない")
	}
	return *body.Unreadable, nil
}

// SetStatus は、注文の状態だけを外向きのサーバーへ返す。
func (c *OuterClient) SetStatus(ctx context.Context, orderID, status string) error {
	body := map[string]string{"order_id": orderID, "status": status}
	_, err := c.call(ctx, http.MethodPost, "/inner/status", body, http.StatusNoContent)
	return err
}

// Result は、1 回の取り込みの結果。
type Result struct {
	Taken         []string // 内側に保管した注文
	AlreadyStored []string // 前の回に保管済みだった注文 (同じ封。知らせる途中で止まった後のやり直し)
	Duplicates    []string // 同じ番号で別の封が来たので、受けなかった注文
	AfterShip     []string // 発送して封をし直した後に、外向きに封が残っていた注文 (受けずに、外向きの封を消させた)
	Invalid       []string // 形が正しくないので、受けなかった注文
	Failed        []string // 保管できなかった・保管済みの封を読めなかったので、外向きに残した注文
	AckFailed     []string // 保管はしたが、取り終えたことを知らせられなかった注文 (外向きに封が残っている)
}

func (r Result) merge(other Result) Result {
	return Result{
		Taken:         slices.Concat(r.Taken, other.Taken),
		AlreadyStored: slices.Concat(r.AlreadyStored, other.AlreadyStored),
		Duplicates:    slices.Concat(r.Duplicates, other.Duplicates),
		AfterShip:     slices.Concat(r.AfterShip, other.AfterShip),
		Invalid:       slices.Concat(r.Invalid, other.Invalid),
		Failed:        slices.Concat(r.Failed, other.Failed),
		AckFailed:     slices.Concat(r.AckFailed, other.AckFailed),
	}
}

// storeOne は封 1 つを保管場所へ移し、外向きのサーバーに消してよいかを返す。
func storeOne(store *innerstore.Store, order PendingOrder) (Result, bool, error) {
	if order.Envelope == nil || order.Envelope.OrderID != order.OrderID || envelope.Validate(*order.Envelope) != nil { // 守り:外向きを信用しない
		return Result{Invalid: []string{order.OrderID}}, false, nil
	}
	// 端末が封をするのは、注文用の鍵だけである。ほかの名前の鍵の封は受けない。
	if !keyring.IsOrderKey(order.Envelope.KeyID) { // 守り:注文用の鍵の封だけ受ける
		return Result{Invalid: []string{order.OrderID}}, false, nil
	}
	err := store.Put(*order.Envelope)
	if err == nil {
		return Result{Taken: []string{order.OrderID}}, true, nil
	}
	if !errors.Is(err, innerstore.ErrDuplicate) {
		return Result{}, false, err
	}
	// 同じ番号の封がすでにある。保管してある封を読めて、初めて「受け取り済み」と言える。
	// 読めないときは、外向きのサーバーの封を消させない (消すと、届け先を開けなくなる)。
	kept, err := store.Get(order.OrderID)
	if err != nil { // 守り:読めない封があれば消させない
		return Result{}, false, fmt.Errorf("puller: 保管済みの封を読めないので、外向きの封を残す (%s): %w", order.OrderID, err)
	}
	// 前の回に、置いたことを書き切る前に止まったかもしれない。書き切ってから、外向きに消させる。
	if err := store.Sync(); err != nil {
		return Result{}, false, err
	}
	if kept == *order.Envelope {
		return Result{AlreadyStored: []string{order.OrderID}}, true, nil
	}
	// 発送のときに封をし直した後は、保管の封が元の封と違う。取り終えた知らせが届く前に発送した場合に起きる。
	// 差し替えの知らせと分けて数える。
	if keyring.IsShipKey(kept.KeyID) { // 守り:発送済みの注文の封
		return Result{AfterShip: []string{order.OrderID}}, true, nil
	}
	return Result{Duplicates: []string{order.OrderID}}, true, nil
}

// pullRound は、一覧を 1 回取って処理する。外向きのサーバーに消させた件数も返す。
// left は、前の回までに「外向きに残す」と決めた注文。同じ注文を 2 度数えないために持つ。
// 1 つの注文で失敗しても、ほかの注文は続ける。失敗は left と errs に足す。
func pullRound(ctx context.Context, client *OuterClient, store *innerstore.Store, left map[string]bool, errs *[]error) (Result, int, error) {
	pending, err := client.Pending(ctx)
	if err != nil {
		return Result{}, 0, err
	}
	var result Result
	acked := 0
	for _, order := range pending {
		if left[order.OrderID] {
			continue
		}
		one, ack, err := storeOne(store, order)
		if err != nil {
			one = Result{Failed: []string{order.OrderID}}
			*errs = append(*errs, err)
		}
		result = result.merge(one)
		if !ack {
			left[order.OrderID] = true
			continue
		}
		if err := client.Ack(ctx, order.OrderID); err != nil {
			// その注文についてだけ断られたときは、その注文を外向きに残して、ほかを続ける。
			// 届かない・合言葉が通らない、のように全部に効く失敗は、ここで打ち切る。
			var status *StatusError
			if errors.As(err, &status) && status.Code != http.StatusUnauthorized {
				left[order.OrderID] = true
				result.AckFailed = append(result.AckFailed, order.OrderID)
				*errs = append(*errs, fmt.Errorf("puller: 取り終えたことを知らせられない (%s): %w", order.OrderID, err))
				continue
			}
			return result, acked, err
		}
		acked++
	}
	return result, acked, nil
}

// Pull は、預かりの封を内側の保管場所へ移す。封は開かない。
// 外向きのサーバーから来るものは信用しない。形の正しくない封と、同じ番号の別の封は受けない。
// 外向きのサーバーは一覧を何件かずつ返すので、移せるものが無くなるまで繰り返す。
func Pull(ctx context.Context, client *OuterClient, store *innerstore.Store) (Result, error) {
	var total Result
	var errs []error
	left := map[string]bool{}
	for range maxRounds {
		result, acked, err := pullRound(ctx, client, store, left, &errs)
		total = total.merge(result)
		if err != nil {
			return total, errors.Join(append(errs, err)...)
		}
		if acked == 0 {
			return total, errors.Join(errs...)
		}
	}
	return total, errors.Join(append(errs, ErrTooManyRounds)...)
}
