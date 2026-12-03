package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const mockAddr = "127.0.0.1:2027"

// setThemeSource is a variable so headless UI tests can observe appearance
// changes without driving mygo's real main loop.
var setThemeSource = func(s mygo.ThemeSource) { mygo.Theme.SetSource(s) }

// app holds all state the window draws. It is read and changed on the main
// thread; send results come back through Window.Update.
type app struct {
	win         *mygo.Window
	collections []*collection
	tabs        []*tab
	active      int
	seq         int
	selected    string            // ID of the request selected in the tree
	envNames    map[string]string // collection name -> selected env
	filter      string
	status      string
	statusErr   bool
	mock        *mockServer
	mockOn      bool
	mockErr     string

	history       []*result
	envOpen       bool
	envKey        string // collection name of the env being edited
	envDraftName  string
	envDraftVal   string
	historyOpen   bool
	newColOpen    bool
	newColName    string
	newColDir     string
	saveAsOpen    bool
	saveAsName    string
	newDocOpen    bool
	newDocName    string
	newDocFolder  string
	newDocLoc     string // dialog's selected location label (maps back to folder)
	aboutOpen     bool
	shortcutsOpen bool

	findOpen bool
	findText string

	urlHighlight bool             // experimental: inline {{var}} highlighting in the URL field
	themeSource  mygo.ThemeSource // appearance override used by the toolbar toggle
	panePercent  float32          // request pane width, draggable via the splitter
}

func newApp(collections []*collection) *app {
	a := &app{
		collections:  collections,
		active:       -1,
		envNames:     map[string]string{},
		urlHighlight: true,
		themeSource:  mygo.Theme.Source(),
		panePercent:  54,
	}
	for _, c := range collections {
		if len(c.EnvOrder) > 0 {
			a.envNames[c.Name] = c.EnvOrder[0]
		}
	}
	return a
}

func (a *app) currentCollection() *collection {
	if len(a.collections) == 0 {
		return nil
	}
	return a.collections[0]
}

func (a *app) currentEnv() *environment {
	c := a.currentCollection()
	if c == nil {
		return nil
	}
	return c.Envs[a.envNames[c.Name]]
}

func (a *app) activeTab() *tab {
	if a.active < 0 || a.active >= len(a.tabs) {
		return nil
	}
	return a.tabs[a.active]
}

// activeRequestTab returns the current tab only when it holds a request.
// Document tabs share a.tabs but have a nil Req, so every HTTP entry point
// must go through this guard instead of dereferencing activeTab().Req.
func (a *app) activeRequestTab() *tab {
	t := a.activeTab()
	if t == nil || t.isDoc() || t.Req == nil {
		return nil
	}
	return t
}

func (a *app) setStatus(s string, err bool) {
	a.status, a.statusErr = s, err
}

// toggleTheme flips between a forced light and dark appearance. mygo's
// Theme module repaints every window; widgets read c.Theme() each frame, so
// the URL editor's token colors and backgrounds follow automatically.
func (a *app) toggleTheme() {
	if a.themeSource == mygo.ThemeDark {
		a.themeSource = mygo.ThemeLight
	} else {
		a.themeSource = mygo.ThemeDark
	}
	setThemeSource(a.themeSource)
}

func (a *app) openRequest(r *Request) {
	for i, t := range a.tabs {
		if t.Req != nil && t.Req.ID != "" && t.Req.ID == r.ID {
			a.active = i
			return
		}
	}
	a.seq++
	draft := r.clone()
	draft.ID = r.ID
	a.tabs = append(a.tabs, &tab{Req: draft, Section: 0, Seq: a.seq})
	a.active = len(a.tabs) - 1
	a.selected = r.ID
	a.setStatus("已打开 "+displayName(r), false)
}

// openDoc opens a markdown document in a tab. An already-open document is
// reused rather than duplicated, matching how request tabs work.
func (a *app) openDoc(d *mdDoc) {
	if d == nil {
		return
	}
	for i, t := range a.tabs {
		if t.isDoc() && t.Doc.ID == d.ID {
			a.active = i
			return
		}
	}
	a.seq++
	a.tabs = append(a.tabs, &tab{Doc: d, Md: newMDEditor(d.Content), Seq: a.seq})
	a.active = len(a.tabs) - 1
	a.selected = d.ID
	a.setStatus("已打开文档 "+d.Name, false)
}

