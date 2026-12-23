// 中英双语：界面文案以中文原文作为消息 id，英文表按原文查。
//
// 用原文当 key 而不是 "dialog.save.title" 这类键，是因为这个客户端已经有
// 上千条文案，逐条起名只会让调用处和词条表两头都难读；原文在代码里就是
// 读者看到的那句话，缺翻译时也仍然是一句通顺的中文，不会露出 key 或空白。
package i18n

import (
	"fmt"
	"strings"
)

// 支持的语言标签。默认中文，和这个客户端其余文档、命令行输出一致。
const (
	langZH = "zh"
	langEN = "en"
)

// uiLang is the language the window draws. It is written on the main thread
// (settings, command line) and read while building a frame; mygo rebuilds the
// frame after every event, so switching it takes effect on the next frame
// without a restart.
var uiLang = langZH

// normalizeLang maps the tags desktops and settings files report onto the two
// languages this app ships: "en", "en-US", "en_GB.UTF-8" are English,
// everything else is Chinese, which is also the source language.
func normalizeLang(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	switch {
	case strings.HasPrefix(tag, "en"):
		return langEN
	case strings.HasPrefix(tag, "zh"):
		return langZH
	default:
		return langZH
	}
}

// setUILang switches the interface language. It accepts POSIX locales as well
// as BCP 47 tags so `-lang en_US.UTF-8` works like `-lang en`.
func setUILang(tag string) {
	uiLang = normalizeLang(tag)
	for _, fn := range langHooks {
		fn()
	}
}

// langHooks are told when the language changes, so a view built in the old
// language can be drawn again. The app registers the rebuild here.
var langHooks []func()

// OnLangChange registers fn to run after the language changes, for as long as
// the caller lives. It is called on the thread that changed it.
func OnLangChange(fn func()) {
	langHooks = append(langHooks, fn)
}

// langIsEN reports whether English is showing; the few places that need a
// different sentence structure (not just a different word) branch on it.
func langIsEN() bool { return uiLang == langEN }

// T says the Chinese text zh in the interface language. When English has no
// entry the Chinese text is returned: a missing translation must never hide a
// control or leave a label blank.
func T(zh string) string {
	if uiLang != langEN {
		return zh
	}
	if en, ok := enText[zh]; ok && en != "" {
		return en
	}
	return zh
}

// Tf is T for a format string. The placeholders are shared by both languages,
// so the arguments are passed through unchanged; the English entry may reorder
// them, which is why the whole sentence is translated rather than glued from
// fragments.
func Tf(zh string, args ...any) string {
	if uiLang != langEN {
		return fmt.Sprintf(zh, args...)
	}
	if en, ok := enText[zh]; ok && en != "" {
		return fmt.Sprintf(en, args...)
	}
	return fmt.Sprintf(zh, args...)
}

// Texts returns every message the interface can show, in the source language.
// Tests use it to check that an embedded font covers the whole UI instead of
// discovering a missing glyph as a blank box in front of a user.
func Texts() []string {
	out := make([]string, 0, len(enText))
	for zh := range enText {
		out = append(out, zh)
	}
	return out
}

// langLabel names a language in itself, for the settings picker.
func langLabel(tag string) string {
	if normalizeLang(tag) == langEN {
		return "English"
	}
	return "中文"
}

// Exported surface for packages outside i18n.
const (
	LangZH = langZH
	LangEN = langEN
)

func Normalize(tag string) string { return normalizeLang(tag) }
func SetLang(tag string)          { setUILang(tag) }
func Current() string             { return uiLang }
func IsEN() bool                  { return langIsEN() }
func LangLabel(tag string) string { return langLabel(tag) }
