package main

import "testing"

func TestReceiversNeedTwoWithMatchingTokens(t *testing.T) {
	if got, err := receivers("http://a,http://b", "t1,t2"); err != nil || len(got) != 2 || got[1].Token != "t2" {
		t.Fatalf("got %v %v", got, err)
	}
	for name, c := range map[string][2]string{
		"受け口が 1 つ":  {"http://a", "t1"},
		"合言葉が足りない":  {"http://a,http://b", "t1"},
		"合言葉が空":     {"http://a,http://b", "t1,"},
		"宛先が空":      {"http://a,", "t1,t2"},
		"同じ宛先が 2 つ": {"http://a,http://a", "t1,t2"},
	} {
		if _, err := receivers(c[0], c[1]); err == nil {
			t.Errorf("%s: 断らなかった", name)
		}
	}
}

func TestResumeNeedsYesAndCommandsRefuseBadArgs(t *testing.T) {
	t.Setenv("KY_DESK_TOKEN", "x")
	for name, args := range map[string][]string{
		"命令が無い":       {},
		"知らない命令":      {"halt"},
		"-yes の無い再開":  {"resume", "-url", "http://127.0.0.1:1"},
		"余った引数":       {"state", "extra"},
		"合言葉の無い机を起こす": {"run"},
	} {
		if err := run(args); err == nil {
			t.Errorf("%s: 断らなかった", name)
		}
	}
}