// closeTab removes a tab; document drafts that are dirty are still discarded
// here (the save button is explicit in this verification build).
func (a *app) closeTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
	if a.active >= len(a.tabs) {
		a.active = len(a.tabs) - 1
	}
}

func (a *app) newScratch() {
	a.seq++
	r := newRequest()
	r.Name = fmt.Sprintf("临时请求 %d", a.seq)
	r.ID = ""
	a.tabs = append(a.tabs, &tab{Req: r, Seq: a.seq})
	a.active = len(a.tabs) - 1
	a.setStatus("临时请求不会落盘，用「另存为」保存", false)
}

// send runs the active request. With a window it runs in a goroutine so the
// main thread keeps drawing; ui.Tester has no window, so tests run inline.
func (a *app) send() {
	t := a.activeRequestTab()
	if t == nil {
		a.setStatus("请先打开一个请求", true)
		return
	}
	if t.Sending {
		return
	}
	t.Sending = true
	t.Res = nil
	r := t.Req.clone()
	env := a.currentEnv()
	do := func() {
		res := send(context.Background(), r, env, nil)
		apply := func() {
			t.Sending = false
			t.Res = res
			if res.Err != nil {
				a.setStatus(res.Err.Error(), true)
			} else {
				a.setStatus(res.summary(), false)
				a.history = append(a.history, res)
				if len(a.history) > 100 {
					a.history = a.history[len(a.history)-100:]
				}
			}
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}
	if a.win != nil {
		go do()
	} else {
		do()
	}
}

func (a *app) saveActive() {
	t := a.activeTab()
	if t == nil {
		return
	}
	if t.isDoc() {
		a.saveActiveDoc()
		return
	}
	if t.Req == nil {
		a.setStatus("当前标签没有可保存的请求", true)
		return
	}
	c := a.currentCollection()
	if err := saveRequest(c, t.Req); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	t.Dirty = false
	a.setStatus("已保存 "+t.Req.Name, false)
}

// saveActiveDoc writes the current editor content back to the document's .md,
// syncing the active view first so source/richtext edits are never lost.
func (a *app) saveActiveDoc() {
	t := a.activeTab()
	if t == nil || !t.isDoc() {
		return
	}
	c := a.currentCollection()
	if c == nil || c.Dir == "" {
		a.setStatus("文档没有关联的磁盘集合，无法保存", true)
		return
	}
	if t.Md != nil {
		t.Doc.Content = t.Md.currentSource()
	}
	if err := saveDoc(c, t.Doc); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	if t.Md != nil {
		t.Md.dirty = false
		t.Md.status = "已保存"
	}
	t.Dirty = false
	a.setStatus("已保存文档 "+t.Doc.Name, false)
}

// newDocAt creates a document from a tree node and opens it in the editor.
// folder "" = docs/, "." = collection root.
func (a *app) newDocAt(folder, name string) {
	c := a.currentCollection()
	if c == nil {
		a.setStatus("请先打开一个集合", true)
		return
	}
	d, err := createDoc(c, folder, name)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.newDocOpen = false
	a.newDocName = ""
	a.setStatus("已新建文档 "+d.Name, false)
	a.openDoc(d)
}

func (a *app) saveAs(name string) {
	t := a.activeRequestTab()
	c := a.currentCollection()
	if t == nil || c == nil || c.Dir == "" {
		a.setStatus("请先打开一个磁盘集合里的请求再另存为", true)
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		a.setStatus("名称不能为空", true)
		return
	}
	folder := strings.TrimSpace(strings.Split(t.Req.Folder, "/")[0])
	dir := c.Dir
	if folder != "" {
		dir = filepath.Join(dir, filepath.FromSlash(folder))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	r := t.Req.clone()
	r.Name = name
	r.ID = filepath.ToSlash(filepath.Join(filepath.Base(dir), name+".yml"))
	if folder == "" {
		r.ID = name + ".yml"
	}
	path := filepath.Join(dir, name+".yml")
	if _, err := os.Stat(path); err == nil {
		r.ID = nextAvailableID(dir, name, folder)
	}
	t.Req = r
	if err := saveRequest(c, r); err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	t.Dirty = false
	a.saveAsOpen = false
	a.setStatus("已另存为 "+r.Name, false)
}

func nextAvailableID(dir, name, folder string) string {
	for i := 2; ; i++ {
		id := fmt.Sprintf("%s-%d.yml", name, i)
		if _, err := os.Stat(filepath.Join(dir, id)); err != nil {
			if folder != "" {
				return folder + "/" + id
			}
			return id
		}
	}
}

func (a *app) addCollection(dir string) {
	c, err := loadCollection(dir)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	for _, existing := range a.collections {
		if existing.Dir == c.Dir {
			a.setStatus("这个集合已经打开", true)
			return
		}
	}
	a.collections = append(a.collections, c)
	if len(c.EnvOrder) > 0 {
		a.envNames[c.Name] = c.EnvOrder[0]
	}
	a.newColOpen = false
	a.setStatus("已打开集合 "+c.Name, false)
}

func (a *app) toggleMock() {
	if a.mockOn {
		if a.mock != nil {
			_ = a.mock.Close()
		}
		a.mockOn = false
		a.setStatus("本地 Mock 服务已停止", false)
		return
	}
	a.mock = newMockServer(mockAddr)
	if err := a.mock.Start(); err != nil {
		a.mockErr = err.Error()
		a.setStatus("Mock 启动失败："+err.Error(), true)
		return
	}
	a.mockErr = ""
	a.mockOn = true
	a.setStatus("本地 Mock 服务已启动："+mockAddr, false)
}

func (a *app) view(c *ui.Context) {
	t := c.Theme()
	// Send is Ctrl/Cmd+Enter, as in the desktop client.
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyEnter) {
		a.send()
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) {
		a.saveActive()
	}
	ui.Column(c).Fill().Children(func() {
		a.toolbar(c)
		ui.Row(c).Fill().MinHeight(0).Children(func() {
			a.tree(c).Width(248).MaxWidth(248).MinWidth(0).Shrink(0).HeightPercent(100)
			ui.Box(c).Width(1).HeightPercent(100).Background(t.Border)
			// Fill the row's height: without this the row centers its children
			// vertically, leaving a large blank band above the tab bar.
			ui.Column(c).Grow(1).MinWidth(0).HeightPercent(100).Children(func() {
				a.tabBar(c)
				a.workspace(c)
			})
		})
		a.statusBar(c)
	})
	a.dialogs(c)
}

func (a *app) toolbar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Padding(8, 14).Gap(8).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		ui.Text(c, "api-doc-mygo").Bold().FontSize(16)
		ui.Text(c, "· mygo 原生 UI 验证版").FontSize(11).TextColor(t.TextMuted)
		ui.Spacer(c).Grow(1)
		if ui.Button(c, "+ 新建请求").Label("新建请求").Clicked() {
			a.newScratch()
		}
		if ui.Button(c, "+ 新建文档").Label("新建文档").Clicked() {
			a.newDocOpen = true
			a.newDocName = ""
			a.newDocFolder = "" // docs/ by default
		}
		if ui.Button(c, "打开集合").Label("打开集合").Clicked() {
			a.newColOpen = true
			if a.newColDir == "" {
				a.newColDir, _ = os.Getwd()
			}
		}
		hlLabel := "变量高亮：关"
		if a.urlHighlight {
			hlLabel = "变量高亮：开"
		}
		if ui.Button(c, hlLabel).Label("切换变量高亮").Clicked() {
			a.urlHighlight = !a.urlHighlight
		}
		themeLabel := "深色模式"
		if a.themeSource == mygo.ThemeDark {
			themeLabel = "浅色模式"
		}
		if ui.Button(c, themeLabel).Label("切换外观").Clicked() {
			a.toggleTheme()
		}
		envName := "无环境"
		if e := a.currentEnv(); e != nil {
			envName = "环境：" + e.Name
		}
		if ui.Button(c, envName).Label("环境设置").Clicked() {
			a.envOpen = true
		}
		mockLabel := "启动 Mock"
		if a.mockOn {
			mockLabel = "停止 Mock"
		}
		if ui.Button(c, mockLabel).Label(mockLabel).Clicked() {
			a.toggleMock()
		}
		if ui.Button(c, "历史").Label("历史").Clicked() {
			a.historyOpen = true
		}
		// Compact padding: the theme's button padding (Space(3.5) = 14px each
		// side) plus a small Width squeezes a single glyph out entirely.
		if svgIconButton(c, iconHelp, "快捷键").Clicked() {
			a.shortcutsOpen = true
		}
	})
}

