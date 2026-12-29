// Package receiver は「知らせの受け口」。食い違いの知らせを預かり、内側が取りに来たら渡す。
// 中身は判断しない。形を確かめて、預かるだけである。外向きのサーバーとは、置き場と合言葉を分ける。
//
// 検討中の見本であり、専門家の点検を受けていない。数を絞る仕組みは入れていない (預かる件数の上限だけがある)。
// spec: docs/spec/design-skeleton.md §10.2・§10.3
package receiver

import (
	"bufio"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"

	"kagiyaku.example/sample/internal/inputcheck"
)

const (
	maxBodyBytes = 2 * 1024
	// pageSize は、内側へ 1 回に返す知らせの件数。内側は、無くなるまで繰り返し取りに来る。
	pageSize = 500
	// MaxReports は、預かる知らせの件数の上限。超えたら断る。
	MaxReports = 10_000

	KindMismatch    = "mismatch"     // 一覧のハッシュと違う
	KindNotListed   = "not_listed"   // 一覧に無いものが届いた
	KindListInvalid = "list_invalid" // 一覧が無い・署名が合わない・期限が切れている
	KindPubKey      = "pubkey"       // 封をするための公開鍵が、一覧と違う
)

var (
	idPattern   = regexp.MustCompile(`^[0-9a-f]{32}$`)
	hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	shopPattern = regexp.MustCompile(`^https?://[A-Za-z0-9.:\-\[\]]{1,200}$`)
	pathPattern = regexp.MustCompile(`^/[\x21-\x7e]{0,300}$`)
	kinds       = map[string]bool{KindMismatch: true, KindNotListed: true, KindListInvalid: true, KindPubKey: true}

	ErrInvalid = errors.New("receiver: 形が正しくない")
)

// Report は、知らせ 1 件。載せるのは、食い違ったファイルの名前・ハッシュ・一覧の版・時刻と、重なりを除くための番号だけである。
// 注文の中身と、見た画面の履歴は載せない。
type Report struct {
	ID          string    `json:"id"`
	Shop        string    `json:"shop"`
	Kind        string    `json:"kind"`
	Path        string    `json:"path"`
	SHA256      string    `json:"sha256"`
	ListVersion int       `json:"list_version"`
	At          time.Time `json:"at"`
}

// Validate は、知らせの形を確かめる。
func (r Report) Validate() error {
	switch {
	case !idPattern.MatchString(r.ID), !shopPattern.MatchString(r.Shop), !kinds[r.Kind]:
		return ErrInvalid
	case r.Path != "" && !pathPattern.MatchString(r.Path):
		return ErrInvalid
	case r.SHA256 != "" && !hashPattern.MatchString(r.SHA256):
		return ErrInvalid
	case r.ListVersion < 0, r.At.IsZero():
		return ErrInvalid
	}
	return nil
}

// Server は、受け口 1 つ。
type Server struct {
	mu         sync.Mutex
	file       string
	innerToken string
	reports    []Report
	seen       map[string]bool
}

// New は、置き場にある知らせを読んで、受け口を作る。
func New(dataDir, innerToken string) (*Server, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	s := &Server{file: filepath.Join(dataDir, "reports.jsonl"), innerToken: innerToken, seen: map[string]bool{}}
	f, err := os.Open(s.file)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var report Report
		if err := json.Unmarshal(scanner.Bytes(), &report); err != nil || report.Validate() != nil {
			return nil, errors.New("receiver: 置き場の知らせを読めない")
		}
		s.reports = append(s.reports, report)
		s.seen[report.ID] = true
	}
	return s, scanner.Err()
}

func (s *Server) add(report Report) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen[report.ID] {
		return http.StatusNoContent, nil // 送り直しは、受けたことにして、二重には預からない。
	}
	if len(s.reports) >= MaxReports { // 守り:預かる件数の上限
		return http.StatusTooManyRequests, nil
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return 0, err
	}
	f, err := os.OpenFile(s.file, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	if _, err := f.Write(append(raw, '\n')); err != nil {
		f.Close()
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	s.reports = append(s.reports, report)
	s.seen[report.ID] = true
	return http.StatusNoContent, nil
}

func (s *Server) handlePost(w http.ResponseWriter, r *http.Request) {
	var report Report
	if err := inputcheck.DecodeStrict(http.MaxBytesReader(w, r.Body, maxBodyBytes), &report); err != nil || report.Validate() != nil { // 守り:知らせの形
		http.Error(w, "invalid", http.StatusBadRequest)
		return
	}
	status, err := s.add(report)
	if err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(status)
}

// Page は、内側へ返す知らせのまとまり。Next は、次に取りに来るときの after の値。
type Page struct {
	Reports []Report `json:"reports"`
	Next    int      `json:"next"`
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	got := r.Header.Get("Authorization")
	want := "Bearer " + s.innerToken
	if s.innerToken == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 { // 守り:受け口の合言葉
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	after, err := strconv.Atoi(r.URL.Query().Get("after"))
	if err != nil || after < 0 {
		http.Error(w, "invalid", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	// 溜まった知らせを 1 回で返すと、返事が大きくなりすぎて、内側が読めなくなる。決めた件数ずつ返す。
	end := min(len(s.reports), max(after, 0)+pageSize)
	page := Page{Reports: []Report{}, Next: max(end, min(after, len(s.reports)))}
	if after < end {
		page.Reports = append(page.Reports, s.reports[after:end]...)
	}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(page)
}

// Handler は、受け口の口をまとめる。知らせを送る口は、誰でも使える。取りに来る口は、内側だけが使える。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /reports", s.handlePost)
	mux.HandleFunc("GET /inner/reports", s.handleList)
	return mux
}
