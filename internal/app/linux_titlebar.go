package app

import (
	"log"

	"api-doc-mygo/internal/redact"

	"github.com/egoist/mygo"
)

// On Linux, mygo draws a hidden title bar with GTK's own window controls,
// whose icon size follows the GTK theme rather than TitleBarHeight. Give
// the three buttons a fixed 32 DIP image so they stay readable next to the
// top bar's own icons; other platforms ignore the sheet.
const gtkTitleBarCSS = `windowcontrols button { min-width: 32px; min-height: 32px; margin: 0 3px; padding: 0; }
windowcontrols button > image { min-width: 32px; min-height: 32px; -gtk-icon-size: 32px; padding: 0; }`

var setGTKCSS = mygo.Theme.SetGTKCSS

func applyTitleBarStyle() {
	if err := setGTKCSS(gtkTitleBarCSS); err != nil {
		log.Println("窗口按钮样式：", redact.Error(err))
	}
}
