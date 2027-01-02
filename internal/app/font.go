package app

import (
	_ "embed"
	"sync"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font/sfnt"
)

// The UI/PDF font is a HarmonyOS Sans SC subset (~7600 glyphs: GB2312 +
// common punctuation + the UI's own strings). It is
// embedded so a minimal Linux install with no CJK fonts still renders Chinese
// instead of tofu, and so PDF export no longer depends on a system .ttf.
//
// The file is the client's WOFF2 decompressed to TrueType: glyph data is
// untouched (fpdf only reads TrueType outlines, not WOFF2/CFF).
//
//go:embed assets/HarmonyOS_Sans_SC_Regular.ttf
var embeddedFontTTF []byte

const uiFontFamily = "HarmonyOS Sans SC"

// appAccent is the fixed primary color of the interface: the design blue from
// the reference screenshot (#0078d4), used for selection, focus and primary
// actions. MyGo's default theme would otherwise take the desktop's accent
// color (e.g. the user's Windows accent), so it is set explicitly here.
var appAccent = style.Hex("#0078d4")

var (
	uiFontOnce sync.Once
	uiFontOK   bool

	embeddedFaceOnce sync.Once
	embeddedFace     *sfnt.Font
	embeddedFaceErr  error
)

// registerUIFont adds the embedded family to MyGo's text system once. It is
// called from newApp so headless tests and the real window see the same font;
// a failure falls back to the system family rather than breaking startup.
func registerUIFont() bool {
	uiFontOnce.Do(func() {
		uiFontOK = ui.RegisterFont(embeddedFontTTF, uiFontFamily) == nil
	})
	return uiFontOK
}

// applyUIFont points the frame at the embedded family and fixes the app's
// accent color. MyGo's Theme.Font is the root text family: every widget that
// does not set its own family inherits it, while code editors and monospace
// spans keep their own.
//
// Both the light and the dark theme are replaced through SetThemes rather than
// SetTheme: SetTheme stops the window following the system's appearance, while
// SetThemes keeps it and our accent (and font) in both. The accent is fixed to
// the design blue #0078d4 so the control color no longer depends on the
// desktop's accent, which mygo otherwise copies into the theme.
func applyUIFont() {
	c := ui.Current()
	light := ui.LightTheme().WithAccent(appAccent)
	dark := ui.DarkTheme().WithAccent(appAccent)
	// Keep the accent in a window that is not focused: MyGo otherwise fades
	// Accent to its InactiveAccent (gray #71717a) when the window is not drawn
	// active, turning the MCP status dot and primary buttons (发送) gray. A
	// zero InactiveAccent keeps Accent (drawnTheme: InactiveAccent.IsSet is
	// false). WithAccent leaves the theme's InactiveAccent as it was, so
	// clearing it here after WithAccent still wins. The colors are our own
	// fixed palette, not the system's, so the gray "not focused" treatment is
	// not wanted here.
	light.InactiveAccent = style.Color{}
	dark.InactiveAccent = style.Color{}
	if uiFontOK {
		light.Font = uiFontFamily
		dark.Font = uiFontFamily
	}
	c.SetThemes(light, dark)
}

func embeddedFont() (*sfnt.Font, error) {
	embeddedFaceOnce.Do(func() {
		embeddedFace, embeddedFaceErr = sfnt.Parse(embeddedFontTTF)
	})
	return embeddedFace, embeddedFaceErr
}

// missingGlyphs lists the runes the embedded font cannot draw. Spaces and line
// breaks are not glyphs and are skipped. A rune outside the subset (a rare
// name, for example) is allowed to fall back to a system font.
func missingGlyphs(text string) []rune {
	f, err := embeddedFont()
	if err != nil {
		return nil
	}
	var buf sfnt.Buffer
	var missing []rune
	seen := map[rune]bool{}
	for _, r := range text {
		if unicode.IsSpace(r) || seen[r] {
			continue
		}
		idx, err := f.GlyphIndex(&buf, r)
		if err != nil || idx == 0 {
			missing = append(missing, r)
			seen[r] = true
		}
	}
	return missing
}

func embeddedFontCovers(text string) bool {
	return len(missingGlyphs(text)) == 0
}
