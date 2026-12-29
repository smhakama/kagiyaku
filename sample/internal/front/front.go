// Package front は「手前の入口」。顧客は、ここを通って外向きのサーバーに届く。
// 受付を止める札が立つと、外向きのサーバーへ通さない。止める操作を、外向きのサーバーの中で行わないためにある
// (乗っ取った者が、止めたふりをできるため)。止める合言葉は、外向きのサーバーの合言葉と別にする。
//
// 検討中の見本であり、専門家の点検を受けていない。実際の店では、通信の入口や名前の案内がこの役になる見込みで、
// 見本は、同じ機械の小さいプログラムで代えている。
// spec: docs/spec/design-skeleton.md §10.3
package front

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const haltedPage = `<!doctype html><html lang="ja"><meta charset="utf-8"><title>受付を止めています</title>
<p id="halted">ただいま、注文の受付を止めています。画面の点検をしています。</p></html>
`

// Server は、手前の入口。
type Server struct {
	mu         sync.Mutex
	proxy      *httputil.ReverseProxy
	mark       string
	adminToken string
}

// New は、手前の入口を作る。止める札は置き場に残るので、起こし直しても、止まったままになる。
func New(target *url.URL, dataDir, adminToken string) (*Server, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	// 届いた分を、ためずにそのまま渡す (外向きのサーバーが途中で切った返事を、入口が別の形に変えないため)。
	proxy.FlushInterval = -1
	return &Server{proxy: proxy, mark: filepath.Join(dataDir, "halted"), adminToken: adminToken}, nil
}

// Halted は、止める札が立っているかを返す。札を確かめられないときは、止まっているものとして扱う。
func (s *Server) Halted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := os.Stat(s.mark)
	return !errors.Is(err, os.ErrNotExist)
}

func (s *Server) setHalted(halted bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !halted {
		err := os.Remove(s.mark)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return os.WriteFile(s.mark, []byte("halted\n"), 0o600)
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("Authorization")
		want := "Bearer " + s.adminToken
		if s.adminToken == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 { // 守り:止める合言葉
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *Server) handleSet(halted bool) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if err := s.setHalted(halted); err != nil {
			http.Error(w, "error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"halted": s.Halted()})
}

func (s *Server) handleCustomer(w http.ResponseWriter, r *http.Request) {
	// 内側からの口は、顧客の入口からは通さない。
	if r.URL.Path == "/inner" || strings.HasPrefix(r.URL.Path, "/inner/") { // 守り:内側の口を入口から通さない
		http.NotFound(w, r)
		return
	}
	if s.Halted() { // 守り:札が立っていれば通さない
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(haltedPage))
		return
	}
	s.proxy.ServeHTTP(w, r)
}

// Handler は、入口の口をまとめる。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /front-admin/halt", s.requireAdmin(s.handleSet(true)))
	mux.HandleFunc("POST /front-admin/resume", s.requireAdmin(s.handleSet(false)))
	mux.HandleFunc("GET /front-admin/state", s.requireAdmin(s.handleState))
	mux.HandleFunc("/front-admin/", http.NotFound)
	mux.HandleFunc("/", s.handleCustomer)
	return mux
}
