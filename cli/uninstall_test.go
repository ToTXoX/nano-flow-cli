package main

import (
	"bytes"
	"io"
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
	if _, err := uninstall(busy); err == nil || !managed(root) || len(registeredHosts()) != 2 {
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
	if _, err := uninstall(noConnection); err == nil || len(registeredHosts()) != 2 {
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
	for _, name := range []string{launcher, receiptFile} {
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".nano-flow"), []byte(legacyOwner), 0600); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(root, "versions", "0.7.0")
	if err := os.Rename(filepath.Join(root, "versions", version), old); err != nil {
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
	in, tx := io.Pipe()
	defer tx.Close()
	var output bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- serve(l, in, &output) }()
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
	if _, err = readFrame(&output, 4096); err != nil || output.Len() != 0 {
		t.Fatal("disconnect forwarded to browser")
	}
}
