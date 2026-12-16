package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoctor(t *testing.T) {
	if out := diagnose(nil, nil); out["code"] != "FLOW_NOT_CONNECTED" || out["ready"] != false || out["action"] != "START" {
		t.Fatal(out)
	}
	for _, tc := range []struct {
		key   string
		value any
		code  string
	}{
		{"version", "0.7.2", "VERSION_MISMATCH"}, {"count", float64(2), "READY"},
		{"originalImages", false, "VERSION_MISMATCH"}, {"version", "0.5.0", "VERSION_MISMATCH"}, {"autoSubmit", false, "VERSION_MISMATCH"},
		{"canPrepare", true, "MODE_SWITCH_REQUIRED"}, {"draft", true, "DRAFT_PRESENT"}, {"busy", true, "BUSY"}, {"count", float64(0), "SETTINGS_UNAVAILABLE"},
		{"count", float64(5), "SETTINGS_UNAVAILABLE"}, {"directMode", false, "SETTINGS_UNAVAILABLE"},
		{"editor", false, "SETTINGS_UNAVAILABLE"}, {"submit", false, "SETTINGS_UNAVAILABLE"},
	} {
		status := map[string]any{"connected": true, "originalImages": true, "autoSubmit": true, "version": version, "project": "test", "settings": "Nano Banana 3 crop_16_9 x1", "count": float64(1), "directMode": true, "editor": true, "submit": true, "draft": false}
		status[tc.key] = tc.value
		out := diagnose(status, nil)
		if out["code"] != tc.code || out["ready"] != (tc.code == "READY") {
			t.Fatal(out)
		}
	}
	if _, err := cli([]string{"capabilities", "--json"}); err != nil {
		t.Fatal(err)
	}
	if _, err := cli([]string{"setup", "--invalid"}); err == nil {
		t.Fatal("invalid flags")
	}
}

func TestReplyErrors(t *testing.T) {
	var wire bytes.Buffer
	q := Request{ID: "a", Method: "generate"}
	sendJSON(&wire, Reply{ID: q.ID, Error: busyMessage})
	_, err := receive(&wire, q, "", nil)
	if out := diagnose(nil, err); out["code"] != "BUSY" {
		t.Fatal(out)
	}
	var pic bytes.Buffer
	png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	for i := 1; i <= 2; i++ {
		sendJSON(&wire, Reply{ID: q.ID, Count: 2, Index: i, Original: true, Data: pic.Bytes()})
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "boat.png")
	if err = os.WriteFile(filepath.Join(dir, "boat-2.png"), []byte("taken"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = receive(&wire, q, path, nil)
	out := failure("generate", err)
	if out["code"] != "SAVE_FAILED" || out["submission"] != "submitted" || out["retryable"] != false || out["paths"].([]string)[0] != path {
		t.Fatal(out)
	}
}

func fixture(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "package")
	for _, name := range strings.Fields(assetList) {
		data, err := os.ReadFile(filepath.Join("..", name))
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(src, name)
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(target, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(src, programName())
	if err := os.WriteFile(exe, []byte("fake executable"), 0700); err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestStandaloneInstall(t *testing.T) {
	root := filepath.Join(t.TempDir(), "本机 NanoFlow")
	src := fixture(t)
	host, err := deploy(root, src)
	if err != nil {
		t.Fatal(err)
	}
	if !managed(root) || !isProgram(host) || !isProgram(stableExe(root)) {
		t.Fatal("missing programs")
	}
	if err = os.Rename(filepath.Dir(src), filepath.Dir(src)+"-offline"); err != nil {
		t.Fatal(err)
	}
	if again, err := deploy(root, stableExe(root)); err != nil || again != host {
		t.Fatal(again, err)
	}
	for _, name := range strings.Fields(assetList) {
		if _, err = os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := json.Marshal(map[string]any{"name": hostName, "path": host, "type": "stdio", "allowed_origins": []string{origin}})
	manifest := filepath.Join(t.TempDir(), "host.json")
	if err = writeManifest(manifest, data); err != nil || readHost(manifest) != host {
		t.Fatal(err)
	}
	if err = writeManifest(manifest, bytes.ReplaceAll(data, []byte(origin), []byte("*"))); err != nil || readHost(manifest) != "" {
		t.Fatal("invalid origin accepted")
	}
}

func TestSetupGuards(t *testing.T) {
	root := t.TempDir()
	exe := fixture(t)
	other := filepath.Join(root, programName())
	if err := os.WriteFile(other, []byte("unrelated"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := deploy(root, exe); err == nil {
		t.Fatal("accepted foreign directory")
	}
	out := locations(root)
	configurePath(out, root, other, func(string) (string, error) { t.Fatal("changed PATH"); return "", nil })
	if out["pathStatus"] != "conflict" || out["conflictPath"] != other {
		t.Fatal(out)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(exe), "skills", "nano-flow", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "empty")
	if _, err := deploy(target, exe); err == nil {
		t.Fatal("incomplete bundle accepted")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("created directory before validation")
	}
}

func TestInstalledPairing(t *testing.T) {
	isolatedHome(t)
	root := installFixture(t)
	key, err := readPair(root)
	if err != nil || len(key) != 64 {
		t.Fatal("pair key", err)
	}
	if strings.Contains(assetList, pairAsset) {
		t.Fatal("shipped a key")
	}
	saved := binding{"chrome", strings.Repeat("d", 32), "u/1/project/boat"}
	if err := saveBinding(root, key, saved); err != nil {
		t.Fatal(err)
	}
	installFixture(t)
	if again, err := readPair(root); err != nil || key != again {
		t.Fatal("upgrade changed pair")
	}
	if _, err := loadBinding(root, "another key"); err == nil {
		t.Fatal("accepted foreign binding")
	}
	if current, err := loadBinding(root, key); err != nil || current != saved {
		t.Fatal("lost binding", err)
	}
	if out, err := uninstall(noConnection); err != nil || out["filesPreserved"] != false {
		t.Fatal("uninstall", out, err)
	}
}
