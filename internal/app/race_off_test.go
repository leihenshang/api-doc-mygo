//go:build !race

package app

// raceEnabled reports whether this test binary was built with -race; see
// race_on_test.go for why a few cost-measuring tests ask.
const raceEnabled = false
