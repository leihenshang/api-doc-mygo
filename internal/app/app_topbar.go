package app

// 合并顶栏：品牌块、集合/环境/搜索胶囊、主题与缩放。

import (
	"path/filepath"
	"runtime"

	"api-doc-mygo/internal/channel"
	"api-doc-mygo/internal/iconbutton"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) toolbar() {
	c := ui.Current()
	_ = c
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	bar := c.TitleBar().Get()
	// The desktop's window buttons take bar.Height of the view's own units, so
	// the row takes the same: a row of appToolbarHeight DIPs centers its
	// content a couple of DIP below theirs, which reads as the buttons sitting
	// high. Without a title bar (the default window style) nothing is reserved
	// and the row keeps its own height.
	barH := appToolbarHeight
	if bar.Height > 0 {
		barH = bar.Height
	}
	// TODO(mygo 1.0): .Padding(6 + bar.Right) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(style.Height(barH), style.Padding(0, 6+bar.Right, 0, bar.Left), style.Gap(8), style.Align(style.Center), style.BorderColor(style.Palette.
		Border), style.Background(style.Palette.
		Background), style.BorderWidth(0, 0, 1, 0))
	row.DragWindow()
	row.Children(func() {
		a.brandBlock()
		a.collectionChip()
		a.envChip()
		a.searchChip()
		ui.Spacer().Style(style.Grow(1))
		// The gear sits ahead of the view toggles so the right end of the bar
		// reads 设置 → 分栏 → 主题, with the app-level action before the toggles.
		a.topbarIcon(iconbutton.Gear, T("设置"), T("设置")).OnClick(func() {
			a.openSettings()
		})
		a.topbarIcon(iconSplit, T("分栏"), T("切换请求/响应分栏方向")).OnClick(func() {
			a.toggleSplit()
		})
		a.themeButton()
	})
}

// brandBlock is the window's own name: the mark the task bar shows, the name a
// step larger than the rest of the bar (16 against the 12.5 body), and the
// version in a chip so it reads as a stamp rather than as part of the title.
// It was 20, which out-weighed every chip and field next to it.
func (a *app) brandBlock() {
	brandWidth := appActivityWidth + a.sidebarWidth - 8
	// The brand row sits above both the rail and the tree; keeping its old
	// minimum leaves the collection/environment chips their full labels even
	// after the tree is narrowed.
	if brandWidth < 120 {
		brandWidth = 120
	}
	// TODO(mygo 1.0): .Width(brandWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(brandWidth), style.PaddingStart(13), style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if appIcon != nil {
			ui.Image(appIcon).Style(style.Width(20), style.Height(20), style.NoShrink(true))
		} else {
			ui.Icon(iconBrand).Style(style.FontSize(15), style.TextColor(style.Palette.Accent), style.NoShrink(true))
		}
		ui.Text(appBrand).Style(style.FontSize(16), style.FontWeight(600), style.SingleLine(true))
		// At a narrow tree the version chip would squeeze the name into an
		// ellipsis; drop the chip rather than the product name.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if brandWidth >= 236 {
			ui.Row().Style(style.Padding(1, 5), style.Radius(4), style.Background(style.Palette.Surface), style.NoShrink(true)).Children(func() {
				ui.Text(appVersion).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			})
		} else if channel.IsDev() {
			// The default 190 tree leaves no room for the chip, but a dev run
			// must still show which channel it is.
			ui.Text(appVersion).Style(style.FontSize(10), style.TextColor(style.Palette.Accent), style.SingleLine(true), style.NoShrink(true))
		}
		ui.Spacer().Style(style.Grow(1))
	})
}

// chipBase is the bordered control shared by the collection, environment and
// search chips. It takes appTopbarChipHeight rather than appControlHeight: this
// is chrome in the bar, not a form control in a dialog, and at the full control
// height the chips overweighed the 12.5 DIP labels beside them.
func (a *app) chipBase(label string) ui.Element {
	b := ui.ButtonBase().Label(label).Style(style.Height(appTopbarChipHeight), style.Padding(0, 8), style.Radius(appControlRadius), style.Gap(6), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Background(style.Palette.
		Surface), style.Shrink(1))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	b.Style(style.Pressed(style.Background(style.Palette.SurfacePressed)), style.Hover(style.Background(style.Palette.SurfaceHover)))
	return b
}

