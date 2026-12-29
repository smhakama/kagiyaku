// inner は、内側の仕事 (鍵を作って届ける・封を取りに行く・1 件開く・発送する・状態を返す・鍵を捨てる) を行う。
//
// 検討中の見本であり、専門家の点検を受けていない。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"kagiyaku.example/sample/internal/clock"
	"kagiyaku.example/sample/internal/innerstore"
	"kagiyaku.example/sample/internal/keydrop"
	"kagiyaku.example/sample/internal/keyring"
	"kagiyaku.example/sample/internal/ledger"
	"kagiyaku.example/sample/internal/opener"
	"kagiyaku.example/sample/internal/puller"
)

const usage = `使い方: inner <命令>
  rotate        今月の注文用の鍵を (無ければ) 作り、公開鍵を外向きのサーバーへ届ける。月の初めに行う
  pull          外向きのサーバーへ封を取りに行く (封は開かない)
  open          1 件の封を開く  -order ID -actor 名前 -role 係 -reason 理由 -ref 突き合わせる値
  ship          発送のために 1 件の封を開き、発送の月の鍵で封をし直す  (引数は open と同じ)
  status        注文の状態を外向きのサーバーへ返す  -order ID -status shipped
  watch-key     見守りの、内側の署名の鍵を作り、公開鍵を表示する (KY_WATCH_SHOP を使う店だけ)
  drop-keys     捨ててよい鍵を調べて表示する。鍵は捨てない  [-days 90]
                -yes -days 日数 を付けると、捨ててよい鍵を捨てる。戻せない (-yes には日数の明示が要る)
                (調べるときに、rotate と pull と同じことも行う)

環境変数: KY_OUTER_URL KY_INNER_TOKEN KY_LEDGER_URL KY_LEDGER_TOKEN KY_INNER_DATA (既定 var/inner)`

// defaultRetentionDays は、発送用の鍵を捨てるまでの日数の既定。
// spec: docs/spec/design-skeleton.md §6
const defaultRetentionDays = 90

func dataDir() string {
	if dir := os.Getenv("KY_INNER_DATA"); dir != "" {
		return dir
	}
	return "var/inner"
}

func openRing() (*keyring.Ring, error) {
	return keyring.New(filepath.Join(dataDir(), "keys"), clock.Now)
}

func requireEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("%s が無い", name)
	}
	return value
}

func outerClient() *puller.OuterClient {
	return puller.NewOuterClient(requireEnv("KY_OUTER_URL"), requireEnv("KY_INNER_TOKEN"))
}

// openStore は、封の保管場所を開く。初めてなら作り、いつから使っているかの目印を置く。
func openStore() (*innerstore.Store, error) {
	store, err := innerstore.New(filepath.Join(dataDir(), "envelopes"))
	if err != nil {
		return nil, err
	}
	// 目印は、鍵を捨てる判断にしか使わない。読めなくても、取り込み・開封・発送は止めない (drop-keys は、注文用の鍵を残す)。
	if _, err := store.Since(clock.Now()); errors.Is(err, innerstore.ErrBadMark) {
		fmt.Fprintf(os.Stderr, "注意: %v。注文用の鍵は捨てられない。目印 (envelopes/.since) を確かめる\n", err)
	} else if err != nil {
		return nil, err
	}
	return store, nil
}

func rotate(ctx context.Context) error {
	// 鍵を作る前に、封の保管場所を用意する。保管場所が鍵より後にできると、その鍵は捨てられなくなる。
	if _, err := openStore(); err != nil { // 守り:鍵を作る前に保管場所を用意する
		return err
	}
	ring, err := openRing()
	if err != nil {
		return err
	}
	client := outerClient()
	// 公開鍵の一覧を、公開鍵より先に届ける (ADR-028 の 6)。署名の鍵や書き付けが無いなど、手元の失敗で一覧を作れないときに、
	// 新しい公開鍵だけが配られることを避ける。片方だけが届いた場合は、どちらの順でも、食い違いとして扱われ、受付が止まる。
	if err := publishWatch(ctx, ring, client); err != nil {
		return err
	}
	name, err := keydrop.Rotate(ctx, ring, client)
	if err != nil {
		return err
	}
	fmt.Printf("公開鍵を届けた: %s\n", name)
	return nil
}

func pull(ctx context.Context) error {
	if err := checkNotHalted(); err != nil {
		return err
	}
	store, err := openStore()
	if err != nil {
		return err
	}
	result, err := puller.Pull(ctx, outerClient(), store)
	printPullResult(result)
	return errors.Join(err, refused(result))
}

// refused は、受けなかった封があるときに、エラーを返す。自動で動かしたときに、成功として見過ごさないため。
func refused(result puller.Result) error {
	n := len(result.Invalid) + len(result.Duplicates)
	if n == 0 { // 守り:受けなかった封があれば失敗で終わる
		return nil
	}
	return fmt.Errorf("受けなかった封がある (%d 件)。上の番号を確かめる", n)
}

