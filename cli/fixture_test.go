package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var wsPath = regexp.MustCompile("^/devtools/browser(?:/[a-zA-Z0-9_-]+)?$")

func browserEndpoint(dir string) string {
	if !filepath.IsAbs(dir) {
		return ""
	}
	path := filepath.Join(dir, "DevToolsActivePort")
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 512 {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 513))
	if err != nil || len(data) > 512 {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		return ""
	}
	port, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	endpoint := strings.TrimSpace(lines[1])
	if err != nil || port < 1 || port > 65535 || !wsPath.MatchString(endpoint) {
		return ""
	}
	return "ws://127.0.0.1:" + strconv.Itoa(port) + endpoint
}

func pause(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(200 * time.Millisecond):
		return true
	}
}

// Test-only fixture. Start a disposable browser before Nano Flow connects.
// No test looks up the interactive user's debugging endpoint.
func fixtureBrowser(t *testing.T, ctx context.Context, name, url string, flags ...string) string {
	t.Helper()
	dir := t.TempDir()
	startTestBrowser(t, ctx, dir, name, url, flags...)
	return dir
}

func startTestBrowser(t *testing.T, ctx context.Context, dir, name, url string, flags ...string) func() {
	t.Helper()
	var exe string
	if name == "chrome" && len(flags) > 0 {
		exe = os.Getenv("NANO_FLOW_TEST_CHROME")
		if !filepath.IsAbs(exe) || !isProgram(exe) {
			t.Skip("set NANO_FLOW_TEST_CHROME to Chrome for Testing")
		}
	}
	for _, candidate := range browserPaths(name) {
		if exe == "" && isProgram(candidate) {
			exe = candidate
			break
		}
	}
	if exe == "" {
		t.Skip("test browser not installed")
	}
	args := []string{"--headless", "--disable-background-networking", "--no-first-run", "--no-default-browser-check", "--disable-background-mode", "--remote-debugging-port=0", "--user-data-dir=" + dir}
	cmd := exec.Command(exe, append(append(args, flags...), url)...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopBrowser := sync.OnceFunc(func() {
		// This endpoint belongs only to this test's temp directory.
		stop, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if b, err := openCDP(stop, browserEndpoint(dir)); err == nil {
			_ = b.call(stop, "", "Browser.close", nil, nil)
			b.close()
		}
		done := make(chan struct{})
		go func() { cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-stop.Done():
			cmd.Process.Kill()
			<-done
		}
	})
	t.Cleanup(stopBrowser)
	for browserEndpoint(dir) == "" {
		if !pause(ctx) {
			t.Fatal("no fixture endpoint")
		}
	}
	return stopBrowser
}
