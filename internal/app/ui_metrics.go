package app

// One source of truth for the shell's DIP sizes. Views may add local spacing,
// but the shared chrome must use these constants so a layout change is made
// once.
const (
	// The toolbar was 44 and read as a strip; 25% more gives the brand block and
	// the search field room to breathe. main.go hands this height to the
	// frameless title bar too, so the window buttons grow with the row and stay
	// aligned with the icons in it.
	appToolbarHeight float32 = 55
	appActivityWidth float32 = 40
	appSidebarWidth  float32 = 190
	appSidebarMin    float32 = 160
	appSidebarMax    float32 = 480
	appTreeRowHeight float32 = 30
	appControlHeight float32 = 28
	appCardRadius    float32 = 10
	appControlRadius float32 = 6

	// One row of controls must sit on one line, but MyGo has no "control height"
	// token: TextInput, Select and Button each derive their height differently.
	//
	//	TextInput  Padding(space 1.5) → 6 + 6 top/bottom, no Height
	//	Select     styled as a Button (padding 1.5) + chevron
	//	Button     Height() is treated as CONTENT height, frame grows around it
	//
	// So Button and Select take Height(appControlHeight) and land on
	// appControlFrame, while TextInput has to be padded symmetrically to reach
	// the same frame. Setting Height() on a TextInput does not centre the glyph:
	// text starts at padding-top, so the leftover space all falls below it.
	//
	// These three constants derive that padding, so tuning appControlHeight moves
	// every single-line field with it instead of each call site re-guessing.
	appControlFrame   float32 = 30.8 // measured frame of Height(appControlHeight)
	appTextLineHeight float32 = 18.7 // measured line box of FontSize(12), HarmonyOS Sans SC
	appControlBorder  float32 = 1    // one side
	appControlPadX    float32 = 8
	appControlPadY    float32 = (appControlFrame - appTextLineHeight - 2*appControlBorder) / 2 // 4.5

	// Dialog chrome, per doc/api-doc-mygo设计文档/ui设计/01: the title bar is
	// one band across the card with the close cross at its right; the body is
	// padded 16/18. Dialogs without a title (appModal) keep the old inset
	// layout, so only the titled shell pays these.
	appDialogTitleHeight float32 = 48
	appDialogBodyPadV    float32 = 16
	appDialogBodyPadH    float32 = 18

	// Tabs follow the same split as the controls above: appTabHeight is the
	// value passed to Height(), appTabFrame is the frame that comes out. Height
	// is a content height, so the base's own padding is added on top; asking for
	// 34 gives 37.4. Assertions compare against the frame, call sites pass the
	// height. The window's tab strip used 38 for both, so its tabs drew 41.8 and
	// spilled 3.8 past the row they sit in; strip rows now use the frame too.
	appTabHeight float32 = 34
	appTabFrame  float32 = 37.4

	// Settings dialog chrome. The title is 25% smaller than the original 18, and
	// the two bands have been raised 15% twice (46 → 52.9 → 60.8, 54 → 62.1 →
	// 71.4) so they read as bands rather than as a title with hairlines. bodyH
	// in settingsDialog derives from these, so they must never be hard-coded
	// there again.
	appSettingsTitleSize float32 = 13.5 // 18 × 0.75
	appSettingsTitleBar  float32 = 60.8 // 46 × 1.15 × 1.15
	appSettingsFooter    float32 = 71.4 // 54 × 1.15 × 1.15
)
