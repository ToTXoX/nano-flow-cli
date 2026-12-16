package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fakeConnection(t *testing.T) {
	t.Helper()
	prev := connectClient
	connectClient = func() (net.Conn, error) { return nil, os.ErrNotExist }
	t.Cleanup(func() { connectClient = prev })
}

func TestConsole(t *testing.T) {
	fakeConnection(t)
	t.Setenv("FLOW_API_KEY", "not-for-the-browser")
	ui := &console{host: "127.0.0.1:8766", token: "nonce", port: 8765}
	post := func(action, body, origin, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://"+ui.host+"/"+action, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Nano-Flow", token)
		w := httptest.NewRecorder()
		ui.ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), "not-for-the-browser") {
			t.Fatal("exposed API key")
		}
		return w
	}
	origin := "http://" + ui.host
	for _, req := range [][2]string{{"", "nonce"}, {"https://example.org", "nonce"}, {origin, "bad"}} {
		if w := post("start", "{}", req[0], req[1]); w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
	for _, action := range []string{"api/stop", "api/copy", "generate", "api/port"} {
		if w := post(action, "{}", origin, ui.token); w.Code != 400 {
			t.Fatal(action, w.Code)
		}
	}
	for _, body := range []string{"{}{}", "{\"port\":8766}", "{\"port\":8768}", "{\"port\":-5}", "{\"path\":\"file\"}"} {
		if w := post("api/port", body, origin, ui.token); w.Code != 400 {
			t.Fatal(body, w.Code)
		}
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ui.port = l.Addr().(*net.TCPAddr).Port
	if w := post("api/start", "{}", origin, ui.token); w.Code != 400 {
		t.Fatal("replaced external server")
	}
	l.Close()
	if w := post("api/start", "{}", origin, ui.token); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := post("state", "{}", origin, ui.token); w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("\"owned\":true")) || !bytes.Contains(w.Body.Bytes(), []byte("\"running\":true")) {
		t.Fatal(w.Code, w.Body)
	}
	if w := post("api/stop", "{}", origin, ui.token); w.Code != 200 {
		t.Fatal(w.Code)
	}
}

func TestConsoleBrowser(t *testing.T) {
	if os.Getenv("NANO_FLOW_BROWSER_TEST") != "1" {
		t.Skip("opt in to local browser tests")
	}
	fakeConnection(t)
	var ready atomic.Bool
	pic := sampleReference(t)
	connectClient = func() (net.Conn, error) {
		if !ready.Load() {
			return nil, os.ErrNotExist
		}
		a, b := net.Pipe()
		go func() {
			defer b.Close()
			raw, err := readFrame(b, maxRequestBytes)
			var req Request
			if err != nil || json.Unmarshal(raw, &req) != nil {
				return
			}
			if req.Method == "status" {
				data, _ := json.Marshal(params{"version": version, "originalImages": true, "autoSubmit": true, "connected": true, "directMode": true, "editor": true, "submit": true, "draft": false, "settings": "Nano Banana 3 crop_1_1 x1", "count": 1, "projectKey": "project/test"})
				sendJSON(b, Reply{ID: req.ID, Status: data})
				return
			}
			if req.Method != "generateWithOptions" || req.ExpectedProject != "project/test" || req.ExpectedSettings != "Nano Banana 3 crop_1_1 x1" || req.Prompt == "" || req.Ratio != "9:16" || len(req.References) != 1 {
				sendJSON(b, Reply{ID: req.ID, Error: "wrong request"})
				return
			}
			sendJSON(b, Reply{ID: req.ID, Original: true, Count: 1, Index: 1, Data: pic})
			sendJSON(b, Reply{ID: req.ID, Count: 1, Done: true})
		}()
		return a, nil
	}
	ui := &console{token: "ui-test", port: 8765}
	srv := httptest.NewUnstartedServer(ui)
	ui.host = srv.Listener.Addr().String()
	srv.Start()
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	dir := fixtureBrowser(t, ctx, "chrome", srv.URL)
	b, err := openCDP(ctx, browserEndpoint(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer b.close()
	var tab browserTab
	for tab.ID == "" {
		if !pause(ctx) {
			t.Fatal(ctx.Err())
		}
		pages, e := b.tabs(ctx)
		if e != nil {
			t.Fatal(e)
		}
		for _, p := range pages {
			if p.URL == srv.URL+"/" {
				tab = p
			}
		}
	}
	s, err := b.attach(ctx, tab)
	if err != nil {
		t.Fatal(err)
	}
	defer s.detach()
	wait := func(code string) {
		t.Helper()
		for {
			var ok bool
			err := s.eval(ctx, 0, code, &ok)
			if err == nil && ok {
				return
			}
			if !pause(ctx) {
				t.Fatal(code, err)
			}
		}
	}
	wait("document.querySelector('#version')?.textContent==='v" + version + "'")
	for _, size := range []struct {
		name          string
		width, height int
	}{{"desktop", 1440, 900}, {"mobile", 390, 1160}} {
		if err := b.call(ctx, s.id, "Emulation.setDeviceMetricsOverride", params{"width": size.width, "height": size.height, "deviceScaleFactor": 1, "mobile": size.name == "mobile"}, nil); err != nil {
			t.Fatal(err)
		}
		wait("document.documentElement.scrollWidth<=innerWidth")
		if dir := os.Getenv("NANO_FLOW_SCREENSHOTS"); dir != "" {
			var shot struct{ Data []byte }
			if err := b.call(ctx, s.id, "Page.captureScreenshot", params{"format": "png"}, &shot); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "console-"+size.name+".png"), shot.Data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	wait("document.querySelector('#connectionHelp').click();document.querySelector('#connectGuide').open && document.querySelector('#edgeAddress').textContent==='edge://extensions'")
	wait("document.querySelector('#connectGuide').close();document.querySelector('#browserPicker').click(); !document.querySelector('#browserMenu').hidden")
	wait("document.querySelector('#example').click();document.querySelector('#prompt').value.length>5")
	wait("document.querySelector('#generate').click();document.querySelector('#toast').textContent.includes('连接')")
	wait("document.querySelector('nav a[href=\"#api\"]').click();true")
	wait("!document.getElementById('api').hidden && document.querySelectorAll('#models button').length>0")
	wait("document.getElementById('portLink').click();document.querySelector('#portDialog').open")

	ready.Store(true)
	wait("document.querySelector('#portDialog').close(); location.hash='home'; document.querySelector('#refresh').click();true")
	wait("document.querySelector('#model').textContent==='gemini-nano-banana-3'&&!document.querySelector('#generate').disabled")
	wait("document.querySelector('#ratio').value='9:16';addFiles([new File([new Uint8Array([137,80,78,71,13,10,26,10])],'test.png',{type:'image/png'})]);document.querySelector('#generate').click();true")
	wait("document.querySelector('#preview').open && document.querySelector('#full').naturalWidth===8 && document.querySelector('#download').download.endsWith('.png')")
	wait("document.querySelector('#reuse').click();document.querySelector('#gallery').children.length===1")
}
