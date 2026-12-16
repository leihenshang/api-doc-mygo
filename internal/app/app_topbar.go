package app

// 合并顶栏：品牌块、集合/环境/搜索胶囊、主题与缩放。

import (
	"path/filepath"
	"runtime"

	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/iconbutton"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) toolbar(c *ui.Context) {
	t := c.Theme()
	bar := c.TitleBar()
	// The desktop's window buttons take bar.Height of the view's own units, so
	// the row takes the same: a row of appToolbarHeight DIPs centers its
	// content a couple of DIP below theirs, which reads as the buttons sitting
	// high. Without a title bar (the default window style) nothing is reserved
	// and the row keeps its own height.
	barH := appToolbarHeight
	if bar.Height > 0 {
		barH = bar.Height
	}
	row := ui.Row(c).Height(barH).
		Padding(0, 6+bar.Right, 0, bar.Left).
		Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).
		Background(t.Background)
	row.DragWindow()
	row.Children(func() {
		a.brandBlock(c)
		a.collectionChip(c)
		a.envChip(c)
		a.searchChip(c)
		ui.Spacer(c).Grow(1)
		// The gear sits ahead of the view toggles so the right end of the bar
		// reads 设置 → 分栏 → 主题, with the app-level action before the toggles.
		if a.topbarIcon(c, iconbutton.Gear, T("设置"), T("设置")).Clicked() {
			a.openSettings()
		}
		if a.topbarIcon(c, iconSplit, T("分栏"), T("切换请求/响应分栏方向")).Clicked() {
			a.toggleSplit()
		}
		a.themeButton(c)
	})
}

// brandBlock is the window's own name: the mark the task bar shows, the name a
// step larger than the rest of the bar (16 against the 12.5 body), and the
// version in a chip so it reads as a stamp rather than as part of the title.
// It was 20, which out-weighed every chip and field next to it.
func (a *app) brandBlock(c *ui.Context) {
	t := c.Theme()
	brandWidth := appActivityWidth + a.sidebarWidth - 8
	// The brand row sits above both the rail and the tree; keeping its old
	// minimum leaves the collection/environment chips their full labels even
	// after the tree is narrowed.
	if brandWidth < 120 {
		brandWidth = 120
	}
	ui.Row(c).Width(brandWidth).PaddingStart(13).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		if appIcon != nil {
			ui.Image(c, appIcon).Size(20, 20).Shrink(0)
		} else {
			ui.Icon(c, iconBrand).FontSize(15).TextColor(t.Accent).Shrink(0)
		}
		ui.Text(c, appBrand).FontSize(16).FontWeight(600).SingleLine()
		// At a narrow tree the version chip would squeeze the name into an
		// ellipsis; drop the chip rather than the product name.
		if brandWidth >= 236 {
			ui.Row(c).Padding(1, 5).Radius(4).Background(t.Surface).Shrink(0).Children(func() {
				ui.Text(c, appVersion).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
			})
		} else if channel.IsDev() {
			// The default 190 tree leaves no room for the chip, but a dev run
			// must still show which channel it is.
			ui.Text(c, appVersion).FontSize(10).TextColor(t.Accent).SingleLine().Shrink(0)
		}
		ui.Spacer(c).Grow(1)
	})
}

// chipBase is the bordered control shared by the collection, environment and
// search chips. It takes appTopbarChipHeight rather than appControlHeight: this
// is chrome in the bar, not a form control in a dialog, and at the full control
// height the chips overweighed the 12.5 DIP labels beside them.
func (a *app) chipBase(c *ui.Context, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Height(appTopbarChipHeight).Padding(0, 8).Radius(appControlRadius).Gap(6).
		Border(1, t.Border).Background(t.Surface).Shrink(1)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	return b
}

func (a *app) collectionChip(c *ui.Context) {
	t := c.Theme()
	name := T("打开集合")
	if col := a.currentCollection(); col != nil {
		name = col.Name
	}
	b := a.chipBase(c, T("切换集合")).Shrink(0)
	b.Children(func() {
		ui.Icon(c, iconLayers).FontSize(13).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, name).FontSize(12.5).SingleLine().Tooltip(name).MaxWidth(150)
		ui.Icon(c, iconChevron).FontSize(10).TextColor(t.TextMuted).Rotate(90).Shrink(0)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		for i, col := range a.collections {
			// Checked, not a "● " prefix: the prefix drew a heavy dot inside the
			// label and became part of its accessible name. The framework's radio
			// mark is a solid dot too; the 1.5 DIP check stroke is the light one.
			if m.Item(col.Name).Checked(i == a.activeCol).Chosen() {
				a.setActiveCollection(i)
			}
		}
		m.Separator()
		for _, dir := range a.prefs.RecentCollections {
			if len(a.collections) >= 8 {
				break
			}
			seen := false
			for _, col := range a.collections {
				if col.Dir == dir {
					seen = true
					break
				}
			}
			if seen {
				continue
			}
			if m.Item(T("最近：") + filepath.Base(dir)).Chosen() {
				a.addCollection(dir)
			}
		}
		// One entry, one action: the picker picks and opens in a single step.
		// "新建集合…" used to open the same directory dialog as "打开集合…", so
		// two menu items did the same thing.
		if m.Item(T("打开集合…")).Chosen() {
			a.chooseCollectionDir(c)
		}
		if m.Item(T("关闭当前集合")).Disabled(len(a.collections) <= 1).Chosen() {
			if col := a.currentCollection(); col != nil {
				a.askCloseCollection(col)
			}
		}
	})
}

