package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

func TestWindowsUninstallPreservesSettings(t *testing.T) {
	isolatedHome(t)
	k, _, err := registry.CreateKey(settingsKey, "Environment", registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	original := `%USERPROFILE%\tools;"D:\custom;tools"`
	if err = k.SetExpandStringValue("Path", original); err != nil {
		t.Fatal(err)
	}
	root := installFixture(t)
	entry, _, err := registry.CreateKey(settingsKey, browserKeys["edge"], registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer entry.Close()
	if err = entry.SetStringValue("", `C:\other\service.json`); err != nil {
		t.Fatal(err)
	}
	if _, err := uninstall(noConnection); err != nil {
		t.Fatal(err)
	}
	if value, _, err := entry.GetStringValue(""); err != nil || value != `C:\other\service.json` {
		t.Fatal(err, value)
	}
	if value, typ, err := k.GetStringValue("Path"); err != nil || typ != registry.EXPAND_SZ || value != original {
		t.Fatal(err, value)
	}
	// A pre-existing PATH entry belongs to the user.
	preexisting := filepath.Dir(stableExe(root))
	if err = k.SetStringValue("Path", preexisting); err != nil {
		t.Fatal(err)
	}
	installFixture(t)
	if _, err := uninstall(noConnection); err != nil {
		t.Fatal(err)
	}
	if value, _, err := k.GetStringValue("Path"); err != nil || value != preexisting {
		t.Fatal(err, value)
	}
}

func TestWindowsRunningCommand(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("NANO_FLOW_TEST_CHILD") == "1" && filepath.Base(exe) == "uninstall-copy.test.exe" {
		if err := removeProgram(exe); err != nil {
			t.Fatal(err)
		}
		return
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "uninstall-copy.test.exe")
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(target, data, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(target, "-test.run=^TestWindowsRunningCommand$")
	cmd.Env = append(os.Environ(), "NANO_FLOW_TEST_CHILD=1", "TEMP="+dir, "TMP="+dir)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	for i := 0; i < 100; i++ {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	entries, _ := os.ReadDir(dir)
	t.Fatal("deferred cleanup failed", entries)
}