// printPullResult は、取り込みの結果を画面に出す。
func printPullResult(result puller.Result) {
	fmt.Printf("保管した: %d 件 / 保管済みだった: %d 件 / 同じ番号の別の封なので受けなかった: %d 件 / 形が正しくないので受けなかった: %d 件 / 外向きに残した: %d 件 / 保管したが知らせられなかった: %d 件 / 発送済みの注文の封が外向きに残っていた (元の封と同じかは確かめていない): %d 件\n",
		len(result.Taken), len(result.AlreadyStored), len(result.Duplicates), len(result.Invalid), len(result.Failed), len(result.AckFailed), len(result.AfterShip))
	// 受けなかった注文と残した注文は、人が確かめられるように番号を出す (番号は秘密ではない)。
	for label, ids := range map[string][]string{"同じ番号の別の封": result.Duplicates, "形が正しくない": result.Invalid, "外向きに残した": result.Failed, "保管したが知らせられなかった": result.AckFailed, "発送済みの注文の封": result.AfterShip} {
		for _, id := range ids {
			fmt.Printf("  %s: %q\n", label, id)
		}
	}
}

// openOne は 1 件の封を開く。ship が真なら、発送の月の鍵で封をし直す。
func openOne(ctx context.Context, name string, args []string, ship bool) error {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	order := fs.String("order", "", "注文の番号")
	actor := fs.String("actor", "", "開く人の名前")
	role := fs.String("role", "", "係")
	reason := fs.String("reason", "", "何のために開くか")
	ref := fs.String("ref", "", "ほかの記録と突き合わせられる値")
	if err := fs.Parse(args); err != nil {
		return err
	}
	// 値に空白があるのに引用符を忘れると、後ろが読まれずに残る。記録に、理由や突き合わせる値の一部だけが残らないようにする。
	if fs.NArg() != 0 { // 守り:開くときの余った引数
		return fmt.Errorf("読めない引数がある: %q (値に空白があるときは、引用符で囲む)", fs.Args())
	}
	ring, err := openRing()
	if err != nil {
		return err
	}
	store, err := openStore()
	if err != nil {
		return err
	}
	permitter := ledger.NewClient(requireEnv("KY_LEDGER_URL"), requireEnv("KY_LEDGER_TOKEN"))
	op := opener.New(ring, store, permitter)
	req := opener.Request{OrderID: *order, Actor: *actor, Role: *role, Reason: *reason, Ref: *ref}
	var addr opener.Address
	if ship {
		var resealed bool
		addr, resealed, err = op.Ship(ctx, req)
		if err == nil && !resealed {
			fmt.Fprintln(os.Stderr, "すでに発送用の鍵で封をしてあるので、開くだけにした。")
		}
	} else {
		addr, err = op.Open(ctx, req)
	}
	if err != nil {
		return err
	}
	// 開いた中身は、頼んだ人の画面にだけ出す。ファイルには書かない。
	return json.NewEncoder(os.Stdout).Encode(addr)
}

