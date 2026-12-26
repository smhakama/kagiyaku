package main

import (
	"strings"
	"testing"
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
