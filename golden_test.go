package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Screenshot baselines for the two first screens. They catch layout drift the
// text-based tester cannot see (spacing, clipping, theme colors), and are
// regenerated with UPDATE_GOLDEN=1 go test -run TestGoldenScreens.
//
// Comparison allows a small share of differing pixels: font hinting differs
// between machines, but a moved panel or a lost border changes thousands.
const goldenTolerance = 0.02 // 2% of pixels may differ

func TestGoldenScreens(t *testing.T) {
	if testing.Short() {
		t.Skip("screenshot baseline skipped in -short")
	}
	cases := []struct {
		name string
		dark bool
	}{
		{name: "startup-light"},
		{name: "startup-dark", dark: true},
	}
	update := os.Getenv("UPDATE_GOLDEN") != ""
	dir := filepath.Join("testdata", "golden")
	if update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			a := testApp()
			tt := ui.NewTesterWith(a.view, 1120, 760, ui.TesterOptions{Dark: tc.dark})
			img := tt.Image()
			if img == nil {
				t.Fatal("no frame drawn")
			}
			path := filepath.Join(dir, tc.name+".png")
			if update {
				if err := writePNG(path, img); err != nil {
					t.Fatal(err)
				}
				t.Logf("updated %s", path)
				return
			}
			want, err := readPNG(path)
			if err != nil {
				t.Fatalf("baseline missing (%v); run UPDATE_GOLDEN=1 go test -run TestGoldenScreens", err)
			}
			if err := comparePNG(want, img, goldenTolerance); err != nil {
				t.Errorf("%s: %v", tc.name, err)
			}
		})
	}
}

func writePNG(path string, img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func readPNG(path string) (image.Image, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(b))
}

// comparePNG reports an error when more than tolerance of the pixels differ
// visibly, and names the first differing pixel to make the diff findable.
func comparePNG(want, got image.Image, tolerance float64) error {
	wb, gb := want.Bounds(), got.Bounds()
	if wb.Dx() != gb.Dx() || wb.Dy() != gb.Dy() {
		return fmt.Errorf("size %dx%d, want %dx%d", gb.Dx(), gb.Dy(), wb.Dx(), wb.Dy())
	}
	total := wb.Dx() * wb.Dy()
	diff := 0
	firstX, firstY := -1, -1
	for y := 0; y < wb.Dy(); y++ {
		for x := 0; x < wb.Dx(); x++ {
			wr, wg, wb2, wa := want.At(wb.Min.X+x, wb.Min.Y+y).RGBA()
			gr, gg, gbv, ga := got.At(gb.Min.X+x, gb.Min.Y+y).RGBA()
			if !near(wr, gr) || !near(wg, gg) || !near(wb2, gbv) || !near(wa, ga) {
				diff++
				if firstX < 0 {
					firstX, firstY = x, y
				}
			}
		}
	}
	if total == 0 {
		return nil
	}
	ratio := float64(diff) / float64(total)
	if ratio > tolerance {
		return fmt.Errorf("%.2f%% of pixels differ (first at %d,%d), tolerance %.2f%%",
			ratio*100, firstX, firstY, tolerance*100)
	}
	return nil
}

// near compares two 16-bit channels; a 4/255 step absorbs rounding in the
// rasterizer without hiding a real color change.
func near(a, b uint32) bool {
	const eps = 4 * 257
	if a > b {
		return a-b <= eps
	}
	return b-a <= eps
}
