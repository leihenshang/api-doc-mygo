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

// appBrandNarrowWidth is the mark and its inset when the window is too narrow
// for the brand block to match the sidebar.
const appBrandNarrowWidth float32 = 44

// appBrandHideWidth is where even the mark is dropped: at a large UI zoom on
// the minimum window the row's chips, search field and window buttons alone
// fill the bar, and keeping the mark would push 关闭窗口 past the edge. 637 is
// where the fixed bar still leaves the normal chip labels their 56+24 room
// once the 44-DIP mark and its gap return, so widening the window never makes
// the default names shrink before growing again.
const appBrandHideWidth float32 = 637

func (a *app) toolbar() {
	c := ui.Current()
	bar := c.TitleBar().Peek()
	// The desktop's window buttons take bar.Height of the view's own units, so
	// the row takes the same: a row of appToolbarHeight DIPs centers its
	// content a couple of DIP below theirs, which reads as the buttons sitting
	// high. Without a title bar (the default window style) nothing is reserved
	// and the row keeps its own height.
	barH := appToolbarHeight
	if bar.Height > 0 {
		barH = bar.Height
	}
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
		if a.titlebarMode != "default" {
			a.windowButtons()
		}
	})
}

// brandBlock is the window's own name: the mark the task bar shows, the name a
// step larger than the rest of the bar (16 against the 12.5 body), and the
// version in a chip so it reads as a stamp rather than as part of the title.
// It was 20, which out-weighed every chip and field next to it.
func (a *app) brandBlock() {
	size := ui.Current().Size()
	sidebar := a.sidebarWidthSignal()
	// The sidebar-wide brand block leaves the chips, the search field and the
	// window buttons no room at the 800 DIP minimum window, or when the tree
	// is dragged wide enough that the block would take a third of the bar. It
	// follows the window and the sidebar as signals, so resizing the window or
	// dragging the tree switches the bar without reopening it.
	narrow := func() bool {
		w := size.Get().Width
		bw := appActivityWidth + sidebar.Get() - 8
		if bw < 120 {
			bw = 120
		}
		return w > 0 && (w < 900 || bw > w/3)
	}
	brandWidth := func() float32 {
		bw := appActivityWidth + sidebar.Get() - 8
		if bw < 120 {
			bw = 120
		}
		if narrow() {
			return appBrandNarrowWidth
		}
		return bw
	}
	ui.Show(func() bool {
		w := size.Get().Width
		return w <= 0 || w >= appBrandHideWidth
	}, func() {
		ui.Row().Style(style.Width(brandWidth), style.PaddingStart(13), style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			if appIcon != nil {
				ui.Image(appIcon).Style(style.Width(20), style.Height(20), style.NoShrink(true))
			} else {
				ui.Icon(iconBrand).Style(style.FontSize(15), style.TextColor(style.Palette.Accent), style.NoShrink(true))
			}
			// The narrow bar drops the product name: the mark alone already
			// identifies the window, and the name is what pushed the buttons out.
			ui.Show(func() bool { return !narrow() }, func() {
				ui.Text(appBrand).Style(style.FontSize(16), style.FontWeight(600), style.SingleLine(true))
				// At a narrow tree the version chip would squeeze the name into an
				// ellipsis; drop the chip rather than the product name.
				ui.Show(func() bool { return brandWidth() >= 236 }, func() {
					ui.Row().Style(style.Padding(1, 5), style.Radius(4), style.Background(style.Palette.Surface), style.NoShrink(true)).Children(func() {
						ui.Text(appVersion).Style(style.FontSize(10.5), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
					})
				}, func() {
					if channel.IsDev() {
						// The default 190 tree leaves no room for the chip, but a
						// dev run must still show which channel it is.
						ui.Text(appVersion).Style(style.FontSize(10), style.TextColor(style.Palette.Accent), style.SingleLine(true), style.NoShrink(true))
					}
				})
			})
			ui.Spacer().Style(style.Grow(1))
		})
	})
}

