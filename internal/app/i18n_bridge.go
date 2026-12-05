package app

import "api-doc-mygo/internal/i18n"

const (
	langZH = i18n.LangZH
	langEN = i18n.LangEN
)

func setUILang(tag string)             { i18n.SetLang(tag) }
func langIsEN() bool                   { return i18n.IsEN() }
func langLabel(tag string) string      { return i18n.LangLabel(tag) }
func T(zh string) string               { return i18n.T(zh) }
func Tf(zh string, args ...any) string { return i18n.Tf(zh, args...) }
