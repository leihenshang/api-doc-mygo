package app

import (
	"github.com/egoist/mygo/ui"
)

// settingsForm is the editable state of the settings dialog: one signal per
// control, which the control binds directly (ui.Checkbox, ui.Switch,
// ui.TextInput, ui.Select, ui.Segmented and the signal stepper).
//
// The dialog used to wrap every a.prefs field in a throwaway signal made
// while the view was built (ui_compat.go's *Field helpers), so a control only
// ever showed what the app held when the dialog was made, and the ones that
// applied a choice by comparing a local copy during the build did nothing at
// all once the view stopped running every frame. Here the signals live across
// frames: the dialog is seeded from the app when it opens (and after a
// rollback), a control's OnChange writes the value into a.prefs (and runs its
// side effect), and uiBridge copies a change made elsewhere in the app into
// the form while the dialog is up.
//
// The struct is held by value on app and never copied: a ui.Signal links its
// readers to its own address.
type settingsForm struct {
	// 外观
	lang     ui.Signal[int]    // 0 中文, 1 English
	zoom     ui.Signal[string] // a zoomLabels entry
	theme    ui.Signal[int]    // 0 跟随系统, 1 浅色, 2 深色
	docSplit ui.Signal[float64]
	// 显示（勾选）
	startWindowed ui.Signal[bool]
	closeToTray   ui.Signal[bool]
	// 文档与响应
	mdMode  ui.Signal[string] // source | preview | split
	maxMiB  ui.Signal[float64]
	pdfFont ui.Signal[string]
	// pdfStatus is the line under the PDF font field: the font found for the
	// text in pdfFont, or why none was. It is recomputed when the field
	// changes (not on a frame), so the lookup's file reads stay there.
	pdfStatus ui.Signal[pdfFontStatus]
	// 网络
	timeout           ui.Signal[float64]
	proxy             ui.Signal[string]
	clientCert        ui.Signal[string]
	clientKey         ui.Signal[string]
	noFollowRedirects ui.Signal[bool]
	noCookiePersist   ui.Signal[bool]
	insecureSSL       ui.Signal[bool]
	noSealSecrets     ui.Signal[bool]
	// 本地
	copyPrompt     ui.Signal[string]
	noAutoSave     ui.Signal[bool]
	collectionRoot ui.Signal[string]
	autoSaveSec    ui.Signal[float64]
	sortMode       ui.Signal[float64]
	mockEnabled    ui.Signal[bool]
	mockAddr       ui.Signal[string]
}

// pdfFontStatus is the PDF font line's text and whether it reports a failure
// (no usable font), which colours it Danger rather than muted.
type pdfFontStatus struct {
	Text string
	Err  bool
}

// mdModeName is MdEditorMode as the picker shows it: an empty or old value
// ("rich") reads as preview, the same fallback the old pane compared against.
func mdModeName(mode string) string {
	if mode == "" || mode == "rich" {
		return "preview"
	}
	return mode
}

// pdfFontStatusFor finds the font the PDF export would use for preferred and
// says so in one line. It reads the file system, so it runs when the setting
// is seeded or edited, never while a frame is built.
func pdfFontStatusFor(preferred string) pdfFontStatus {
	if font, err := findPDFFont(preferred); err == nil {
		return pdfFontStatus{Text: Tf("当前字体：%s", font)}
	} else {
		return pdfFontStatus{Text: err.Error(), Err: true}
	}
}

// setBool, setString, setInt and setFloat write a form signal only when it
// differs: the seeding and the per-frame mirror both run when most fields
// already agree, and an equal Set of a zero signal still wakes its readers.
func formSetBool(sig *ui.Signal[bool], v bool) {
	if sig.Peek() != v {
		sig.Set(v)
	}
}

func formSetString(sig *ui.Signal[string], v string) {
	if sig.Peek() != v {
		sig.Set(v)
	}
}

func formSetInt(sig *ui.Signal[int], v int) {
	if sig.Peek() != v {
		sig.Set(v)
	}
}

func formSetFloat(sig *ui.Signal[float64], v float64) {
	if sig.Peek() != v {
		sig.Set(v)
	}
}

