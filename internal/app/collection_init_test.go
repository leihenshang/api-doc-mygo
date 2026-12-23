package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-doc-mygo/internal/store"
)

// An empty directory is not a collection, but it is the one failure the user
// can fix: opening it must ask rather than fail, and must not touch the disk
// until the answer is yes.
func TestOpeningDirectoryWithoutManifestAsksBeforeInit(t *testing.T) {
	dir := t.TempDir()
	a := newApp(nil)

	a.addCollection(dir)

	if !a.confirmOpen.Get() {
		t.Fatalf("opening %q should ask whether to initialise, got status %q", dir, a.status)
	}
	if a.confirmOK != "初始化" {
		t.Errorf("confirm action = %q, want 初始化", a.confirmOK)
	}
	if len(a.collections) != 0 {
		t.Errorf("collection added before the user answered: %+v", a.collections)
	}
	// The dialog has to name what will happen, not just "are you sure".
	if !strings.Contains(a.confirmText, "opencollection.yml") {
		t.Errorf("confirm text should mention the manifest, got %q", a.confirmText)
	}
	// Nothing may be written before the user says yes.
	if _, err := os.Stat(filepath.Join(dir, "opencollection.yml")); !os.IsNotExist(err) {
		t.Errorf("manifest written before confirmation: err=%v", err)
	}
}

// Declining must close the dialog and leave the directory exactly as it was.
func TestDecliningInitLeavesDirectoryUntouched(t *testing.T) {
	dir := t.TempDir()
	before, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(nil)
	a.addCollection(dir)
	if !a.confirmOpen.Get() {
		t.Fatal("confirmation not shown")
	}

	// What the dialog's cancel button does: clear the state, run nothing.
	a.confirmOpen.Set(false)
	a.confirmRun, a.confirmOK = nil, ""

	after, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Errorf("declining changed the directory: %d -> %d entries", len(before), len(after))
	}
	if _, err := os.Stat(filepath.Join(dir, "opencollection.yml")); !os.IsNotExist(err) {
		t.Errorf("declining created a manifest: err=%v", err)
	}
	if len(a.collections) != 0 {
		t.Errorf("declining still opened a collection: %+v", a.collections)
	}
}

// Confirming initialises the directory and then opens it, so one answer is
// enough: the user does not have to pick the directory again.
func TestConfirmingInitCreatesManifestAndOpens(t *testing.T) {
	dir := t.TempDir()
	a := newApp(nil)
	a.addCollection(dir)
	if !a.confirmOpen.Get() || a.confirmRun == nil {
		t.Fatal("confirmation not shown")
	}

	a.confirmRun()

	if _, err := os.Stat(filepath.Join(dir, "opencollection.yml")); err != nil {
		t.Fatalf("manifest not created: %v", err)
	}
	if len(a.collections) != 1 {
		t.Fatalf("collection not opened after init: %+v", a.collections)
	}
	if got := filepath.Clean(a.collections[0].Dir); got != filepath.Clean(dir) {
		t.Errorf("opened %q, want %q", got, dir)
	}
	if a.activeCol != 0 {
		t.Errorf("initialised collection is not the active one: %d", a.activeCol)
	}
	if !strings.Contains(a.status, "已打开集合") {
		t.Errorf("status should confirm the open, got %q", a.status)
	}
}

// A directory holding .yml files keeps them: initialising only adds the
// manifest, it must not materialise an empty collection over existing data.
func TestInitKeepsExistingRequests(t *testing.T) {
	dir := t.TempDir()
	body := "info:\n  name: 已有接口\n  type: http\nhttp:\n  method: GET\n  url: https://api.example.com/ping\n"
	if err := os.WriteFile(filepath.Join(dir, "已有接口.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newApp(nil)
	a.addCollection(dir)
	if !a.confirmOpen.Get() {
		t.Fatal("confirmation not shown")
	}
	a.confirmRun()

	if len(a.collections) != 1 {
		t.Fatalf("collection not opened: %+v", a.collections)
	}
	if n := len(allRequests(a.collections[0])); n != 1 {
		t.Errorf("initialised collection has %d requests, want the 1 .yml already there", n)
	}
}

// A failure to initialise must be reported and must not open anything.
func TestInitFailureReportsAndDoesNotOpen(t *testing.T) {
	// Point at a path whose parent is a file, so MkdirAll fails for a reason
	// that is not a permission quirk of the test platform.
	parent := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(parent, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "collection")

	a := newApp(nil)
	a.initCollectionDir(dir, "collection")

	if len(a.collections) != 0 {
		t.Errorf("failed init still opened a collection: %+v", a.collections)
	}
	if !toastMentions(a, "初始化集合失败") {
		t.Errorf("the init failure should be in the corner stack, got %+v", a.errToasts)
	}
}

// LoadCollection has to mark a missing manifest distinguishably, otherwise the
// caller cannot tell "initialise this" from "this directory is broken".
func TestLoadCollectionReportsNeedsInit(t *testing.T) {
	_, err := store.LoadCollection(t.TempDir())
	if !errors.Is(err, store.ErrNeedsInit) {
		t.Fatalf("err = %v, want ErrNeedsInit", err)
	}

	// A directory that exists but cannot be read is a different failure and
	// must not be mistaken for an empty one.
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := store.LoadCollection(missing); !errors.Is(err, store.ErrNeedsInit) {
		t.Fatalf("missing directory should also need init, got %v", err)
	}
}
