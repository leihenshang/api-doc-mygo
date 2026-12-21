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

// randomDefaults is what a fresh app starts with: a 16-character mixed token,
// the most common request in an API debugger.
func randomDefaults() randomTool {
	return randomTool{Kind: randomKindMixed, Len: randomDefLen}
}

// randomToolKinds returns the selector labels in the order randomTool.Kind
// indexes them. Kept next to the alphabets so the two cannot drift apart.
func randomToolKinds() []string {
	return []string{T("数字"), T("小写字母"), T("大写字母"), T("字母"), T("十六进制"), T("混合")}
}

func (r randomTool) alphabet() string {
	switch r.Kind {
	case randomKindLower:
		return randomLower
	case randomKindUpper:
		return randomUpper
	case randomKindLetter:
		return randomLower + randomUpper
	case randomKindHex:
		return randomHex
	case randomKindMixed:
		return randomDigits + randomLower + randomUpper
	default:
		return randomDigits
	}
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
