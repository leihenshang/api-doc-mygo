package app

import (
	"crypto/rand"
	"errors"
)

// randomTool holds the options of the local random generator: which character
// kind to draw from and how many characters to draw. Plain data so the
// generator stays a pure function and tests cover every kind without a frame.
type randomTool struct {
	Kind int     // index into randomToolKinds()
	Len  float64 // 1–4096
}

// randomKind* index randomKindTable: a kind is a row in the table, and the
// constants exist only so callers and the default selection can name a row.
const (
	randomKindDigits = iota
	randomKindLower
	randomKindUpper
	randomKindLetter
	randomKindHex
	randomKindMixed
)

const (
	randomMaxLen = 4096
	randomDefLen = 16
)

const (
	randomDigits = "0123456789"
	randomLower  = "abcdefghijklmnopqrstuvwxyz"
	randomUpper  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	randomHex    = "0123456789abcdef"
)

// randomKindTable is the one list behind the kind picker and the alphabet
// lookup. They used to be three lists kept in step by hand (iota constants, a
// switch, a label slice), and a missed one showed as a kind that generated the
// wrong characters with the right-looking label. The label is a lazy T call,
// not a plain string: the language is chosen after the package loads, so
// translating here at init would freeze one language, and keeping the literal
// inside T("…") is what lets the i18n gate see the key as used.
var randomKindTable = []struct {
	label    func() string
	alphabet string
}{
	{func() string { return T("数字") }, randomDigits},
	{func() string { return T("小写字母") }, randomLower},
	{func() string { return T("大写字母") }, randomUpper},
	{func() string { return T("字母") }, randomLower + randomUpper},
	{func() string { return T("十六进制") }, randomHex},
	{func() string { return T("混合") }, randomDigits + randomLower + randomUpper},
}

// randomDefaults is what a fresh app starts with: a 16-character mixed token,
// the most common request in an API debugger.
func randomDefaults() randomTool {
	return randomTool{Kind: randomKindMixed, Len: randomDefLen}
}

// randomToolKinds returns the selector labels in the order randomTool.Kind
// indexes them.
func randomToolKinds() []string {
	labels := make([]string, len(randomKindTable))
	for i, k := range randomKindTable {
		labels[i] = k.label()
	}
	return labels
}

func (r randomTool) alphabet() string {
	if r.Kind < 0 || r.Kind >= len(randomKindTable) {
		// 越界与老的 default 分支一致：退回数字。
		return randomKindTable[randomKindDigits].alphabet
	}
	return randomKindTable[r.Kind].alphabet
}

// randomString draws n characters from set. crypto/rand is the only source:
// generated values land in requests and tokens, where math/rand's predictable
// sequence would be a poor fit.
func randomString(set string, n int) (string, error) {
	if n < 1 || n > randomMaxLen {
		return "", errors.New(T("长度必须在 1–4096 之间"))
	}
	if set == "" {
		return "", errors.New(T("没有可用的字符"))
	}
	buf := make([]byte, n)
	for i := range buf {
		idx, err := cryptoPick(len(set))
		if err != nil {
			return "", errors.New(T("随机数生成失败：") + err.Error())
		}
		buf[i] = set[idx]
	}
	return string(buf), nil
}

// cryptoPick returns a uniform index in [0,n) from crypto/rand. A plain modulo
// biases alphabets whose size does not divide 256, so values at or above the
// limit are rejected; the alphabets here are small and the loop finishes in
// one or two rounds.
func cryptoPick(n int) (int, error) {
	if n <= 0 {
		return 0, errors.New("empty alphabet")
	}
	limit := 256 - 256%n
	var b [1]byte
	for {
		if _, err := rand.Read(b[:]); err != nil {
			return 0, err
		}
		if int(b[0]) < limit {
			return int(b[0]) % n, nil
		}
	}
}

func generateRandomValue(r randomTool) (string, error) {
	return randomString(r.alphabet(), int(r.Len))
}