// seedSettingsForm brings the settings form in line with the app: the prefs,
// the zoom, the appearance source and the interface language. openSettings
// calls it before the dialog is shown, and a rollback calls it so the controls
// the user sees on reopening hold what was restored.
func (a *app) seedSettingsForm() {
	f := &a.form
	p := a.prefs

	formSetInt(&f.lang, boolInt(langIsEN()))
	formSetString(&f.zoom, zoomLabel(a.zoom))
	formSetInt(&f.theme, themeIndex(a.themeSource))
	formSetFloat(&f.docSplit, float64(p.DocSplit))

	formSetBool(&f.startWindowed, p.StartWindowed)
	formSetBool(&f.closeToTray, p.CloseToTray)

	formSetString(&f.mdMode, mdModeName(p.MdEditorMode))
	formSetFloat(&f.maxMiB, float64(p.MaxResponseMB()))
	if f.pdfFont.Peek() != p.PDFFont || f.pdfStatus.Peek().Text == "" {
		f.pdfFont.Set(p.PDFFont)
		f.pdfStatus.Set(pdfFontStatusFor(p.PDFFont))
	}

	formSetFloat(&f.timeout, float64(p.TimeoutSec))
	formSetString(&f.proxy, p.Proxy)
	formSetString(&f.clientCert, p.ClientCert)
	formSetString(&f.clientKey, p.ClientKey)
	formSetBool(&f.noFollowRedirects, p.NoFollowRedirects)
	formSetBool(&f.noCookiePersist, p.NoCookiePersist)
	formSetBool(&f.insecureSSL, p.InsecureSSL)
	formSetBool(&f.noSealSecrets, p.NoSealSecrets)

	formSetString(&f.copyPrompt, p.CopyPromptTemplate)
	formSetBool(&f.noAutoSave, p.NoAutoSave)
	formSetString(&f.collectionRoot, p.CollectionRoot)
	formSetFloat(&f.autoSaveSec, float64(p.AutoSaveSec))
	formSetFloat(&f.sortMode, float64(p.SortMode))
	formSetBool(&f.mockEnabled, p.MockEnabled)
	formSetString(&f.mockAddr, p.MockAddr)
}

// syncSettingsForm mirrors a change made outside the settings controls into
// them while the dialog is open: the Mock service toggled from its button or
// the status panel (a.prefs.MockEnabled and MockAddr), a theme or zoom set
// elsewhere, the language switched through i18n. Each control writes a.prefs
// in its own OnChange, so while the two agree this writes nothing.
func (a *app) syncSettingsForm() {
	f := &a.form
	p := a.prefs

	formSetInt(&f.lang, boolInt(langIsEN()))
	formSetString(&f.zoom, zoomLabel(a.zoom))
	formSetInt(&f.theme, themeIndex(a.themeSource))
	formSetFloat(&f.docSplit, float64(p.DocSplit))

	formSetBool(&f.startWindowed, p.StartWindowed)
	formSetBool(&f.closeToTray, p.CloseToTray)

	formSetString(&f.mdMode, mdModeName(p.MdEditorMode))
	formSetFloat(&f.maxMiB, float64(p.MaxResponseMB()))
	if f.pdfFont.Peek() != p.PDFFont {
		f.pdfFont.Set(p.PDFFont)
		f.pdfStatus.Set(pdfFontStatusFor(p.PDFFont))
	}

	formSetFloat(&f.timeout, float64(p.TimeoutSec))
	formSetString(&f.proxy, p.Proxy)
	formSetString(&f.clientCert, p.ClientCert)
	formSetString(&f.clientKey, p.ClientKey)
	formSetBool(&f.noFollowRedirects, p.NoFollowRedirects)
	formSetBool(&f.noCookiePersist, p.NoCookiePersist)
	formSetBool(&f.insecureSSL, p.InsecureSSL)
	formSetBool(&f.noSealSecrets, p.NoSealSecrets)

	formSetString(&f.copyPrompt, p.CopyPromptTemplate)
	formSetBool(&f.noAutoSave, p.NoAutoSave)
	formSetString(&f.collectionRoot, p.CollectionRoot)
	formSetFloat(&f.autoSaveSec, float64(p.AutoSaveSec))
	formSetFloat(&f.sortMode, float64(p.SortMode))
	formSetBool(&f.mockEnabled, p.MockEnabled)
	formSetString(&f.mockAddr, p.MockAddr)
}
