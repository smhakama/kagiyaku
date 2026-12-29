// Package outer は「外向きのサーバー」。画面を出し、封と D のデータ (商品・都道府県・金額・状態) を預かる。
// 封を開く鍵は持たない。内側からつないでくる口だけを持ち、内側へつなぐ道は持たない。
//
// 検討中の見本であり、専門家の点検を受けていない。
// spec: docs/spec/design-skeleton.md §2・§5.1
package outer

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"kagiyaku.example/sample/internal/envelope"
	"kagiyaku.example/sample/internal/inputcheck"
	"kagiyaku.example/sample/internal/watchlist"
)

const (
	maxBodyBytes = 32 * 1024
	maxItems     = 20
	maxQty       = 99
	maxAmount    = 10_000_000
	// maxPending は、内側へ 1 回に返す預かりの件数。内側は、無くなるまで繰り返し取りに来る。
	maxPending = 100

	StatusReceived = "received" // 外向きが預かった
	StatusTaken    = "taken"    // 内側が封を取っていった
	StatusShipped  = "shipped"
)

var (
	skuPattern       = regexp.MustCompile(`^[A-Za-z0-9-]{1,32}$`)
	orderIDPattern   = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)
	importMapPattern = regexp.MustCompile(`(?s)<script type="importmap">(.*?)</script>`)

	errNotFound = errors.New("outer: 見つからない")
	errConflict = errors.New("outer: すでにある")
	errInvalid  = errors.New("outer: 形が正しくない")

	// 届け先は、都道府県までを外向きのサーバーに渡す。
	prefectures = strings.Fields(`北海道 青森県 岩手県 宮城県 秋田県 山形県 福島県 茨城県 栃木県 群馬県 埼玉県 千葉県
		東京都 神奈川県 新潟県 富山県 石川県 福井県 山梨県 長野県 岐阜県 静岡県 愛知県 三重県 滋賀県 京都府 大阪府
		兵庫県 奈良県 和歌山県 鳥取県 島根県 岡山県 広島県 山口県 徳島県 香川県 愛媛県 高知県 福岡県 佐賀県 長崎県
		熊本県 大分県 宮崎県 鹿児島県 沖縄県`)
)

// Item は注文の品目。
type Item struct {
	SKU string `json:"sku"`
	Qty int    `json:"qty"`
}

// Order は外向きのサーバーが持つ注文。届け先は封の中にある。
// 外向きのサーバーは封を開く鍵を持たないので、保管したデータからは読めない見込みである。
type Order struct {
	OrderID    string             `json:"order_id"`
	Items      []Item             `json:"items"`
	Prefecture string             `json:"prefecture"`
	Amount     int                `json:"amount"`
	Status     string             `json:"status"`
	CreatedAt  string             `json:"created_at"`
	Envelope   *envelope.Envelope `json:"envelope,omitempty"`
}

// PublicKey は、端末が封をするための公開鍵。内側が届ける。
type PublicKey struct {
	KeyID     string `json:"key_id"`
	PublicKey string `json:"public_key"`
}

// Server は外向きのサーバー。
type Server struct {
	mu         sync.Mutex
	dataDir    string
	webDir     string
	innerToken string
	now        func() time.Time
}

func New(dataDir, webDir, innerToken string, now func() time.Time) (*Server, error) {
	for _, sub := range []string{"orders", "issued"} {
		if err := os.MkdirAll(filepath.Join(dataDir, sub), 0o700); err != nil {
			return nil, fmt.Errorf("outer: 置き場を作れない: %w", err)
		}
	}
	// 前に途中で止まったときの書きかけ (封を含むことがある) を消す。
	// 置き場の名前に記号 ("[" など) があっても動くように、名前の後半を自分で比べる。
	ordersDir := filepath.Join(dataDir, "orders")
	entries, err := os.ReadDir(ordersDir)
	if err != nil {
		return nil, fmt.Errorf("outer: 置き場を調べられない: %w", err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".tmp") { // 守り:置き場の書きかけだけを消す
			continue
		}
		if err := os.Remove(filepath.Join(ordersDir, entry.Name())); err != nil {
			return nil, fmt.Errorf("outer: 書きかけを消せない: %w", err)
		}
	}
	return &Server{dataDir: dataDir, webDir: webDir, innerToken: innerToken, now: now}, nil
}

