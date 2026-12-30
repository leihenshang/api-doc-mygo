// api-doc-mygo is a runnable verification client for api-doc-go, built with
// MyGo's native UI (package github.com/egoist/mygo/ui). It reads the same
// collection YAML as the desktop client and sends real HTTP requests.
//
//	cd api-doc-mygo && go run .
//	go run . -collection /path/to/collection -env dev
//	go test ./...
package app

import (
	"flag"
	"log"
	"os"
	"strings"

	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/redact"
	"api-doc-mygo/internal/settings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// autoStartMock starts the local Mock only when the user left it enabled.
// A fresh settings file has MockEnabled=false, so installing the app no longer
// opens a listener the user did not ask for.
func autoStartMock(noMock bool, prefs settings.Settings) bool {
	return !noMock && prefs.MockEnabled
}

// appWindowOptions keeps the title-bar experiment testable without opening a
// real window: "hidden" turns the app toolbar into the title bar.
func appWindowOptions(titlebar string, content mygo.Content) mygo.WindowOptions {
	opts := mygo.WindowOptions{
		Title:     appBrand,
		Width:     1120,
		Height:    760,
		MinWidth:  800,
		MinHeight: 520,
		StateKey:  channel.AppDir() + "-main",
		Content:   content,
	}
	if titlebar == "hidden" {
		opts.TitleBarStyle = mygo.TitleBarHidden
		opts.TitleBarHeight = appToolbarTitleHeight
		opts.HideWindowButtons = true
	} else {
		opts.TitleBarStyle = mygo.TitleBarDefault
	}
	return opts
}

// Main is the desktop entry point called by the tiny root main.
func Main() {
	collectionsFlag := flag.String("collection", "", "集合目录，多个用逗号分隔；留空用内置示例集合")
	envFlag := flag.String("env", "", "启动时选中的环境名")
	noMockFlag := flag.Bool("no-mock", false, "不自动启动内置 Mock 服务")
	noWatchFlag := flag.Bool("no-watch", false, "不监听集合目录的外部改动")
	mdEditorFlag := flag.Bool("md-editor", false, "启动 MD 编辑器可行性实验窗口（源码/预览/分屏）")
	mdModeFlag := flag.String("md-mode", "split", "实验窗口初始模式：source / preview / split（preview 含 Mermaid 图表）")
	urlHighlightFlag := flag.Bool("url-highlight", true, "请求地址栏使用可编辑的 {{var}} 行内高亮实验组件")
	themeFlag := flag.String("theme", "", "外观：dark / light / system（留空跟随系统）")
	trayFlag := flag.Bool("tray", true, "启动时添加系统托盘图标")
	titlebarFlag := flag.String("titlebar", "hidden", "窗口顶栏：hidden（与应用工具栏融合）/ default（系统标题栏）")
	langFlag := flag.String("lang", "", "界面语言：zh / en（留空沿用设置里的选择）")
	panelFlag := flag.String("panel", "", "启动时打开面板：mcp")
	flag.Parse()
	channel.Detect(os.Args[0])
	appBrand = channel.Brand()
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		appVersion = channel.Version(v)
	} else {
		appVersion = channel.Version(appVersion)
	}
	if !validPanel(*panelFlag) {
		log.Fatalf("未知面板 %q（支持 mcp）", *panelFlag)
	}

	// MD 编辑器实验是独立窗口，不加载集合、不启动 Mock 服务。
	if *mdEditorFlag {
		mode := map[string]int{"source": modeSource, "preview": modePreview, "split": modeSplit}[*mdModeFlag]
		runMDEditor(mode)
		return
	}

	// A second launch forwards its command line here and exits. Bring the
	// existing window forward instead of starting another desktop instance.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	var a *app
	mygo.App.OnSecondInstance(func([]string, string) {
		if a != nil && a.win != nil {
			a.win.Restore()
			a.win.Focus()
		}
	})

	// Judge this start before loading anything that can fail: an update whose
	// first start dies here is rolled back on the next launch when the build
	// carries an updater (no-op in dev builds and builds without one).
	mygo.Updater.JudgeStart()

	var collections []*collection
	for _, dir := range strings.Split(*collectionsFlag, ",") {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		c, err := loadCollection(dir)
		if err != nil {
			log.Fatal(redact.Error(err))
		}
		collections = append(collections, c)
	}
	// No explicit -collection: reopen what the previous run had. Only when
	// nothing remembered can be loaded does the built-in demo take over.
	savedEnvs := map[string]string{}
	savedActive := 0
	savedZoom := float32(0)
	prefs, havePrefs := loadAppSettings()
	// The flag wins over the saved preference so a reviewer can show the English
	// interface without changing (and re-saving) the user's settings.
	setUILang(prefs.Language)
	if strings.TrimSpace(*langFlag) != "" {
		setUILang(*langFlag)
	}
	st, haveSession := loadSession()
	docModes, docSplits := st.DocModes, st.DocSplits
	if havePrefs {
		// settings.json is authoritative once it exists; session.json is only
		// the one-time migration source.
		st = sessionFromSettings(prefs)
		haveSession = true
		savedZoom = float32(prefs.UIScale) / 100
	} else if haveSession && st.Zoom > 0 {
		savedZoom = st.Zoom
	}
	if len(collections) == 0 && haveSession {
		if cols, envs, active := collectionsFromSession(st); len(cols) > 0 {
			collections, savedEnvs, savedActive = cols, envs, active
		}
	}
	hadRoots := len(collections) > 0
	if len(collections) == 0 {
		// The demo is materialized under the config dir so its contents can be
		// edited and saved (falls back to the in-memory demo on any error).
		collections = []*collection{ensureDemoCollection()}
	}

	a = newApp(collections)
	a.persist = true
	a.history = loadHistoryFile()
	a.prefs = prefs
	a.applyEditHistoryPolicy()
	setSealSecrets(!a.prefs.NoSealSecrets)
	a.loadMCPConfig()
	if strings.TrimSpace(prefs.MockAddr) != "" {
		// prefs.MockAddr is the only address; nothing is copied out of it now.
	}
	a.docModes, a.docSplits = docModes, docSplits
	if a.docModes == nil {
		a.docModes = map[string]int{}
	}
	if a.docSplits == nil {
		a.docSplits = map[string]float32{}
	}
	a.applySplitSettings()
	if *panelFlag != "" {
		a.setPanel(*panelFlag)
	}
	if client, err := newHTTPClient(clientOptions(prefs)); err != nil {
		log.Println("HTTP 客户端设置：", redact.Error(err))
	} else {
		a.client = client
		a.cookies, _ = client.Jar.(*cookieJar)
	}
	if a.cookies == nil {
		a.cookies = newCookieJar(!prefs.NoCookiePersist, cookiesPath())
	}
	if savedZoom >= 0.5 && savedZoom <= 2 {
		a.zoom = savedZoom
	}
	a.urlHighlight = *urlHighlightFlag
	a.titlebarMode = *titlebarFlag
	for name, env := range savedEnvs {
		a.envNames[name] = env
	}
	if savedActive > 0 && savedActive < len(a.collections) {
		a.activeCol = savedActive
	}
	switch *themeFlag {
	case "dark":
		a.themeSource = mygo.ThemeDark
	case "light":
		a.themeSource = mygo.ThemeLight
	case "system":
		a.themeSource = mygo.ThemeSystem
	}
	if *themeFlag != "" {
		mygo.Theme.SetSource(a.themeSource)
	} else {
		switch prefs.Theme {
		case "dark":
			a.themeSource = mygo.ThemeDark
		case "light":
			a.themeSource = mygo.ThemeLight
		case "system":
			a.themeSource = mygo.ThemeSystem
		}
		if prefs.Theme != "" {
			mygo.Theme.SetSource(a.themeSource)
		}
	}
	if *envFlag != "" {
		for _, c := range collections {
			if _, ok := c.Envs[*envFlag]; ok {
				a.envNames[envKey(c)] = *envFlag
			}
		}
	}
	if col := a.currentCollection(); col != nil && len(col.Requests) > 0 {
		a.openRequest(col.Requests[0])
	}
	// The overview is a normal closeable tab now: open one at startup so the
	// aggregate view has a place in the strip even when a request auto-opened.
	if len(a.tabs) == 0 || !a.tabs[0].isOverview() {
		a.openOverview()
	}
	// Persist the explicit -collection flags too, so the next plain launch
	// reopens them; only disk collections are written. Never write when the
	// app fell back to the demo because nothing could be restored.
	if hadRoots {
		a.remember()
	}

	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Role: mygo.RoleFileMenu},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleWindowMenu},
		}))
		// A fresh install starts with Mock off; users who turned it on keep
		// the switch in settings and get it started again.
		if autoStartMock(*noMockFlag, prefs) {
			a.toggleMock()
		}
		// The window's timer loops poll manual-sync bindings for server updates
		// and auto-save dirty tabs (view runs once, so both are armed from the
		// view onto timers).
		a.syncAutoPoll = true
		a.autoSavePoll = true
		a.win = mygo.NewWindow(appWindowOptions(*titlebarFlag, ui.View(a.view)))
		installWindowIcon(a.win)
		a.win.OnMaximize(func() { a.winMaximized.Set(true) })
		a.win.OnUnmaximize(func() { a.winMaximized.Set(false) })
		// Follow the active root for external edits once the app is running;
		// WatchFiles needs a live app, so it cannot start before this point.
		if col := a.currentCollection(); col != nil && !*noWatchFlag {
			a.startFileWatch(col)
		}
		// GTK can drop an icon set before the first frame; set it again once
		// the native window is ready so the taskbar gets it on every platform.
		a.win.OnReadyToShow(func() {
			installWindowIcon(a.win)
			if a.startMaximized() {
				a.win.Maximize()
			}
		})
		a.win.OnClose(func(e *mygo.CloseEvent) { a.handleWindowClose(e) })
		if *trayFlag || prefs.CloseToTray {
			a.toggleTray()
		}
		if prefs.MCPEnabled {
			if err := a.startMCP(); err != nil {
				log.Println("MCP 启动：", redact.Error(err))
			}
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(redact.Error(err))
	}
	a.shutdown()
}
