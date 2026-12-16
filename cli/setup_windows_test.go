package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Redirect every registry operation to a fresh, single-test subtree.
func isolatedHome(t *testing.T) {
	t.Helper()
	oldDisconnect := disconnectLegacy
	disconnectLegacy = noConnection
	t.Cleanup(func() { disconnectLegacy = oldDisconnect })
	home := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(home, "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "Local"))
	t.Setenv("PATH", home)
	id, err := newRequest("test")
	if err != nil {
		t.Fatal(err)
	}
	name := `Software\NanoFlow-test-` + id.ID
	k, exists, err := registry.CreateKey(registry.CURRENT_USER, name, registry.ALL_ACCESS)
	if err != nil || exists {
		t.Fatal(err, exists)
	}
	old := settingsKey
	settingsKey = k
	t.Cleanup(func() {
		settingsKey = old
		for _, sub := range browserKeys {
			for sub != "." {
				registry.DeleteKey(k, sub)
				sub = filepath.Dir(sub)
			}
		}
		registry.DeleteKey(k, "Environment")
		k.Close()
		if err := registry.DeleteKey(registry.CURRENT_USER, name); err != nil {
			t.Error(err)
		}
	})
}

func TestWindowsRegistration(t *testing.T) {
	isolatedHome(t)
	home := filepath.Dir(os.Getenv("LOCALAPPDATA"))
	root, err := installRoot()
	if err != nil || root != filepath.Join(home, "Local", "NanoFlow") {
		t.Fatal(root, err)
	}
	src := fixture(t)
	if len(registeredHosts()) != 0 {
		t.Fatal("unexpected host")
	}
	busy := func() (map[string]any, error) { return map[string]any{"busy": true}, nil }
	if _, err := setupFrom(src, busy); err == nil || managed(root) {
		t.Fatal("changed installation while busy")
	}
	disconnected := func() (map[string]any, error) { return nil, os.ErrNotExist }
	for i := 0; i < 2; i++ {
		out, err := setupFrom(src, disconnected)
		if err != nil || out["code"] != "FLOW_NOT_CONNECTED" || out["installed"] != true || out["ready"] != false || out["executablePath"] != stableExe(root) {
			t.Fatal(out, err)
		}
		if out["pathStatus"] != []string{"added", "present"}[i] {
			t.Fatal(out)
		}
	}
	key, err := registry.OpenKey(settingsKey, "Environment", registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	path, _, err := key.GetStringValue("Path")
	if err != nil || path != filepath.Dir(stableExe(root)) {
		t.Fatal(path, err)
	}
	t.Setenv("PATH", path)
	if !strings.EqualFold(findFlow(), stableExe(root)) {
		t.Fatal(findFlow())
	}
	if err = os.Remove(src); err != nil {
		t.Fatal(err)
	}
	if out, err := setupFrom(stableExe(root), disconnected); err != nil || out["pathStatus"] != "present" {
		t.Fatal(out, err)
	}
	if len(registeredHosts()) != 0 {
		t.Fatal("unexpected legacy host")
	}
}
