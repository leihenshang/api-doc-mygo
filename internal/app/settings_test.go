package app

import (
	"testing"

	"api-doc-mygo/internal/settings"
)

func TestLoadAppSettingsMigratesSession(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	legacy := sessionState{
		Version: sessionVersion,
		Collections: []rememberedCollection{
			{Dir: "/tmp/a", Env: "dev"},
			{Dir: "/tmp/b"},
		},
		Active: 1,
		Zoom:   1.25,
	}
	if err := saveSession(legacy); err != nil {
		t.Fatal(err)
	}

	prefs, ok := loadAppSettings()
	if !ok {
		t.Fatal("settings migration returned no preferences")
	}
	if prefs.UIScale != 125 || prefs.ActiveCollection != 1 {
		t.Errorf("migrated scale/active = %d/%d", prefs.UIScale, prefs.ActiveCollection)
	}
	if len(prefs.LastCollections) != 2 || prefs.LastCollections[0].Dir != "/tmp/a" || prefs.LastCollections[0].Env != "dev" {
		t.Errorf("migrated collections = %+v", prefs.LastCollections)
	}
	if _, ok, err := settings.Load(); err != nil || !ok {
		t.Errorf("settings.json was not generated: ok=%v err=%v", ok, err)
	}
	if _, ok := loadSession(); !ok {
		t.Error("old session.json should be kept for rollback")
	}
}

func TestRememberWritesSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c := testDiskCollection(t)
	a := newApp([]*collection{c})
	a.persist = true
	a.zoom = 1.25
	a.setEnvSelected(c, "dev")
	a.remember()

	prefs, ok := loadAppSettings()
	if !ok {
		t.Fatal("settings not written by remember")
	}
	if prefs.UIScale != 125 || prefs.ActiveCollection != 0 {
		t.Errorf("remembered scale/active = %d/%d", prefs.UIScale, prefs.ActiveCollection)
	}
	if len(prefs.LastCollections) != 1 || prefs.LastCollections[0].Dir != c.Dir {
		t.Errorf("remembered collections = %+v", prefs.LastCollections)
	}
	// 1.0: envNames is keyed by envKey (col:<dir>), and saveSettings copies the
	// map into prefs.Envs as it is.
	if prefs.Envs[envKey(c)] != "dev" {
		t.Errorf("remembered envs = %+v", prefs.Envs)
	}
}