func (s *Server) orderPath(id string) string  { return filepath.Join(s.dataDir, "orders", id+".json") }
func (s *Server) issuedPath(id string) string { return filepath.Join(s.dataDir, "issued", id) }
func (s *Server) pubKeyPath() string          { return filepath.Join(s.dataDir, "pubkey.json") }

// 見守りの一覧の置き場。プログラムの一覧は、人が署名したものを、画面を更新するときにここへ置く。
// 公開鍵の一覧は、内側が署名して届ける。外向きのサーバーは、どちらの署名の鍵も持たず、中身も確かめない (配るだけ)。
func (s *Server) watchPath(name string) string { return filepath.Join(s.dataDir, "watch", name) }

// writeFileAtomic は、別の名前で書き終えてから名前を付け替える。
// 記憶装置に書き切ってから戻るので、成功を返した後に電源が落ちても、空のファイルは残らない見込みである。
func writeFileAtomic(path string, raw []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (s *Server) loadOrder(id string) (Order, error) {
	// 注文の番号の形を確かめてから、ファイルの場所を作る。置き場の外を指す名前は受け付けない。
	if !orderIDPattern.MatchString(id) { // 守り:注文の番号の形
		return Order{}, errNotFound
	}
	raw, err := os.ReadFile(s.orderPath(id))
	if errors.Is(err, os.ErrNotExist) {
		return Order{}, errNotFound
	}
	if err != nil {
		return Order{}, err
	}
	var order Order
	if err := json.Unmarshal(raw, &order); err != nil {
		return Order{}, err
	}
	// 中身が壊れて別の番号や空になったファイルを、正しい注文として扱わない。
	if order.OrderID != id { // 守り:ファイルの中の注文の番号
		return Order{}, fmt.Errorf("注文のファイルの中の番号が、ファイルの名前と違う: %q", id)
	}
	return order, nil
}

func (s *Server) saveOrder(order Order) error {
	raw, err := json.Marshal(order)
	if err != nil {
		return err
	}
	return writeFileAtomic(s.orderPath(order.OrderID), raw)
}

func (s *Server) loadPublicKey() (PublicKey, error) {
	raw, err := os.ReadFile(s.pubKeyPath())
	if errors.Is(err, os.ErrNotExist) {
		return PublicKey{}, errNotFound
	}
	if err != nil {
		return PublicKey{}, err
	}
	var key PublicKey
	if err := json.Unmarshal(raw, &key); err != nil {
		return PublicKey{}, err
	}
	return key, nil
}

func validateOrder(order Order, current PublicKey) error {
	if order.Envelope == nil || !orderIDPattern.MatchString(order.OrderID) {
		return errInvalid
	}
	if err := envelope.Validate(*order.Envelope); err != nil {
		return errInvalid
	}
	if order.Envelope.OrderID != order.OrderID { // 守り:封と注文の番号
		return errInvalid
	}
	if order.Envelope.KeyID != current.KeyID { // 守り:今の鍵の封だけ受ける
		return errInvalid
	}
	if !slices.Contains(prefectures, order.Prefecture) {
		return errInvalid
	}
	if order.Amount <= 0 || order.Amount > maxAmount || len(order.Items) == 0 || len(order.Items) > maxItems {
		return errInvalid
	}
	for _, item := range order.Items {
		if !skuPattern.MatchString(item.SKU) || item.Qty <= 0 || item.Qty > maxQty {
			return errInvalid
		}
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNotFound):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, errConflict):
		http.Error(w, "conflict", http.StatusConflict)
	case errors.Is(err, errInvalid):
		http.Error(w, "bad request", http.StatusBadRequest)
	default:
		// 理由は手元のログにだけ出す。送られてきた中身は出さない。
		log.Printf("outer: 処理できない: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) error {
	if err := inputcheck.DecodeStrict(http.MaxBytesReader(w, r.Body, maxBodyBytes), v); err != nil {
		return errInvalid
	}
	return nil
}

// ---- 端末 (本人) からの口 ----

func (s *Server) handleGetPublicKey(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	key, err := s.loadPublicKey()
	s.mu.Unlock()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, key)
}

