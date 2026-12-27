package app

import (
	"strings"
	"testing"
)

// translateKindLabel reads a row label in English and puts the language back,
// so the check below proves the label follows the UI language at call time
// instead of being frozen into the package-level table at init.
func translateKindLabel(lookup func() string) string {
	old := langIsEN()
	defer func() {
		if old {
			setUILang(langEN)
			return
		}
		setUILang(langZH)
	}()
	setUILang(langEN)
	return lookup()
}

// 6 种取值原本靠三份手写清单对齐（iota 常量、switch、标签切片），漏改一份不报错，
// 只会让某个选项生成另一种字符。表驱动后这里把三件事钉住：常量索引与表行一一对应、
// 每个字母表非空且不重复、标签数量与表一致且互不相同。
func TestRandomKindTableCoversEveryKind(t *testing.T) {
	if len(randomKindTable) != 6 {
		t.Fatalf("randomKindTable 有 %d 行，应为 6 种取值", len(randomKindTable))
	}
	// 常量名是表行号的别名：谁把表调了顺序，这里就会红。
	for _, c := range []struct {
		kind     int
		alphabet string
	}{
		{randomKindDigits, randomDigits},
		{randomKindLower, randomLower},
		{randomKindUpper, randomUpper},
		{randomKindLetter, randomLower + randomUpper},
		{randomKindHex, randomHex},
		{randomKindMixed, randomDigits + randomLower + randomUpper},
	} {
		if got := randomKindTable[c.kind].alphabet; got != c.alphabet {
			t.Errorf("表第 %d 行的字母表 = %q，应为 %q", c.kind, got, c.alphabet)
		}
		if got := (randomTool{Kind: c.kind}).alphabet(); got != c.alphabet {
			t.Errorf("Kind %d 取到的字母表 = %q，应为 %q", c.kind, got, c.alphabet)
		}
	}
	for i, k := range randomKindTable {
		if k.alphabet == "" {
			t.Errorf("第 %d 行的字母表是空的", i)
		}
		if k.label() == "" {
			t.Errorf("第 %d 行没有标签", i)
		}
		if en := translateKindLabel(k.label); en == k.label() {
			t.Errorf("第 %d 行的标签 %q 没有英文词条：英文界面会露出中文", i, k.label())
		}
		seen := map[rune]bool{}
		for _, ch := range k.alphabet {
			if seen[ch] {
				t.Errorf("第 %d 行的字母表里 %q 重复", i, ch)
			}
			seen[ch] = true
		}
	}

	labels := randomToolKinds()
	if len(labels) != len(randomKindTable) {
		t.Fatalf("标签 %d 个，表有 %d 行", len(labels), len(randomKindTable))
	}
	seen := map[string]bool{}
	for i, lbl := range labels {
		if strings.TrimSpace(lbl) == "" {
			t.Errorf("第 %d 个标签是空的", i)
		}
		if seen[lbl] {
			t.Errorf("标签 %q 重复：选择器会把两个类型显示成一个", lbl)
		}
		seen[lbl] = true
	}

	// 越界的 kind 退回数字字母表，与原来 switch 的 default 分支一致。
	for _, kind := range []int{-1, len(randomKindTable), 99} {
		if got := (randomTool{Kind: kind}).alphabet(); got != randomDigits {
			t.Errorf("Kind %d 的字母表 = %q，应为数字", kind, got)
		}
	}

	// 每种取值生成的字符都来自它自己的字母表。
	for i := range randomKindTable {
		want := randomKindTable[i].alphabet
		v, err := generateRandomValue(randomTool{Kind: i, Len: 24})
		if err != nil {
			t.Fatalf("Kind %d 生成失败：%v", i, err)
		}
		if len(v) != 24 {
			t.Errorf("Kind %d 长度 = %d，应为 24", i, len(v))
		}
		if strings.Trim(v, want) != "" {
			t.Errorf("Kind %d 出现了字母表之外的字符：%q", i, v)
		}
	}
}
