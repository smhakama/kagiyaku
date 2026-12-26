package ledger

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"sealedcheckout.example/sample/internal/inputcheck"
)

const (
	maxRequestBytes = 4 * 1024
	// 返事は求めより大きい (記録の番号やハッシュが付く) ので、上限を別に置く。
	maxResponseBytes = 64 * 1024
)

var ErrUnavailable = errors.New("ledger: 数える所に届かない")

func tokenMatches(r *http.Request, token string) bool {
	got := r.Header.Get("Authorization")
	want := "Bearer " + token
	return token != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// Handler は、開封係からの求めを受ける口。合言葉 (token) を知る相手だけが使える。
func Handler(l *Ledger, token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /permit", func(w http.ResponseWriter, r *http.Request) {
		if !tokenMatches(r, token) { // 守り:数える所の合言葉
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req Request
		if err := inputcheck.DecodeStrict(http.MaxBytesReader(w, r.Body, maxRequestBytes), &req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		rec, err := l.Permit(req)
		switch {
		case errors.Is(err, ErrOverLimit):
			http.Error(w, "over limit", http.StatusTooManyRequests)
		case errors.Is(err, ErrInvalidRequest):
			http.Error(w, "bad request", http.StatusBadRequest)
		case err != nil:
			// 理由は手元のログにだけ出す。求めの中身は出さない。
			log.Printf("ledger: 許可を出せない: %v", err)
			http.Error(w, "cannot record", http.StatusInternalServerError)
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(rec)
		}
	})
	return mux
}

// Client は、開封係が数える所へ求めを送るための道具。
type Client struct {
	URL   string
	Token string
	HTTP  *http.Client
}

func NewClient(url, token string) *Client {
	return &Client{URL: url, Token: token, HTTP: &http.Client{
		Timeout: 5 * time.Second,
		// 別の宛先へ回されても、ついて行かない (合言葉を別の宛先へ送らない)。
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // 守り:許可の求めは回送に従わない
	}}
}

// Permit は許可を求める。許可が返らなければ、必ずエラーを返す。
func (c *Client) Permit(ctx context.Context, req Request) (Record, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return Record{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/permit", bytes.NewReader(body))
	if err != nil {
		return Record{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.Token)
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return Record{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		var rec Record
		if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&rec); err != nil {
			return Record{}, fmt.Errorf("%w: 返事を読めない", ErrUnavailable)
		}
		if rec.Outcome != OutcomePermitted || rec.Request.OrderID != req.OrderID { // 守り:返事の照合
			return Record{}, fmt.Errorf("%w: 返事が求めと合わない", ErrUnavailable)
		}
		return rec, nil
	case http.StatusTooManyRequests:
		return Record{}, ErrOverLimit
	case http.StatusBadRequest:
		return Record{}, ErrInvalidRequest
	default:
		return Record{}, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
}
