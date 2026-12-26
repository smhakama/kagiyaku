package inputcheck

import (
	"strings"
	"testing"
)

type sample struct {
	Name string `json:"name"`
}

func TestDecodeStrictAcceptsExactlyOneObject(t *testing.T) {
	var got sample

	err := DecodeStrict(strings.NewReader(`{"name":"a"}`+"\n"), &got)

	if err != nil || got.Name != "a" {
		t.Fatalf("正しい入力が読めない: %v %+v", err, got)
	}
}

func TestDecodeStrictRejectsUnknownFieldsAndTrailingData(t *testing.T) {
	cases := map[string]string{
		"知らない項目":    `{"name":"a","extra":1}`,
		"後ろに閉じかっこ":  `{"name":"a"}}`,
		"後ろにもう 1 つ": `{"name":"a"}{"name":"b"}`,
		"後ろに文字":     `{"name":"a"} xxx`,
		"JSON でない":  `name=a`,
		"空":         ``,
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			var got sample
			if err := DecodeStrict(strings.NewReader(input), &got); err == nil {
				t.Fatal("受け付けてはいけない入力が通った")
			}
		})
	}
}

func TestCleanTextRejectsInvisibleCharactersAndLongValues(t *testing.T) {
	bad := map[string]string{
		"改行":          "a\nb",
		"タブ":          "a\tb",
		"端末の制御":       "a\x1b[2J",
		"表示の向きを変える文字": "abc\u202Etxt.exe",
		"幅の無い文字":      "a\u200Bb",
		"行の区切りの文字":    "a\u2028b",
		"段落の区切りの文字":   "a\u2029b",
		"長すぎる":        strings.Repeat("あ", 11),
	}
	for name, input := range bad {
		t.Run(name, func(t *testing.T) {
			if CleanText(input, 10) {
				t.Fatal("受け付けてはいけない文字が通った")
			}
		})
	}
	for _, good := range []string{"", "試験 太郎", "千代田区 1-2-3", strings.Repeat("あ", 10)} {
		if !CleanText(good, 10) {
			t.Fatalf("ふつうの文字がはじかれた: %q", good)
		}
	}
}
