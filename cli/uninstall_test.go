package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func noConnection() error { return nil }

func installFixture(t *testing.T) string {
	t.Helper()
	offline := func() (map[string]any, error) { return nil, os.ErrNotExist }
	out, err := setupFrom(fixture(t), offline)
	if err != nil {
		t.Fatal(err)
	}
	root, err := installRoot()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out["uninstallPath"].(string)); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestUninstall(t *testing.T) {
	isolatedHome(t)
	root := installFixture(t)
	busy := func() error { return &commandError{"BUSY", "WAIT", "none", busyMessage, nil} }
	if _, err := uninstall(busy); err == nil || !managed(root) || len(registeredHosts()) != 0 {
		t.Fatal("busy install modified", err)
	}
	calls := 0
	out, err := uninstall(func() error { calls++; return nil })
	if err != nil || calls != 1 || out["code"] != "UNINSTALLED" || out["filesPreserved"] != false || len(registeredHosts()) != 0 {
		t.Fatal(err, calls, out)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("installation left behind", err)
	}
	out, err = uninstall(busy)
	if err != nil || out["code"] != "NOT_INSTALLED" {
		t.Fatal(out, err)
	}
}

func TestUninstallProtectsUserFiles(t *testing.T) {
	isolatedHome(t)
	root := installFixture(t)
	if err := os.MkdirAll(filepath.Join(root, "extension", "icons"), 0700); err != nil {
		t.Fatal(err)
	}
	files := []string{"picture.png", "extension/extra.png", "extension/icons/16.png", "skills/nano-flow/SKILL.md"}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte("mine"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	rec, err := readReceipt(root)
	if err != nil {
		t.Fatal(err)
	}
	rec.Files["picture.png"] = checksum([]byte("mine"))
	if err = rec.save(root); err != nil {
		t.Fatal(err)
	}
	out, err := uninstall(noConnection)
	if err != nil || out["filesPreserved"] != true || isProgram(stableExe(root)) || managed(root) {
		t.Fatal(err, out)
	}
	for _, name := range files {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(b) != "mine" {
			t.Fatal(err, name)
		}
	}
}

func TestUninstallGuards(t *testing.T) {
	isolatedHome(t)
	root := installFixture(t)
	if err := os.Remove(filepath.Join(root, receiptFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := uninstall(noConnection); err == nil || len(registeredHosts()) != 0 {
		t.Fatal("missing receipt")
	}
	if err := os.WriteFile(filepath.Join(root, ".nano-flow"), []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := uninstall(noConnection); err == nil || !isProgram(stableExe(root)) {
		t.Fatal("unknown installation")
	}
	if _, err := cli([]string{"uninstall", "--bad-flag"}); err == nil {
		t.Fatal("invalid arguments")
	}
}

func TestUninstallInPlace(t *testing.T) {
	isolatedHome(t)
	exe := fixture(t)
	if _, err := registerExecutable(exe); err != nil {
		t.Fatal(err)
	}
	out, err := uninstall(noConnection)
	if err != nil || out["hostUnregistered"] != true || len(registeredHosts()) != 0 || !isProgram(exe) {
		t.Fatal(out, err)
	}
}

func TestUninstallLegacySetup(t *testing.T) {
	isolatedHome(t)
	root := installFixture(t)
	launcher, _ := uninstallLauncher()
	web, _ := consoleLauncher()
	for _, name := range []string{launcher, web, receiptFile, pairAsset} {
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".nano-flow"), []byte(legacyOwner), 0600); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(root, "versions", "0.7.0")
	if err := os.MkdirAll(old, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, programName()), []byte("old"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := registerExecutable(filepath.Join(old, programName())); err != nil {
		t.Fatal(err)
	}
	if out, err := uninstall(noConnection); err != nil || out["filesPreserved"] != false || len(registeredHosts()) != 0 {
		t.Fatal(out, err)
	}
}

func TestHostIdleDisconnect(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	done := make(chan error, 1)
	go func() { done <- serve(l, nil) }()
	conn, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := disconnectClient(conn); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("host still running")
	}
}

func TestUpgradeRetiresOnlyOwnedFiles(t *testing.T) {
	isolatedHome(t)
	root := installFixture(t)
	r, err := readReceipt(root)
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(root, "versions", "0.7.4", programName())
	for _, file := range []string{old, filepath.Join(root, "extension", "manifest.json"), filepath.Join(root, "extension", "popup.js")} {
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("old"), 0700); err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, file)
		r.Files[rel] = checksum([]byte("old"))
	}
	if err := r.save(root); err != nil {
		t.Fatal(err)
	}
	modified := filepath.Join(root, "extension", "popup.js")
	if err := os.WriteFile(modified, []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := registerExecutable(old); err != nil {
		t.Fatal(err)
	}
	if len(registeredHosts()) != 2 {
		t.Fatal("expected v0.7 registration")
	}
	installFixture(t)
	if len(registeredHosts()) != 0 || isProgram(old) {
		t.Fatal("legacy files remain")
	}
	if _, err := os.Stat(filepath.Join(root, "extension", "manifest.json")); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(modified); err != nil || string(data) != "mine" {
		t.Fatal("modified file removed")
	}
}