func (a *app) envChip(c *ui.Context) {
	t := c.Theme()
	name := T("无环境")
	if e := a.currentEnv(); e != nil {
		name = e.Name
	}
	b := a.chipBase(c, T("环境设置")).Shrink(0)
	b.Children(func() {
		ui.Icon(c, iconGlobe).FontSize(13).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, name).FontSize(12.5).SingleLine().Tooltip(name).MaxWidth(120)
		ui.Icon(c, iconChevron).FontSize(10).TextColor(t.TextMuted).Rotate(90).Shrink(0)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		col := a.currentCollection()
		if col == nil {
			m.Item(T("没有打开的集合")).Disabled(true)
			return
		}
		if len(col.EnvOrder) == 0 {
			m.Item(T("没有环境")).Disabled(true)
		}
		for _, env := range col.EnvOrder {
			if m.Item(env).Checked(a.envNames[envKey(col)] == env).Chosen() {
				a.envNames[envKey(col)] = env
				a.remember()
			}
		}
		m.Separator()
		if m.Item(T("管理环境…")).Chosen() {
			a.envOpen = true
		}
	})
}

// searchChip mirrors chipBase's height: the search field is the third control in
// the same row and must not be a head taller than the two chips flanking it.
func (a *app) searchChip(c *ui.Context) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(T("打开命令面板")).Width(480).MinWidth(160).Height(appTopbarChipHeight).
		Padding(0, 7).Radius(6).Gap(6).
		Border(1, t.Border).Background(t.Surface).Shrink(1)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, iconSearch).FontSize(13).TextColor(t.TextMuted).Shrink(0)
		ui.Text(c, T("搜索已打开集合的请求、文档与命令")).FontSize(12.5).TextColor(t.TextMuted).SingleLine().Grow(1)
		kbdChip(c, modKey())
		kbdChip(c, "K")
	})
	if b.Clicked() {
		a.openPalette()
	}
}

func modKey() string {
	if runtime.GOOS == "darwin" {
		return "Cmd"
	}
	return "Ctrl"
}

func kbdChip(c *ui.Context, s string) {
	t := c.Theme()
	ui.Text(c, s).FontSize(10).Font("monospace").TextColor(t.TextMuted).
		Padding(0, 4).Border(1, t.Border).Radius(4).Background(t.Background).Shrink(0)
}

func (a *app) topbarIcon(c *ui.Context, icon *ui.SVG, label, tip string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Width(30).Height(30).Padding(2).Radius(6).Shrink(0).Tooltip(tip)
	switch {
	case b.Pressed():
		b.Background(t.SurfacePressed)
	case b.Hovered():
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(14).TextColor(t.TextMuted)
	})
	return b
}

func (a *app) themeButton(c *ui.Context) {
	label, icon := T("深色模式"), iconMoon
	if a.themeSource == mygo.ThemeDark {
		label, icon = "浅色模式", iconSun
	}
	if a.topbarIcon(c, icon, label, label).Clicked() {
		a.toggleTheme()
	}
}

// Zoom options offered by the settings dialog. mygo clamps SetZoom to
// 0.25–5, so everything here is safely inside its range.
var zoomLabels = []string{"80%", "90%", "100%", "110%", "125%", "150%", "175%", "200%"}

var zoomValues = []float32{0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2}

func zoomLabel(z float32) string {
	best, bestDiff := 0, float32(1<<30)
	for i, v := range zoomValues {
		d := v - z
		if d < 0 {
			d = -d
		}
		if d < bestDiff {
			best, bestDiff = i, d
		}
	}
	return zoomLabels[best]
}

func zoomValue(label string) float32 {
	for i, l := range zoomLabels {
		if l == label {
			return zoomValues[i]
		}
	}
	return 1
}

func themeIndex(s mygo.ThemeSource) int {
	switch s {
	case mygo.ThemeLight:
		return 1
	case mygo.ThemeDark:
		return 2
	}
	return 0
}

func (a *app) applyThemeIndex(i int) {
	switch i {
	case 1:
		a.themeSource = mygo.ThemeLight
	case 2:
		a.themeSource = mygo.ThemeDark
	default:
		a.themeSource = mygo.ThemeSystem
	}
	setThemeSource(a.themeSource)
	a.remember()
}
