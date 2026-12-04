package main

// One source of truth for the shell's DIP sizes. Views may add local spacing,
// but the shared chrome must use these constants so a layout change is made
// once.
const (
	// The toolbar was 44 and read as a strip; 25% more gives the brand block and
	// the search field room to breathe. main.go hands this height to the
	// frameless title bar too, so the window buttons grow with the row and stay
	// aligned with the icons in it.
	appToolbarHeight float32 = 55
	appSidebarWidth  float32 = 260
	appSidebarMin    float32 = 240
	appTabBarHeight  float32 = 38
	appTreeRowHeight float32 = 30
	appControlHeight float32 = 28
	appCardRadius    float32 = 10
	appControlRadius float32 = 6

	// Settings dialog chrome. The title is 25% smaller than the original 18, and
	// the two bands have been raised 15% twice (46 → 52.9 → 60.8, 54 → 62.1 →
	// 71.4) so they read as bands rather than as a title with hairlines. bodyH
	// in settingsDialog derives from these, so they must never be hard-coded
	// there again.
	appSettingsTitleSize float32 = 13.5 // 18 × 0.75
	appSettingsTitleBar  float32 = 60.8 // 46 × 1.15 × 1.15
	appSettingsFooter    float32 = 71.4 // 54 × 1.15 × 1.15
)
