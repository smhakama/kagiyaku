package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kagiyaku.example/sample/internal/outer"
	"kagiyaku.example/sample/internal/puller"
)

func TestParseDropArgs(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantDays int
		wantYes  bool
		wantErr  string
	}{
		{"調べるだけなら、日数は既定でよい", nil, defaultRetentionDays, false, ""},
		{"調べるだけで、日数を指定する", []string{"-days", "180"}, 180, false, ""},
		{"捨てるときに、日数を明示する", []string{"-yes", "-days", "180"}, 180, true, ""},
		{"捨てるときに、日数が無い", []string{"-yes"}, 0, false, "日数を明示"},
		{"-yes に値を付けて、日数が読まれない", []string{"-yes", "true", "-days", "180"}, 0, false, "読めない引数"},
		{"調べるだけでも、余った引数は断る", []string{"180"}, 0, false, "読めない引数"},
		{"頭に 0 のある日数は、10 進数で読む", []string{"-yes", "-days", "0180"}, 180, true, ""},
		{"数でない日数", []string{"-days", "abc"}, 0, false, "日数を読めない"},
		{"0 日は、外向きに触る前に断る", []string{"-days", "0"}, 0, false, "日数が正しくない"},
		{"長すぎる日数", []string{"-yes", "-days", "3651"}, 0, false, "日数が正しくない"},
		{"知らない引数", []string{"-force"}, 0, false, "force"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			days, yes, err := parseDropArgs(c.args)

			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) || yes {
					t.Fatalf("断るはず: days=%d yes=%v err=%v", days, yes, err)
				}
				return
			}
			if err != nil || days != c.wantDays || yes != c.wantYes {
				t.Fatalf("days=%d yes=%v err=%v", days, yes, err)
			}
		})
	}
}

func TestFinishDrop(t *testing.T) {
	errApply, errUnsure := errors.New("消せない"), errors.New("外向きに届かない")
	cases := []struct {
		name       string
		yes        bool
		applyErr   error
		unsure     error
		wantCalls  int
		wantErrs   []error
		wantOutput string
	}{
		{"-yes が無ければ捨てない", false, nil, nil, 0, nil, "鍵は捨てていない"},
		{"-yes で捨てる", true, nil, nil, 1, nil, "捨てた鍵: 1 個"},
		{"確かめられなかったら、捨てなくても失敗で終わる", false, nil, errUnsure, 0, []error{errUnsure}, "鍵は捨てていない"},
		{"捨てる処理の失敗と、確かめられなかったことの、両方を返す", true, errApply, errUnsure, 1, []error{errApply, errUnsure}, "捨てた鍵"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer
			calls := 0

			err := finishDrop(&out, c.yes, c.unsure, func() ([]string, error) {
				calls++
				return []string{"ship-202609"}, c.applyErr
			})

			if calls != c.wantCalls || !strings.Contains(out.String(), c.wantOutput) {
				t.Fatalf("calls=%d out=%q", calls, out.String())
			}
			if (err == nil) != (len(c.wantErrs) == 0) {
				t.Fatalf("err=%v", err)
			}
			for _, want := range c.wantErrs {
				if !errors.Is(err, want) {
					t.Fatalf("%v が入っていない: %v", want, err)
				}
			}
		})
	}
}

func TestRefusedEnvelopesMakePullFail(t *testing.T) {
	if err := refused(puller.Result{Taken: []string{"a"}, AlreadyStored: []string{"b"}}); err != nil {
		t.Fatalf("受けなかった封が無いのに失敗にした: %v", err)
	}
	if refused(puller.Result{Invalid: []string{"a"}}) == nil || refused(puller.Result{Duplicates: []string{"a"}}) == nil {
		t.Fatal("受けなかった封があるのに、成功として終わる")
	}
}

// useOuter は、試験用の外向きのサーバーを起こし、命令がそこと、空の置き場を使うようにする。置き場を返す。
func useOuter(t *testing.T) string {
	t.Helper()
	const token = "inner-token"
	server, err := outer.New(t.TempDir(), t.TempDir(), token, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	dir := t.TempDir()
	t.Setenv("KY_INNER_DATA", dir)
	t.Setenv("KY_OUTER_URL", ts.URL)
	t.Setenv("KY_INNER_TOKEN", token)
	return dir
}

func sinceMark(t *testing.T, dir string) time.Time {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "envelopes", ".since"))
	if err != nil {
		t.Fatalf("保管場所の目印が無い: %v", err)
	}
	since, err := time.Parse(time.RFC3339, strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	return since
}

