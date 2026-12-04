package main

import "github.com/egoist/mygo/ui"

// singleLineInput is the default one-line text field. Every form row in the app
// should start from this instead of calling ui.TextInput directly, so that all
// fields share one height and one text inset.
//
// Why padding and not Height: MyGo draws the text from padding-top downwards, so
// a field given Height() without matching padding pushes its glyph to the top of
// the box and the leftover space sits under the text. Symmetric padding lets the
// frame grow to appControlFrame naturally and keeps the glyph centred.
//
// Multi-line editors (ui.TextArea) and the compact rows inside the request table
// (Height(26) + Padding(2, 8), FontSize 11.5) are deliberately NOT routed here:
// they have their own vertical rhythm.
func singleLineInput(c *ui.Context, value *string) ui.Element {
	return ui.TextInput(c, value).
		Padding(appControlPadY, appControlPadX).
		FontSize(12)
}
