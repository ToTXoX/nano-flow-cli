package main

import (
	"bytes"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func isolateInstances(t *testing.T) {
	t.Helper()
	old := serviceSuffix
	t.Cleanup(func() { serviceSuffix = old })
	serviceSuffix += "-test-" + strconv.Itoa(os.Getpid())
	if runtime.GOOS == "darwin" {
		// Keep the socket name below the macOS path limit.
		dir, err := os.MkdirTemp("/tmp", "flow-")
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("HOME", dir)
		t.Cleanup(func() {
			removeEmpty(filepath.Join(dir, ".flow-cli"))
			removeEmpty(dir)
		})
	}
}

func TestSingleInstance(t *testing.T) {
	isolateInstances(t)
	fakeConnection(t)
	tcp, owner, port, err := listenService(launchOptions{})
	if err != nil || tcp == nil {
		t.Fatal(err)
	}
	defer owner.Close()
	defer tcp.Close()
	ui := &console{host: localAddr(port), port: port, token: "test-token"}
	ui.api.key = "existing"
	go ui.advertise(owner)
	srv := localServer(ui)
	go srv.Serve(tcp)
	defer srv.Close()
	if err := runWeb([]string{"--no-open", "--port", strconv.Itoa(port)}); err != nil {
		t.Fatal(err)
	}
	if l, _, active, err := listenService(launchOptions{port: 8765}); err != nil || l != nil || active != port {
		t.Fatal("did not reuse custom port", active, err)
	}
	if err := ui.manageAPI("/api/stop"); err != nil {
		t.Fatal(err)
	}
	if err := runWeb([]string{"--no-open"}); err != nil || !ui.api.paused.Load() {
		t.Fatal("reopening web changed API state", err)
	}
	if err := runAPI([]string{"--port", strconv.Itoa(port%65535 + 1)}); err == nil || !ui.api.paused.Load() {
		t.Fatal("accepted different API port")
	}
	var out bytes.Buffer
	var info params
	check := func(status string) {
		t.Helper()
		out.Reset()
		if err := runAPIQuery([]string{"info", "--json"}, &out); err != nil || json.Unmarshal(out.Bytes(), &info) != nil ||
			info["baseUrl"] != "http://"+localAddr(port) || info["serverStatus"] != status {
			t.Fatal("could not discover shared API", err, out.String())
		}
	}
	check("paused")
	t.Setenv("FLOW_API_KEY", "different")
	if err := runAPI([]string{"--port", strconv.Itoa(port)}); err != nil {
		t.Fatal(err)
	}
	check("running")
	if ui.api.key != "existing" {
		t.Fatal("changed key")
	}
	owner.Close()
	if l, _, _, err := listenService(launchOptions{port: port}); err == nil || l != nil || !strings.Contains(err.Error(), strconv.Itoa(port)) {
		t.Fatal("occupied port must fail without fallback", err)
	}
	srv.Close()
	next, other, _, err := listenService(launchOptions{port: port})
	if err != nil || next == nil {
		t.Fatal("could not restart", err)
	}
	next.Close()
	other.Close()
}

func TestConcurrentLaunch(t *testing.T) {
	isolateInstances(t)
	type result struct {
		l    net.Listener
		port int
		err  error
	}
	const n = 8
	var wg sync.WaitGroup
	results := make([]result, n)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := &results[i]
			var owner net.Listener
			r.l, owner, r.port, r.err = listenService(launchOptions{})
			if owner != nil {
				t.Cleanup(func() { owner.Close() })
				ui := &console{port: r.port}
				go ui.advertise(owner)
			}
		}()
	}
	wg.Wait()
	owners := 0
	for _, r := range results {
		if r.l != nil {
			defer r.l.Close()
			owners++
		}
		if r.err != nil || r.port == 0 || r.port != results[0].port {
			t.Errorf("launch returned port %d, error %v", r.port, r.err)
		}
	}
	if owners != 1 {
		t.Errorf("expected one console, got %d", owners)
	}
}
