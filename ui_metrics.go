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
)