// 目印が鍵より後に置かれると、その鍵は捨てられなくなる。
// 時刻は秒までしか残らないので、同じ秒のうちなら、順序が逆でもこの試験は通る。
// 順序そのものは、TestRotateMakesNoKeyWhenStoreCannotBePrepared で見る。
func TestRotatePutsSinceMarkBeforeMakingKey(t *testing.T) {
	dir := useOuter(t)

	if err := rotate(context.Background()); err != nil {
		t.Fatal(err)
	}

	since := sinceMark(t, dir)
	keys, _ := filepath.Glob(filepath.Join(dir, "keys", "order-*.json"))
	if len(keys) != 1 {
		t.Fatalf("前提: 注文用の鍵が 1 つできている: %v", keys)
	}
	raw, _ := os.ReadFile(keys[0])
	var key struct {
		Created time.Time `json:"created"`
	}
	if err := json.Unmarshal(raw, &key); err != nil || key.Created.IsZero() {
		t.Fatalf("鍵に作った時刻が無い: %v", err)
	}
	if key.Created.Before(since) {
		t.Fatalf("目印 (%v) が、鍵 (%v) より後に置かれた", since, key.Created)
	}
}

func TestPullPutsSinceMark(t *testing.T) {
	dir := useOuter(t)

	if err := pull(context.Background()); err != nil {
		t.Fatal(err)
	}

	if sinceMark(t, dir).IsZero() {
		t.Fatal("目印の時刻が空")
	}
}

// 目印が壊れていても、取り込みは止めない。
func TestBrokenSinceMarkDoesNotStopPull(t *testing.T) {
	dir := useOuter(t)
	if err := os.MkdirAll(filepath.Join(dir, "envelopes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "envelopes", ".since"), []byte("いつか\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := pull(context.Background()); err != nil {
		t.Fatalf("目印が壊れているだけで、取り込みが止まった: %v", err)
	}
}

// 保管場所を用意できないときは、鍵を作らない。時計に寄らずに、保管場所が鍵より先であることを見る。
func TestRotateMakesNoKeyWhenStoreCannotBePrepared(t *testing.T) {
	dir := useOuter(t)
	// 保管場所の位置に普通のファイルを置いて、用意できなくする。
	if err := os.WriteFile(filepath.Join(dir, "envelopes"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := rotate(context.Background())

	if err == nil {
		t.Fatal("保管場所を用意できないのに、鍵の切り替えが終わった")
	}
	keys, _ := filepath.Glob(filepath.Join(dir, "keys", "*.json"))
	if len(keys) != 0 {
		t.Fatalf("保管場所より先に、鍵を作った: %v", keys)
	}
}

// 引用符を忘れて余った引数は、黙って捨てない。
func TestOpenRefusesLeftoverArgs(t *testing.T) {
	useOuter(t)
	// 守りが無い版でも、プログラムが終わらずに先へ進んで、試験として落ちるようにする (つながらない相手を置く)。
	t.Setenv("KY_LEDGER_URL", "http://127.0.0.1:1")
	t.Setenv("KY_LEDGER_TOKEN", "unused")
	args := []string{"-order", "o-00000000000000000000000000000000", "-actor", "a", "-role", "shipping", "-reason", "問い合わせ", "123"}

	for _, ship := range []bool{false, true} {
		err := openOne(context.Background(), "open", args, ship)

		if err == nil || !strings.Contains(err.Error(), "読めない引数") {
			t.Fatalf("余った引数を断らない (ship=%v): %v", ship, err)
		}
	}
}

func TestStatusRefusesLeftoverArgs(t *testing.T) {
	useOuter(t)

	err := setStatus(context.Background(), []string{"-order", "o-00000000000000000000000000000000", "-status", "shipped", "extra"})

	if err == nil || !strings.Contains(err.Error(), "読めない引数") {
		t.Fatalf("余った引数を断らない: %v", err)
	}
}