// 注文の番号は外向きのサーバーが出す。端末は、この番号を封の中と info に入れる。
func (s *Server) handleIssueOrderID(w http.ResponseWriter, _ *http.Request) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		writeError(w, err)
		return
	}
	id := "o-" + hex.EncodeToString(raw)
	s.mu.Lock()
	err := os.WriteFile(s.issuedPath(id), nil, 0o600)
	s.mu.Unlock()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"order_id": id})
}

func (s *Server) createOrder(order Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.loadPublicKey()
	if err != nil {
		return err
	}
	if err := validateOrder(order, current); err != nil {
		return err
	}
	if _, err := os.Stat(s.issuedPath(order.OrderID)); err != nil { // 守り:番号の発行
		return errInvalid
	}
	if _, err := os.Stat(s.orderPath(order.OrderID)); err == nil {
		return errConflict
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	order.Status = StatusReceived
	order.CreatedAt = s.now().Format(time.RFC3339)
	return s.saveOrder(order)
}

func (s *Server) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	var order Order
	if err := decodeBody(w, r, &order); err != nil {
		writeError(w, err)
		return
	}
	if order.Status != "" || order.CreatedAt != "" {
		writeError(w, errInvalid)
		return
	}
	if err := s.createOrder(order); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"order_id": order.OrderID, "status": StatusReceived})
}

// OrderView は、注文の番号を知る人に見せる中身。状態と金額だけにする。
// ログインを入れていないので、注文の番号を知る人は誰でもこれを読める。
type OrderView struct {
	OrderID string `json:"order_id"`
	Status  string `json:"status"`
	Amount  int    `json:"amount"`
}

// 見せるのは状態と金額だけ。封・品目・都道府県は返さない。
func (s *Server) handleGetOrder(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	order, err := s.loadOrder(r.PathValue("id"))
	s.mu.Unlock()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, OrderView{OrderID: order.OrderID, Status: order.Status, Amount: order.Amount})
}

// ---- 内側からの口 (内側がつないでくる。外向きから内側へはつながない) ----

func (s *Server) requireInner(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("Authorization")
		want := "Bearer " + s.innerToken
		if s.innerToken == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 { // 守り:内側の合言葉
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *Server) handlePutPublicKey(w http.ResponseWriter, r *http.Request) {
	var key PublicKey
	if err := decodeBody(w, r, &key); err != nil {
		writeError(w, err)
		return
	}
	rawKey, err := base64.StdEncoding.DecodeString(key.PublicKey)
	if err != nil || len(rawKey) != 32 {
		writeError(w, errInvalid)
		return
	}
	if _, err := envelope.Info(envelope.PurposeShipping, key.KeyID, "order-0000-0000"); err != nil {
		writeError(w, errInvalid)
		return
	}
	raw, _ := json.Marshal(key)
	s.mu.Lock()
	err = writeFileAtomic(s.pubKeyPath(), raw)
	s.mu.Unlock()
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) pendingOrders() ([]Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(filepath.Join(s.dataDir, "orders"))
	if err != nil {
		return nil, err
	}
	pending := []Order{}
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		order, err := s.loadOrder(id)
		if err != nil {
			// 読めないファイルが 1 つあっても、ほかの注文の受け渡しは止めない。
			log.Printf("outer: 注文のファイルを読めないので飛ばす (%s): %v", id, err)
			continue
		}
		if order.Envelope != nil {
			pending = append(pending, order)
		}
		if len(pending) >= maxPending {
			break
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].OrderID < pending[j].OrderID })
	return pending, nil
}