func (a *app) collectionChip() {
	name := T("打开集合")
	if col := a.currentCollection(); col != nil {
		name = col.Name
	}
	b := a.chipBase(T("切换集合")).Style(style.NoShrink(true))
	b.Children(func() {
		ui.Icon(iconLayers).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		ui.Text(name).Style(style.FontSize(12.5), style.SingleLine(true), style.MaxWidth(150)).Tooltip(name)
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ui.Icon(iconChevron).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.NoShrink(true)).Style(style.Rotate(90))
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		for i, col := range a.collections {
			// Checked, not a "● " prefix: the prefix drew a heavy dot inside the
			// label and became part of its accessible name. The framework's radio
			// mark is a solid dot too; the 1.5 DIP check stroke is the light one.
			m.Item(col.Name).Checked(i == a.activeCol).OnClick(func() {
				a.setActiveCollection(i)
			})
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
			m.Item(T("最近：") + filepath.Base(dir)).OnClick(func() {
				a.addCollection(dir)
			})
		}
		// One entry, one action: the picker picks and opens in a single step.
		// "新建集合…" used to open the same directory dialog as "打开集合…", so
		// two menu items did the same thing.
		m.Item(T("打开集合…")).OnClick(func() {
			a.chooseCollectionDir()
		})
		m.Item(T("关闭当前集合")).Disabled(len(a.collections) <= 1).OnClick(func() {
			if col := a.currentCollection(); col != nil {
				a.askCloseCollection(col)
			}
		})
	})
}

func (a *app) envChip() {
	name := T("无环境")
	if e := a.currentEnv(); e != nil {
		name = e.Name
	}
	b := a.chipBase(T("环境设置")).Style(style.NoShrink(true))
	b.Children(func() {
		ui.Icon(iconGlobe).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		ui.Text(name).Style(style.FontSize(12.5), style.SingleLine(true), style.MaxWidth(120)).Tooltip(name)
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ui.Icon(iconChevron).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.NoShrink(true)).Style(style.Rotate(90))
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
			// TODO(mygo 1.0): this handler changes a.envNames[envKey(col)], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(env).Checked(a.envNames[envKey(col)] == env).OnClick(func() {
				a.envNames[envKey(col)] = env
				a.remember()
			})
		}
		m.Separator()
		// TODO(mygo 1.0): this handler changes a.envOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(T("管理环境…")).OnClick(func() {
			a.envOpen = true
		})
	})
}

// searchChip mirrors chipBase's height: the search field is the third control in
// the same row and must not be a head taller than the two chips flanking it.
func (a *app) searchChip() {
	b := ui.ButtonBase().Label(T("打开命令面板")).Style(style.Width(480), style.MinWidth(160), style.Height(appTopbarChipHeight), style.Padding(0, 7), style.Radius(6), style.Gap(6), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Background(style.Palette.
		Surface), style.Shrink(1))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	b.Style(style.Pressed(style.Background(style.Palette.SurfacePressed)), style.Hover(style.Background(style.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(iconSearch).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		ui.Text(T("搜索已打开集合的请求、文档与命令")).Style(style.FontSize(12.5), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Grow(1))
		kbdChip(modKey())
		kbdChip("K")
	})
	b.OnClick(func() {
		a.openPalette()
	})
}

func modKey() string {
	if runtime.GOOS == "darwin" {
		return "Cmd"
	}
	return "Ctrl"
}

func kbdChip(s string) {
	ui.Text(s).Style(style.FontSize(10), style.Font("monospace"), style.TextColor(style.Palette.TextMuted), style.Padding(0, 4), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Radius(4), style.Background(style.Palette.
		Background), style.NoShrink(true))
}

func (a *app) topbarIcon(icon *ui.SVG, label, tip string) ui.Element {
	b := ui.ButtonBase().Label(label).Style(style.Width(30), style.Height(30), style.Padding(2), style.Radius(6), style.NoShrink(true)).Tooltip(tip)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	b.Style(style.Pressed(style.Background(style.Palette.SurfacePressed)), style.Hover(style.Background(style.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(icon).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
	})
	return b
}

func (a *app) themeButton() {
	label, icon := T("深色模式"), iconMoon
	if a.themeSource == mygo.ThemeDark {
		label, icon = "浅色模式", iconSun
	}
	a.topbarIcon(icon, label, label).OnClick(func() {
		a.toggleTheme()
	})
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
