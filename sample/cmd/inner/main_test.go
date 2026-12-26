package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"sealedcheckout.example/sample/internal/puller"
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
