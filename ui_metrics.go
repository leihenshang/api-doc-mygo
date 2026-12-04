package main

// One source of truth for the shell's DIP sizes. Views may add local spacing,
// but the shared chrome must use these constants so a layout change is made
// once.
const (
	appToolbarHeight float32 = 44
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
