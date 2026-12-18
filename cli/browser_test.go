package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func testBridge(t *testing.T) (*bridge, string) {
	t.Helper()
	b := &bridge{key: strings.Repeat("c", 64), root: t.TempDir(), peers: map[string]*peer{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.Host = bridgeAddr; b.ServeHTTP(w, r) }))
	t.Cleanup(server.Close)
	return b, "ws" + strings.TrimPrefix(server.URL, "http") + "/bridge"
}

func openPeer(t *testing.T, url, profile, key string) *websocket.Conn {
	t.Helper()
	headers := http.Header{"Origin": {strings.TrimSuffix(origin, "/")}, "Host": {bridgeAddr}}
	c, _, err := websocket.DefaultDialer.Dial(url, headers)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	nonce := strings.Repeat("b", 32)
	if err = c.WriteJSON(params{"browser": "edge", "profile": profile, "nonce": nonce, "version": version}); err != nil {
		t.Fatal(err)
	}
	var resp struct{ Nonce, Proof string }
	if err = c.ReadJSON(&resp); err != nil {
		t.Fatal(err)
	}
	session := strings.Join([]string{"edge", profile, nonce, resp.Nonce, version}, ":")
	if resp.Proof != proof(key, "server:"+session) {
		t.Fatal("server proof")
	}
	if err = c.WriteJSON(params{"proof": proof(key, "extension:"+session)}); err != nil {
		t.Fatal(err)
	}
	var ready struct{ Ready bool }
	if err = c.ReadJSON(&ready); err != nil || !ready.Ready {
		t.Fatal("handshake", err)
	}
	if err = c.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	var pong struct{ Pong bool }
	if err = c.ReadJSON(&pong); err != nil || !pong.Pong {
		t.Fatal("ping", err)
	}
	return c
}

func TestBridgeAuthentication(t *testing.T) {
	b, url := testBridge(t)
	for _, o := range []string{"", "null", "https://flow.google.com", "chrome-extension://other"} {
		conn, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Origin": {o}, "Host": {bridgeAddr}})
		if err == nil {
			conn.Close()
			t.Fatal("unexpected origin")
		}
	}
	c, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Origin": {strings.TrimSuffix(origin, "/")}, "Host": {bridgeAddr}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	c.WriteJSON(params{"browser": "edge", "profile": strings.Repeat("b", 32), "nonce": strings.Repeat("d", 32), "version": version})
	var challenge params
	if c.ReadJSON(&challenge) != nil {
		t.Fatal("challenge")
	}
	c.WriteJSON(params{"proof": challenge["proof"]})
	if c.ReadJSON(&challenge) == nil {
		t.Fatal("reflected proof accepted")
	}
	if p, _ := b.selectPeer(""); p != nil {
		t.Fatal("unauthenticated client registered")
	}
}

func TestBridgeLifecycle(t *testing.T) {
	b, url := testBridge(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const key = "u/1/project/boat"
	profile := strings.Repeat("a", 32)
	pic := sampleReference(t)
	status, _ := json.Marshal(params{"connected": true, "autoSubmit": true, "originalImages": true, "projectKey": key, "settings": "🍌 Nano Banana 3 crop_portrait x1", "count": 1, "submit": true, "directMode": true, "editor": true, "draft": false})
	respond := func(c *websocket.Conn) {
		go func() {
			for {
				var q Request
				if c.ReadJSON(&q) != nil {
					return
				}
				if q.Method == "status" {
					c.WriteJSON(Reply{ID: q.ID, Status: status})
					continue
				}
				if q.Prompt == "interrupt" {
					c.Close()
					return
				}
				if q.ExpectedProject != key || q.Prompt != "blue boat" {
					c.WriteJSON(Reply{ID: q.ID, Error: "unexpected request"})
					return
				}
				c.WriteJSON(Reply{ID: q.ID, Count: 1, Index: 1, Data: pic, Original: true})
				c.WriteJSON(Reply{ID: q.ID, Count: 1, Done: true})
			}
		}()
	}
	var last Reply
	call := func(q Request) error {
		q.ID = "probe"
		return b.handle(ctx, q, func(r Reply) { last = r })
	}
	c := openPeer(t, url, profile, b.key)
	respond(c)
	if err := call(Request{Method: "generate"}); err == nil {
		t.Fatal("unbound generate")
	}
	if err := call(Request{Method: "start", Browser: "edge"}); err != nil || b.bound.Project != key || last.Status == nil {
		t.Fatal(err)
	}
	saved, err := loadBinding(b.root, b.key)
	if err != nil || saved != b.bound {
		t.Fatal(err, saved)
	}
	if err := call(Request{Method: "generate", ExpectedProject: "project/other"}); err == nil {
		t.Fatal("wrong project")
	}
	testBrowserAPI(t, b, pic)
	if err := call(Request{Method: "generate", Prompt: "interrupt", ExpectedProject: key}); err == nil || !strings.Contains(err.Error(), "可能已提交") {
		t.Fatal(err)
	}
	openPeer(t, url, strings.Repeat("d", 32), b.key)
	if err := call(Request{Method: "status"}); diagnose(nil, err)["code"] != "RECONNECTING" {
		t.Fatal("switched profiles", err)
	}
	respond(openPeer(t, url, profile, b.key))
	if err := call(Request{Method: "status"}); err != nil {
		t.Fatal(err)
	}
	if err := call(Request{Method: "disconnect"}); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(b.root, bindingFile)); !os.IsNotExist(err) {
		t.Fatal("binding retained")
	}
}

func testBrowserAPI(t *testing.T, c *bridge, original []byte) {
	// Route the actual API preflight, CLI dispatch and image reply through the Go client.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	old := connectClient
	connectClient = func() (net.Conn, error) { return net.DialTimeout("tcp", l.Addr().String(), time.Second) }
	done := make(chan error, 1)
	go func() { done <- serve(l, c.handle) }()
	defer func() {
		connectClient = old
		l.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	for _, command := range []string{"status", "doctor"} {
		page, err := cli([]string{command})
		if err != nil || page["modelId"] != "gemini-nano-banana-3" || page["aspectRatio"] != "3:4" || page["count"] != float64(1) {
			t.Fatal(command, page, err)
		}
	}
	path := filepath.Join(t.TempDir(), "cli.png")
	if _, err := cli([]string{"generate", "blue boat", "-o", path}); err != nil {
		t.Fatal("CLI", err)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, original) {
		t.Fatal("CLI missing original", err)
	}
	api := &apiHandler{key: "test", generate: generateViaFlow}
	w := callAPI(api, "POST", pathGC, `{"contents":[{"parts":[{"text":"blue boat"}]}]}`, nil)
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(base64.StdEncoding.EncodeToString(original))) {
		t.Fatal(w.Code, w.Body.String())
	}
}
