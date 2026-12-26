// Package inputcheck は、外から来た入力を確かめる小さな道具を持つ。
//
// 検討中の見本であり、専門家の点検を受けていない。
package inputcheck

import (
	"encoding/json"
	"errors"
	"io"
	"unicode"
)

var ErrInvalid = errors.New("inputcheck: 入力の形が正しくない")

// DecodeStrict は JSON を 1 つだけ読む。知らない項目があるとき、後ろに余りがあるときは受け付けない。
func DecodeStrict(r io.Reader, v any) error {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return ErrInvalid
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) { // 守り:後ろの余り
		return ErrInvalid
	}
	return nil
}

// CleanText は、長すぎないことと、制御文字・書式文字 (画面の表示の向きを変える文字など)・
// 行や段落の区切りの文字が入っていないことを確かめる。
// 見えない文字を全部断るわけではない (例: U+3164 のような、字の扱いの空白は通る)。
func CleanText(s string, maxRunes int) bool {
	n := 0
	for _, r := range s {
		n++
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) { // 守り:見えない文字
			return false
		}
	}
	return n <= maxRunes
}
