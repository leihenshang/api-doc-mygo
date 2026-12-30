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
	mdMode           ui.Signal[string] // source | preview | split
	maxMiB           ui.Signal[float64]
	overwriteConfirm ui.Signal[bool]
	autoDetectType   ui.Signal[bool]
	pdfFont          ui.Signal[string]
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
	// 编辑记录清理（全局）
	editHistoryAuto ui.Signal[bool] // true = 自动清理旧版本
	editHistoryDays ui.Signal[float64]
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
//
// The field list is the mirror's own (syncSettingsForm) — the two used to be
// the same forty lines written twice, and a new setting that reached only one
// of them failed silently. Seeding adds one thing: the PDF font line, which a
// fresh form has not computed yet. The lookup reads the file system, so it
// runs here or on a real edit, never per frame.
func (a *app) seedSettingsForm() {
	a.syncSettingsForm()
	if f := &a.form; f.pdfStatus.Peek().Text == "" {
		f.pdfStatus.Set(pdfFontStatusFor(a.prefs.PDFFont))
	}
}

// settingsActionSignal rebuilds the local pane's runtime-status row (the
// Mock start/stop button and the tray button): both read plain fields/objects
// that are changed outside this dialog.
func (a *app) settingsActionSignal() *ui.Signal[int] {
	if a.settingsActionSig == nil {
		a.settingsActionSig = ui.NewSignal(0)
	}
	return a.settingsActionSig
}

// bumpSettingsAction redraws the local pane's runtime-status row after a
// start/stop of Mock or the tray icon. The labels are built once, so a plain
// read would leave "启动 Mock" on screen after the service started elsewhere.
func (a *app) bumpSettingsAction() {
	if sig := a.settingsActionSig; sig != nil {
		sig.Set(sig.Peek() + 1)
	}
}

// aboutStatusSignal is the about pane's update-status line: checkUpdates runs
// in a handler and updates this signal so the line drawn for the pane shows
// the result without rebuilding the whole dialog.
func (a *app) aboutStatusSignal() *ui.Signal[string] {
	if a.aboutStatusSig == nil {
		a.aboutStatusSig = ui.NewSignal(a.aboutStatus)
	}
	return a.aboutStatusSig
}

// syncSettingsForm mirrors a change made outside the settings controls into
// them while the dialog is open: the Mock service toggled from its button or
// the status panel (a.prefs.MockEnabled and MockAddr), a theme or zoom set
// elsewhere, the language switched through i18n. Each control writes a.prefs
// in its own OnChange, so while the two agree this writes nothing.
//
// It is the one field list: seeding calls it too, so adding a setting means
// adding it here and once per direction (write on change, watch) rather than
// to two parallel copies.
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
	formSetBool(&f.overwriteConfirm, !p.NoOverwriteConfirm)
	formSetBool(&f.autoDetectType, !p.NoAutoDetectType)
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
	formSetBool(&f.editHistoryAuto, !p.NoEditHistoryCleanup)
	formSetFloat(&f.editHistoryDays, float64(p.EditHistoryRetentionDays()))
}

