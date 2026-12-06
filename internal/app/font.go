package app

import (
	_ "embed"
	"sync"
	"unicode"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font/sfnt"
)

// The UI/PDF font is the same subset the Wails client ships (HarmonyOS Sans SC,
// ~7600 glyphs: GB2312 + common punctuation + the UI's own strings). It is
// embedded so a minimal Linux install with no CJK fonts still renders Chinese
// instead of tofu, and so PDF export no longer depends on a system .ttf.
//
// The file is the client's WOFF2 decompressed to TrueType: glyph data is
// untouched (fpdf only reads TrueType outlines, not WOFF2/CFF).
//
//go:embed assets/HarmonyOS_Sans_SC_Regular.ttf
var embeddedFontTTF []byte

const uiFontFamily = "HarmonyOS Sans SC"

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

// applyUIFont points the frame at the embedded family. MyGo's Theme.Font is the
// root text family: every widget that does not set its own family inherits it,
// while code editors and monospace spans keep their own. SetTheme copies the
// theme because the frame's instance belongs to the runtime.
func applyUIFont(c *ui.Context) {
	if !uiFontOK {
		return
	}
	t := c.Theme()
	if t == nil || t.Font == uiFontFamily {
		return
	}
	withFont := *t
	withFont.Font = uiFontFamily
	c.SetTheme(&withFont)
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