// topbarChipTextMax is the widest each chip's name may be so the bar fits:
// the chips keep their icons and chevrons, the search field keeps its 110 DIP
// minimum and the window buttons stay on screen. A long collection or
// environment name gives way instead of pushing the buttons out; with normal
// names the 150/120 design caps apply unchanged.
func (a *app) topbarChipTextMax() (collection, environment float32) {
	c := ui.Current()
	w := c.Size().Get().Width
	if w <= 0 {
		return 150, 120
	}
	bar := c.TitleBar().Peek()
	pad := 12 + bar.Left + bar.Right
	brand := float32(0)
	bw := appActivityWidth + a.sidebarWidthSignal().Get() - 8
	if bw < 120 {
		bw = 120
	}
	if w >= appBrandHideWidth {
		if w < 900 || bw > w/3 {
			brand = appBrandNarrowWidth
		} else {
			brand = bw
		}
	}
	children := float32(11)
	if brand > 0 {
		children++
	}
	icons := float32(90) + 2 + 90 // 设置/分栏/主题 + window spacer + three window buttons
	if a.titlebarMode == "default" {
		icons = 90
	}
	const chipOverhead = 57 + 56 // padding, border, icons and gaps of both chips
	fixed := pad + (children-1)*8 + brand + icons + 110 + chipOverhead + 8
	room := w - fixed
	if room < 20 {
		room = 20
	}
	// The normal names (示例集合 / dev) need about 50 and 22 layout DIP. Below
	// that, both labels share the room; above it the extra goes to whichever
	// long name is there until the 150/120 design caps, so a long collection
	// and a long environment both keep as much as the bar can spare.
	const baseCollection, baseEnvironment float32 = 56, 24
	collection, environment = 150, 120
	if room < baseCollection+baseEnvironment {
		collection = room * baseCollection / (baseCollection + baseEnvironment)
		environment = room - collection
		if collection < 8 {
			collection = 8
		}
		if environment < 8 {
			environment = 8
		}
	} else {
		extra := room - (baseCollection + baseEnvironment)
		collection = min(collection, baseCollection+extra*0.5)
		environment = min(environment, baseEnvironment+extra*0.5)
		if collection+environment > room {
			environment = room - collection
		}
	}
	return collection, environment
}

// chipBase is the bordered control shared by the collection, environment and
// search chips. It takes appTopbarChipHeight rather than appControlHeight: this
// is chrome in the bar, not a form control in a dialog, and at the full control
// height the chips overweighed the 12.5 DIP labels beside them.
func (a *app) chipBase(label string) ui.Element {
	b := ui.ButtonBase().Label(label).Style(style.Height(appTopbarChipHeight), style.Padding(0, 8), style.Radius(appControlRadius), style.Gap(6), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Background(style.Palette.
		Surface), style.Shrink(1))
	b.Style(style.Pressed(style.Background(style.Palette.SurfacePressed)), style.Hover(style.Background(style.Palette.SurfaceHover)))
	return b
}

func (a *app) collectionChip() {
	name := func() string {
		if col := a.currentCollection(); col != nil {
			return col.Name
		}
		return T("打开集合")
	}
	b := a.chipBase(T("切换集合")).Style(style.NoShrink(true))
	b.Children(func() {
		ui.Icon(iconLayers).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		ui.Text(func() string { return name() }).Style(style.FontSize(12.5), style.SingleLine(true), style.MaxWidth(func() float32 { m, _ := a.topbarChipTextMax(); return m })).Tooltip(func() string { return name() })
		ui.Icon(iconChevron).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted), style.NoShrink(true)).Style(style.Rotate(90))
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		for i, col := range a.collections {
			// The active root takes an accent dot in the same icon column as the
			// actions below. Checked() would add a 12 DIP mark gutter to every
			// row, misaligning the "√" with the other icons and widening the
			// blank space on the left.
			it := m.Item(col.Name).OnClick(func() {
				a.setActiveCollection(i)
			})
			if i == a.activeCol {
				it.Icon(menuIcon(iconDot)).IconColor(style.Palette.Accent)
			}
		}
		var recent []string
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
			if !seen {
				recent = append(recent, dir)
			}
		}
		m.Separator()
		for _, dir := range recent {
			m.Item(T("最近：") + filepath.Base(dir)).OnClick(func() {
				a.addCollection(dir)
			})
		}
		if len(recent) > 0 {
			m.Separator()
		}
		// One entry, one action: the picker picks and opens in a single step.
		// "新建集合…" used to open the same directory dialog as "打开集合…", so
		// two menu items did the same thing.
		m.Item(T("打开集合…")).Icon(menuIcon(iconFolder)).OnClick(func() {
			a.chooseCollectionDir()
		})
		m.Item(T("关闭当前集合")).Icon(menuIcon(iconClose)).Disabled(len(a.collections) <= 1).OnClick(func() {
			if col := a.currentCollection(); col != nil {
				a.askCloseCollection(col)
			}
		})
		m.Item(T("清除最近打开")).Icon(menuIcon(iconTrash)).Disabled(len(recent) == 0).OnClick(func() {
			a.prefs.RecentCollections = nil
			a.saveSettings()
			a.setStatus(T("已清除最近打开"), false)
		})
	})
}

