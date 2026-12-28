package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/apptest"
)

// TestMain primes the UI's text system once before any test runs, with the
// environment the test binary started in.
//
// The text stack reads the platform's font configuration the first time it
// looks at a font, and keeps that answer for the rest of the process. Some
// tests point XDG_CONFIG_HOME at a temporary directory (to keep settings out
// of the developer's config); when one of them ran first, the text stack
// initialised against an empty font config, so every later screenshot drew
// with a slightly different fallback face and failed the pixel baseline while
// the full suite (where an earlier test had initialised the text stack in the
// real environment) passed. Priming it here makes the order tests are picked
// in irrelevant. registerUIFont is the app's own one-time registration
// (sync.Once), so the later newApp calls are no-ops.
//
// The tests then run inside the app on mygo's fake desktop: the event loop
// runs on the main goroutine, so a test can create a real window, send requests
// and see the results come back through Window.Update as the shipped app does.
func TestMain(m *testing.M) {
	registerUIFont()
	os.Exit(apptest.Run(m))
}
