//go:build race

package app

// raceEnabled reports whether this test binary was built with -race. The gate
// runs with -short under the detector; a test that measures parse cost or
// memory says nothing about concurrency there and costs a large share of the
// pass. Tests that only check behaviour should not consult it.
const raceEnabled = true
