package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMacRegistration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", home)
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
	if len(registeredHosts()) != 2 {
		t.Fatal("missing registration")
	}
	if _, err = socketPath(false); !os.IsNotExist(err) {
		t.Fatal("doctor created a socket directory")
	}
}