func (a *app) envChip() {
	// The chip's name follows the environment selection of the active
	// collection through its signal, so picking another environment from the
	// chip or the manager redraws the label without rebuilding the whole bar.
	col := a.currentCollection()
	label := func() string {
		if col == nil {
			return T("无环境")
		}
		// Reading the signal (rather than the map) subscribes the text to the
		// selection: picking another environment updates the label in place.
		key := envKey(col)
		a.envSelSignal(key).Get()
		if e := a.currentEnv(); e != nil {
			return e.Name
		}
		return T("无环境")
	}
	b := a.chipBase(T("环境设置")).Style(style.NoShrink(true))
	b.Children(func() {
		ui.Icon(iconGlobe).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		ui.Text(func() string { return label() }).Style(style.FontSize(12.5), style.SingleLine(true), style.MaxWidth(func() float32 { _, m := a.topbarChipTextMax(); return m })).Tooltip(func() string { return label() })
		ui.Icon(iconChevron).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted), style.NoShrink(true)).Style(style.Rotate(90))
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
			// Same accent dot as the collection chip, and for the same reason:
			// Checked() would add a separate mark gutter to every row.
			it := m.Item(env).OnClick(func() {
				a.setEnvSelected(col, env)
				a.remember()
				a.bumpWorkspace()
			})
			if a.envNames[envKey(col)] == env {
				it.Icon(menuIcon(iconDot)).IconColor(style.Palette.Accent)
			}
		}
		m.Separator()
		m.Item(T("管理环境…")).OnClick(func() {
			a.envOpen.Set(true)
		})
	})
}

// searchChip mirrors chipBase's height: the search field is the third control in
// the same row and must not be a head taller than the two chips flanking it.
func (a *app) searchChip() {
	// MinWidth leaves the chips and window buttons their room on a narrow
	// window; the search field gives width up first.
	b := ui.ButtonBase().Label(T("打开命令面板")).Style(style.Width(480), style.MinWidth(110), style.Height(appTopbarChipHeight), style.Padding(0, 7), style.Radius(6), style.Gap(6), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Background(style.Palette.
		Surface), style.Shrink(1))
	b.Style(style.Pressed(style.Background(style.Palette.SurfacePressed)), style.Hover(style.Background(style.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(iconSearch).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		ui.Text(T("搜索已打开集合的请求、文档与命令")).Style(style.FontSize(12.5), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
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
	b.Style(style.Pressed(style.Background(style.Palette.SurfacePressed)), style.Hover(style.Background(style.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(icon).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
	})
	return b
}

// windowButtons draws the minimize, maximize and close controls itself, as
// the window hides the system's (HideWindowButtons): they share topbarIcon's
// size, hover state and line icons so they line up with the gear, split and
// theme toggles to their left. Each platform's window manager handles the
// result through mygo's Window methods.
func (a *app) windowButtons() {
	ui.Spacer().Style(style.Width(2), style.NoShrink(true))
	a.topbarIcon(iconWinMinimize, T("最小化窗口"), T("最小化")).OnClick(func() {
		if w := mygo.CurrentWindow(); w != nil {
			w.Minimize()
		}
	})
	ui.DynamicOn(a.winMaximized.Get, func(maximized bool) {
		icon, label, tip := iconWinMaximize, T("最大化窗口"), T("最大化")
		if maximized {
			icon, label, tip = iconWinRestore, T("还原窗口"), T("还原")
		}
		b := a.topbarIcon(icon, label, tip)
		// Lets Windows 11 show the snap layouts over the button.
		b.MaximizeButton()
		b.OnClick(func() {
			if w := mygo.CurrentWindow(); w != nil {
				w.ToggleMaximize()
			}
		})
	})
	a.topbarIcon(iconWinClose, T("关闭窗口"), T("关闭")).OnClick(func() {
		if w := mygo.CurrentWindow(); w != nil {
			w.Close()
		}
	})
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
	// The settings dialog's appearance picker holds the form's signal.
	a.form.theme.Set(i)
	a.remember()
}