// unreadableOrders は、読めない注文のファイルの数を返す。
// 読めない注文は預かりの一覧に出ない。内側が「残りは無い」と見誤らないように、数を知らせる。
func (s *Server) unreadableOrders() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(filepath.Join(s.dataDir, "orders"))
	if err != nil {
		return 0, err
	}
	count := 0
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		if _, err := s.loadOrder(id); err != nil {
			count++
		}
	}
	return count, nil
}

func (s *Server) handleUnreadable(w http.ResponseWriter, _ *http.Request) {
	count, err := s.unreadableOrders()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"unreadable": count})
}

func (s *Server) handlePending(w http.ResponseWriter, _ *http.Request) {
	pending, err := s.pendingOrders()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pending)
}

// 内側が封を取り終えたら、外向きのサーバーは封を消す。封を長く残さない。
func (s *Server) handleAck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OrderID string `json:"order_id"`
	}
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	order, err := s.loadOrder(body.OrderID)
	if err != nil {
		writeError(w, err)
		return
	}
	order.Envelope = nil // 守り:取り終えた封を消す
	if order.Status == StatusReceived {
		order.Status = StatusTaken
	}
	if err := s.saveOrder(order); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// 内側が返すのは注文の状態だけ。
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OrderID string `json:"order_id"`
		Status  string `json:"status"`
	}
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, err)
		return
	}
	if body.Status != StatusShipped {
		writeError(w, errInvalid)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	order, err := s.loadOrder(body.OrderID)
	if err != nil {
		writeError(w, err)
		return
	}
	order.Status = body.Status
	if err := s.saveOrder(order); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- 画面 ----

// contentSecurityPolicy は、画面が読み込めるものを自分のサーバーのものだけに絞る。
// index.html の中の import map だけは、中身のハッシュで許す。
// receivers は、画面に入れる検査の知らせの宛先。設定のある置き場 (見守りを入れた見本) でだけ、送り先として足す。
func contentSecurityPolicy(indexHTML []byte, receivers []string) string {
	scriptSrc := "'self'"
	if m := importMapPattern.FindSubmatch(indexHTML); m != nil {
		sum := sha256.Sum256(m[1])
		scriptSrc += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	connectExtra := ""
	for _, receiver := range receivers {
		connectExtra += " " + receiver
	}
	return "default-src 'none'; script-src " + scriptSrc +
		"; connect-src 'self'" + connectExtra + "; style-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}

func (s *Server) serveFile(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := os.ReadFile(filepath.Join(s.webDir, name))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		// 読み込みの制限を付けられないときは、画面を配らない。
		index, err := os.ReadFile(filepath.Join(s.webDir, "index.html"))
		if err != nil {
			writeError(w, err)
			return
		}
		config, err := s.pageConfig()
		if err != nil {
			writeError(w, err)
			return
		}
		var receivers []string
		if config != nil {
			receivers = config.Receivers
		}
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy(index, receivers))
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(raw)
	}
}

// handlePutWatchPubKeys は、内側が署名した公開鍵の一覧を預かる。
func (s *Server) handlePutWatchPubKeys(w http.ResponseWriter, r *http.Request) {
	var bundle watchlist.PubKeyBundle
	if err := decodeBody(w, r, &bundle); err != nil {
		writeError(w, err)
		return
	}
	raw, _ := json.Marshal(bundle)
	s.mu.Lock()
	err := os.MkdirAll(s.watchPath(""), 0o700)
	if err == nil {
		err = writeFileAtomic(s.watchPath("pubkeys.json"), raw)
	}
	s.mu.Unlock()
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// serveWatchList は、見守りの一覧を配る。無ければ 404 を返す (見守る側は、一覧が無いことを食い違いとして扱う)。
func (s *Server) serveWatchList(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		raw, err := os.ReadFile(s.watchPath(name))
		s.mu.Unlock()
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, errNotFound)
			return
		}
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(raw)
	}
}