// watchSettingsForm connects the settings dialog's form signals to the app:
// the controls write their signal directly (no OnChange callback), and this
// Watch writes a changed value into a.prefs (and runs the field's side
// effect). Values arriving the other way — seedSettingsForm, a rollback,
// syncSettingsForm mirroring an external change, or a setter such as
// toggleMock/toggleTheme/setLanguage writing the form — already equal the
// model, and watchAfterChange skips them, so effects (switching language,
// zooming, applying the theme, reading the PDF font, applying insecure SSL)
// run only for a real edit. The settings panes call this while they are
// built, so the watches live as long as the pane shown.
func (a *app) watchSettingsForm(c *ui.Context) {
	f := &a.form

	// 外观
	watchAfterChange(f.lang.Get, func() int { return boolInt(langIsEN()) }, func(v int) {
		if v == 1 {
			a.setLanguage(langEN)
		} else {
			a.setLanguage(langZH)
		}
	})
	watchAfterChange(f.zoom.Get, func() string { return zoomLabel(a.zoom) }, func(v string) {
		a.zoom = zoomValue(v)
		a.remember()
		if c != nil {
			// Kept so a cancelled edit can restore the window zoom without
			// calling ui.Current() outside a frame.
			a.zoomCtx = c
			c.SetZoom(a.zoom)
		}
	})
	watchAfterChange(f.theme.Get, func() int { return themeIndex(a.themeSource) }, func(v int) {
		a.applyThemeIndex(v)
	})
	watchAfterChange(f.startWindowed.Get, func() bool { return a.prefs.StartWindowed }, func(v bool) {
		a.prefs.StartWindowed = v
	})
	watchAfterChange(f.closeToTray.Get, func() bool { return a.prefs.CloseToTray }, func(v bool) {
		a.prefs.CloseToTray = v
	})

	// 文档与响应
	watchAfterChange(f.mdMode.Get, func() string { return mdModeName(a.prefs.MdEditorMode) }, func(v string) {
		a.prefs.MdEditorMode = v
		mdDefaultMode = mdModeFromName(v)
	})
	watchAfterChange(f.overwriteConfirm.Get, func() bool { return !a.prefs.NoOverwriteConfirm }, func(v bool) {
		a.prefs.NoOverwriteConfirm = !v
	})
	watchAfterChange(f.autoDetectType.Get, func() bool { return !a.prefs.NoAutoDetectType }, func(v bool) {
		a.prefs.NoAutoDetectType = !v
	})
	watchAfterChange(f.pdfFont.Get, func() string { return a.prefs.PDFFont }, func(v string) {
		a.prefs.PDFFont = v
		// The lookup reads the file system, so it runs when the path really
		// changes, not on every frame or on a mirrored write.
		f.pdfStatus.Set(pdfFontStatusFor(v))
	})

	// 网络
	watchAfterChange(f.proxy.Get, func() string { return a.prefs.Proxy }, func(v string) {
		a.prefs.Proxy = v
	})
	watchAfterChange(f.clientCert.Get, func() string { return a.prefs.ClientCert }, func(v string) {
		a.prefs.ClientCert = v
	})
	watchAfterChange(f.clientKey.Get, func() string { return a.prefs.ClientKey }, func(v string) {
		a.prefs.ClientKey = v
	})
	watchAfterChange(f.noFollowRedirects.Get, func() bool { return a.prefs.NoFollowRedirects }, func(v bool) {
		a.prefs.NoFollowRedirects = v
	})
	watchAfterChange(f.noCookiePersist.Get, func() bool { return a.prefs.NoCookiePersist }, func(v bool) {
		a.prefs.NoCookiePersist = v
	})
	watchAfterChange(f.insecureSSL.Get, func() bool { return a.prefs.InsecureSSL }, func(v bool) {
		a.setInsecureSSL(v)
	})
	watchAfterChange(f.noSealSecrets.Get, func() bool { return a.prefs.NoSealSecrets }, func(v bool) {
		a.prefs.NoSealSecrets = v
	})

	// 本地
	watchAfterChange(f.copyPrompt.Get, func() string { return a.prefs.CopyPromptTemplate }, func(v string) {
		a.prefs.CopyPromptTemplate = v
	})
	watchAfterChange(f.noAutoSave.Get, func() bool { return a.prefs.NoAutoSave }, func(v bool) {
		a.prefs.NoAutoSave = v
	})
	watchAfterChange(f.collectionRoot.Get, func() string { return a.prefs.CollectionRoot }, func(v string) {
		a.prefs.CollectionRoot = v
	})
	watchAfterChange(f.mockEnabled.Get, func() bool { return a.prefs.MockEnabled }, func(v bool) {
		a.prefs.MockEnabled = v
	})
	watchAfterChange(f.mockAddr.Get, func() string { return a.prefs.MockAddr }, func(v string) {
		a.prefs.MockAddr = v
	})
	watchAfterChange(f.editHistoryAuto.Get, func() bool { return !a.prefs.NoEditHistoryCleanup }, func(v bool) {
		a.prefs.NoEditHistoryCleanup = !v
	})
	watchAfterChange(f.editHistoryDays.Get, func() float64 { return float64(a.prefs.EditHistoryRetentionDays()) }, func(v float64) {
		a.prefs.EditHistoryDays = int(v)
	})
}
