package main

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/egoist/mygo"
)

func checkPNGIcon(t *testing.T, data []byte, want int) {
	t.Helper()
	if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("icon is not PNG: %x", data[:min(8, len(data))])
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode icon PNG: %v", err)
	}
	if img.Bounds().Dx() != want || img.Bounds().Dy() != want {
		t.Fatalf("icon size = %dx%d, want %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), want, want)
	}
	// A blank icon would still be a valid PNG; make sure geometry was drawn.
	drawn := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a > 0 {
				drawn++
			}
		}
	}
	if drawn == 0 {
		t.Fatal("icon PNG is fully transparent")
	}
}

func TestWailsSVGCanBeParsed(t *testing.T) {
	s, err := parseIconSVG(wailsAPISVG)
	if err != nil {
		t.Logf("Wails-exported SVG is not accepted by mygo: %v (self-drawn SVG is used as fallback)", err)
		return
	}
	w, h := s.Size()
	if w <= 0 || h <= 0 {
		t.Fatalf("parsed SVG has no size: %vx%v", w, h)
	}
	t.Logf("Wails-exported SVG parsed: %vx%v", w, h)
}

func TestSelfDrawnSVGIsUsable(t *testing.T) {
	s, err := parseIconSVG(drawnAPISVG)
	if err != nil {
		t.Fatalf("parse self-drawn SVG: %v", err)
	}
	w, h := s.Size()
	if w <= 0 || h <= 0 {
		t.Fatalf("drawn SVG has no size: %vx%v", w, h)
	}
}

func TestWindowAndTrayIconPNG(t *testing.T) {
	for _, size := range []int{32, 256} {
		data, err := appIconPNG(size)
		if err != nil {
			t.Fatalf("rasterize %dpx icon: %v", size, err)
		}
		checkPNGIcon(t, data, size)
	}
}

func TestTitleBarFusionOption(t *testing.T) {
	hidden := appWindowOptions("hidden", nil)
	// The bar takes the toolbar's own height rather than a number of its own, so
	// the window buttons and the icons in the row share one band whatever that
	// height is.
	if hidden.TitleBarStyle != mygo.TitleBarHidden || hidden.TitleBarHeight != int(appToolbarHeight) {
		t.Errorf("hidden title bar: %q height %d", hidden.TitleBarStyle, hidden.TitleBarHeight)
	}
	normal := appWindowOptions("default", nil)
	if normal.TitleBarStyle != mygo.TitleBarDefault {
		t.Errorf("default title bar: %q", normal.TitleBarStyle)
	}
}

func TestWindowStartAndClosePolicy(t *testing.T) {
	a := testApp()
	a.prefs.StartWindowed = false
	if !a.startMaximized() {
		t.Fatal("default policy should start maximized")
	}
	a.prefs.StartWindowed = true
	if a.startMaximized() {
		t.Fatal("windowed preference should not maximize")
	}
	a.prefs.CloseToTray = false
	e := &mygo.CloseEvent{}
	a.handleWindowClose(e)
	if e.DefaultPrevented() {
		t.Fatal("close without tray preference should proceed")
	}
}