// pageConfig は、画面に入れる検査の設定を読む。置いていなければ nil を返す (見守りを入れていない置き場)。
// 形の違う設定は、使わない (受け口の宛先は、読み込みの制限の頭に入るため)。
func (s *Server) pageConfig() (*watchlist.PageConfig, error) {
	s.mu.Lock()
	raw, err := os.ReadFile(s.watchPath("page-config.json"))
	s.mu.Unlock()
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var config watchlist.PageConfig
	if err := json.Unmarshal(raw, &config); err != nil || config.Validate() != nil { // 守り:形の違う設定を配らない
		return nil, errors.New("outer: 画面の検査の設定の形が正しくない")
	}
	return &config, nil
}

// handleWatchConfig は、画面に入れる検査の設定を、プログラムの形で配る。
// 置いていなければ、「設定なし」のプログラムを配る (画面は、検査なしで動く)。404 にはしない。
// 画面は、この道を読み込めなければ動かない (読み込めないことを「設定なし」と同じに扱うと、検査を黙って外せるため)。
func (s *Server) handleWatchConfig(w http.ResponseWriter, _ *http.Request) {
	config, err := s.pageConfig()
	if err != nil {
		writeError(w, err)
		return
	}
	module := []byte(watchlist.NoPageConfigModule)
	if config != nil {
		if module, err = watchlist.PageConfigModule(*config); err != nil {
			writeError(w, err)
			return
		}
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(module)
}

// vendorHandler は、HPKE の部品のファイルだけを出す。フォルダの一覧は出さない。
func (s *Server) vendorHandler() http.Handler {
	root := filepath.Join(s.webDir, "node_modules", "@hpke")
	files := http.StripPrefix("/vendor/@hpke/", http.FileServer(http.Dir(root)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, ".js") || strings.Contains(r.URL.Path, "..") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// 画面のファイルと同じく、手元に残させない (見守りの拡張は、手元に残った CSS が使われるのを見られない)。
		w.Header().Set("Cache-Control", "no-store")
		files.ServeHTTP(w, r)
	})
}

// Handler は外向きのサーバーの口をまとめる。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/pubkey", s.handleGetPublicKey)
	mux.HandleFunc("POST /api/order-id", s.handleIssueOrderID)
	mux.HandleFunc("POST /api/orders", s.handleCreateOrder)
	mux.HandleFunc("GET /api/orders/{id}", s.handleGetOrder)

	mux.HandleFunc("PUT /inner/pubkey", s.requireInner(s.handlePutPublicKey))
	mux.HandleFunc("GET /inner/pending", s.requireInner(s.handlePending))
	mux.HandleFunc("GET /inner/unreadable", s.requireInner(s.handleUnreadable))
	mux.HandleFunc("POST /inner/ack", s.requireInner(s.handleAck))
	mux.HandleFunc("POST /inner/status", s.requireInner(s.handleStatus))
	mux.HandleFunc("PUT /inner/watch/pubkeys", s.requireInner(s.handlePutWatchPubKeys))

	mux.HandleFunc("GET /watch/programs.json", s.serveWatchList("programs.json"))
	mux.HandleFunc("GET /watch/pubkeys.json", s.serveWatchList("pubkeys.json"))

	mux.HandleFunc("GET /{$}", s.serveFile("index.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /app.js", s.serveFile("app.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /seal.mjs", s.serveFile("seal.mjs", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /style.css", s.serveFile("style.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /watch.mjs", s.serveFile("watch.mjs", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /watch-verify.mjs", s.serveFile("watch-verify.mjs", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET "+watchlist.PageConfigPath, s.handleWatchConfig)
	mux.Handle("GET /vendor/@hpke/", s.vendorHandler())
	return mux
}