func (a *app) tabBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).PaddingY(6).PaddingX(10).Gap(4).AlignItems(ui.Center).MinHeight(40).Children(func() {
		for i, tb := range a.tabs {
			label := tb.title()
			if tb.Dirty || (tb.Md != nil && tb.Md.dirty) {
				label += " ●"
			}
			btn := ui.Button(c.Key(fmt.Sprintf("tab-%d", tb.Seq)), label).Label("标签：" + label)
			if i == a.active {
				btn.Background(t.Surface)
			}
			if btn.Clicked() {
				a.active = i
			}
			if svgIconButton(c.Key(fmt.Sprintf("close-%d", tb.Seq)), iconClose, "关闭 "+label).Clicked() {
				a.closeTab(i)
				return
			}
		}
		ui.Spacer(c).Grow(1)
	})
}

func (a *app) workspace(c *ui.Context) {
	t := c.Theme()
	tb := a.activeTab()
	if tb == nil {
		ui.Column(c).Fill().Center().Gap(8).Children(func() {
			ui.Text(c, "还没有打开的内容").FontSize(18).Bold()
			ui.Text(c, "从左侧集合树点一条请求或文档，或点「新建请求 / 新建文档」。").TextColor(t.TextMuted)
			ui.Text(c, "Ctrl/Cmd+Shift+Enter 发送 · Ctrl/Cmd+S 保存").FontSize(11).TextColor(t.TextMuted)
		})
		return
	}
	if tb.isDoc() {
		// Document tabs use the embedded MD editor across the whole workspace.
		if tb.Md == nil {
			tb.Md = newMDEditor(tb.Doc.Content)
		}
		tb.Md.onSave = a.saveActiveDoc
		ui.Column(c).Fill().MinHeight(0).Children(func() {
			tb.Md.embeddedView(c)
		})
		return
	}
	// A real splitter keeps the ratio in app state: dragging updates
	// panePercent, and minimums stop either pane from collapsing.
	ui.SplitPercent(c, &a.panePercent, func() {
		ui.Column(c).Fill().MinWidth(0).HeightPercent(100).Padding(12, 14).Gap(10).Children(func() {
			a.requestPane(c, tb)
		})
	}, func() {
		ui.Column(c).Fill().MinWidth(0).HeightPercent(100).Padding(12, 14).Children(func() {
			a.responsePane(c, tb)
		})
	}).Fill().MinHeight(0).SplitLimits(ui.SplitLimits{FirstMin: 260, SecondMin: 240})
}

func (a *app) statusBar(c *ui.Context) {
	t := c.Theme()
	col := t.TextMuted
	if a.statusErr {
		col = t.Danger
	}
	ui.Row(c).Padding(5, 14).Gap(12).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		status := a.status
		if status == "" {
			status = "就绪 · Mock 服务" + map[bool]string{true: "运行中", false: "未启动"}[a.mockOn]
		}
		ui.Text(c, status).FontSize(11).TextColor(col).Grow(1).SingleLine()
		if a.mockErr != "" {
			ui.Text(c, a.mockErr).FontSize(11).TextColor(t.Danger).MaxLines(1)
		}
		if e := a.currentEnv(); e != nil {
			ui.Textf(c, "%d 个变量", len(e.Vars)).FontSize(11).TextColor(t.TextMuted)
		}
	})
}

func (a *app) shutdown() {
	if a.mock != nil {
		_ = a.mock.Close()
	}
}