// parseDropArgs は drop-keys の引数を読む。
// 捨てるとき (-yes) は、日数を必ず明示させる。既定の日数のまま捨てて、日数の長い店の鍵を早く失うことを避ける。
func parseDropArgs(args []string) (days int, yes bool, err error) {
	fs := flag.NewFlagSet("drop-keys", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	// 日数は 10 進数で読む (flag.Int は、頭に 0 がある数を 8 進数として読む)。
	daysFlag := fs.String("days", strconv.Itoa(defaultRetentionDays), "発送の月の末日から、発送用の鍵を捨てるまでの日数")
	yesFlag := fs.Bool("yes", false, "捨ててよい鍵を捨てる。戻せない")
	if err := fs.Parse(args); err != nil {
		return 0, false, err
	}
	// -yes は値を取らない。「-yes true -days 180」と書くと、後ろが読まれずに残る。
	if fs.NArg() != 0 { // 守り:余った引数
		return 0, false, fmt.Errorf("読めない引数がある: %q (-yes には値を付けない)", fs.Args())
	}
	explicit := false
	fs.Visit(func(f *flag.Flag) { explicit = explicit || f.Name == "days" })
	if *yesFlag && !explicit { // 守り:捨てるときは日数を明示
		return 0, false, errors.New("-yes を付けるときは、-days で日数を明示する (既定の日数のままでは捨てない)")
	}
	days, err = strconv.Atoi(*daysFlag)
	if err != nil {
		return 0, false, fmt.Errorf("日数を読めない: %q", *daysFlag)
	}
	// 外向きのサーバーに触る前に断る。
	if !keyring.ValidDays(days) { // 守り:日数の範囲を先に見る
		return 0, false, fmt.Errorf("%w: %d (1〜%d)", keyring.ErrBadDays, days, keyring.MaxRetentionDays)
	}
	return days, *yesFlag, nil
}

func dropKeys(ctx context.Context, args []string) error {
	days, yes, err := parseDropArgs(args)
	if err != nil {
		return err
	}
	// 鍵を捨てる調べは、封を取りに行く。受付を止めている間は、行わない。
	if err := checkNotHalted(); err != nil {
		return err
	}
	ring, err := openRing()
	if err != nil {
		return err
	}
	// 保管場所は作らない。無いときは、失われたのかもしれないので、断って人に確かめさせる。
	store, err := innerstore.Open(filepath.Join(dataDir(), "envelopes"))
	if errors.Is(err, innerstore.ErrNoStore) {
		return fmt.Errorf("鍵は捨てていない。封の保管場所を確かめる (初めてなら、先に pull を動かす): %w", err)
	}
	if err != nil {
		return err
	}
	// 鍵を捨てる調べは、先に今月の鍵へ切り替える。見守りを使う店では、その前に、今月の公開鍵の一覧を届ける
	// (月が替わって最初の命令がこれだと、新しい公開鍵だけが配られ、誤って受付が止まる。2026-12-29 の点検)。
	// 保管場所の目印は、今月の鍵を作る (publishWatch の中) より前に置く (keydrop.Check と同じ決まり)。誤りは、Check が知らせる。
	_, _ = store.Since(ring.Now())
	// 一覧を届けられなくても、鍵を捨てる調べは止めない (発送用の鍵を、期限で捨てることを、一覧の失敗で止めさせないため)。
	// 失敗は、最後に知らせる。そのときは、新しい公開鍵だけが配られて、受付が止まることがある。
	watchErr := publishWatch(ctx, ring, outerClient()) // 守り:鍵を捨てる調べでも一覧を先に届ける
	if watchErr != nil {
		watchErr = fmt.Errorf("公開鍵の一覧を届けられなかった: %w", watchErr)
	}
	report, err := keydrop.Check(ctx, ring, outerClient(), store, days)
	// 調べるときにも封を取り込む。差し替えの兆しなどを、pull と同じ形で出す。
	printPullResult(report.Pulled)
	if err != nil {
		// 途中で止まっても、確かめられなかったことと、受けなかった封は、知らせる。
		return errors.Join(err, report.Unsure, refused(report.Pulled), watchErr)
	}
	for _, d := range report.Decisions {
		label := "残す"
		if d.Drop {
			label = "捨ててよい"
		}
		fmt.Printf("%s: %s (%s)\n", label, d.Name, d.Why)
		for _, id := range d.Orders {
			fmt.Printf("  未発送: %q\n", id)
		}
	}
	err = finishDrop(os.Stdout, yes, report.Unsure, func() ([]string, error) { return keydrop.Apply(ring, report.Decisions) })
	// 調べるときの取り込みで受けなかった封も、pull と同じに、失敗として知らせる。
	return errors.Join(err, refused(report.Pulled), watchErr) // 守り:一覧を届けられなかったことを失敗として知らせる
}

// finishDrop は、-yes のときだけ鍵を捨て、結果を出す。
// 捨てる処理の失敗と、確かめられなかったことは、どちらも失敗として返す (片方だけにしない)。
func finishDrop(out io.Writer, yes bool, unsure error, apply func() ([]string, error)) error {
	var applyErr error
	if yes { // 守り:-yes が無ければ捨てない
		var dropped []string
		dropped, applyErr = apply()
		fmt.Fprintf(out, "捨てた鍵: %d 個 %v\n", len(dropped), dropped)
	} else {
		fmt.Fprintln(out, "鍵は捨てていない。捨てるときは -yes と -days を付ける (戻せない)。")
	}
	// 切り替えか取り込みが途中で失敗していたら、成功として終わらない。
	if unsure != nil {
		unsure = fmt.Errorf("鍵の切り替えか封の取り込みを、確かめられなかった。過去の月の注文用の鍵は、新しく捨てると決めていない: %w", unsure)
	}
	return errors.Join(applyErr, unsure)
}

func setStatus(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	order := fs.String("order", "", "注文の番号")
	status := fs.String("status", "", "shipped")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 { // 守り:状態の余った引数
		return fmt.Errorf("読めない引数がある: %q", fs.Args())
	}
	return outerClient().SetStatus(ctx, *order, *status)
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	switch args[0] {
	case "rotate":
		return rotate(ctx)
	case "pull":
		return pull(ctx)
	case "open":
		return openOne(ctx, "open", args[1:], false)
	case "ship":
		return openOne(ctx, "ship", args[1:], true)
	case "status":
		return setStatus(ctx, args[1:])
	case "watch-key":
		return watchKey()
	case "drop-keys":
		return dropKeys(ctx, args[1:])
	default:
		return errors.New(usage)
	}
}

func main() {
	log.SetFlags(0)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
