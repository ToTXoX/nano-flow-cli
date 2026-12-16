package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolatedHome(t *testing.T) {
	t.Helper()
	oldDisconnect := disconnectLegacy
	disconnectLegacy = noConnection
	t.Cleanup(func() { disconnectLegacy = oldDisconnect })
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", home)
}

func TestMacRegistration(t *testing.T) {
	isolatedHome(t)
	home := os.Getenv("HOME")
	exe := fixture(t)
	offline := func() (map[string]any, error) { return nil, os.ErrNotExist }
	for i := 0; i < 2; i++ {
		out, err := setupFrom(exe, offline)
		if err != nil || out["code"] != "FLOW_NOT_CONNECTED" || out["pathStatus"] != []string{"added", "present"}[i] {
			t.Fatal(out, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(home, ".zprofile"))
	if err != nil || strings.Count(string(data), "NanoFlow/bin") != 1 {
		t.Fatal(err, string(data))
	}
	if len(registeredHosts()) != 0 {
		t.Fatal("unexpected registration")
	}
	if _, err := uninstall(noConnection); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join(home, ".zprofile"))
	if err != nil || len(data) != 0 {
		t.Fatal(err, string(data))
	}
	if _, err = socketPath(false); !os.IsNotExist(err) {
		t.Fatal("doctor created a socket directory")
	}
}

func TestMacProfilePreserved(t *testing.T) {
	isolatedHome(t)
	home := os.Getenv("HOME")
	t.Setenv("SHELL", "/bin/bash")
	file := filepath.Join(home, ".profile")
	original := "# custom profile\nexport PATH=/test:$PATH"
	if err := os.WriteFile(file, []byte(original), 0640); err != nil {
		t.Fatal(err)
	}
	installFixture(t)
	t.Setenv("SHELL", "/bin/zsh")
	if _, err := uninstall(noConnection); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != original {
		t.Fatal(err, string(data))
	}
}
