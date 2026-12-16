package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Use only a disposable, empty profile and a localhost fixture. No Google
// pages, authentication, user data or production pairing key are involved.
func TestExtensionBrowser(t *testing.T) {
	name := os.Getenv("NANO_FLOW_EXTENSION_TEST")
	if name != "edge" && name != "chrome" {
		t.Skip("opt in with a test browser supporting unpacked extensions")
	}
	b, url := testBridge(t)
	pic := sampleReference(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><meta charset=utf-8>
<flow-rich-text-editor><div class="ProseMirror" role="textbox" contenteditable="true"></div></flow-rich-text-editor>
<flow-agent-mode-switch><button aria-pressed="false">mode</button></flow-agent-mode-switch>
<button class="settings-trigger-button">Nano Banana 3 crop_1_1 x1</button>
<button type="submit" class="generate-icon-button">Generate</button>
<div class="cdk-overlay-container"></div>
<script>
const image = 'data:image/png;base64,`, base64.StdEncoding.EncodeToString(pic), `'
const field=document.querySelector('.ProseMirror')
const overlay=document.querySelector('.cdk-overlay-container')
function menu(title,action){
 const btn=document.createElement('button')
 btn.role='menuitem'
 btn.textContent=title
 btn.onclick=action
 overlay.replaceChildren(btn)
}
let serial=0
document.querySelector('button[type=submit]').onclick=async e=>{
 if (!e.isTrusted||field.innerText.trim()!=='blue boat') throw Error('bad input')
 const tile=document.createElement('flow-grid-tile-container')
 tile.setAttribute('aria-label',field.innerText)
 field.textContent=''
 const prefix='abcd123'+(++serial)
 tile.innerHTML='<flow-image-tile><img data-media-id="'+prefix+'-foo"></flow-image-tile><button class="mat-mdc-menu-trigger">More</button>'
 tile.querySelector('img').src=image
 const blob=await (await fetch(image)).blob()
 tile.querySelector('button').onclick=()=>menu('Download',()=>menu('Original size',()=>{
  const a=document.createElement('a')
  a.href=URL.createObjectURL(blob)
  a.download='output_'+prefix+'.png'
  a.click()
  URL.revokeObjectURL(a.href)
  overlay.replaceChildren()
 }))
 document.body.append(tile)
}
</script>`)
	}))
	defer server.Close()

	path := filepath.Dir(fixture(t))
	key, _ := json.Marshal(b.key)
	if err := os.WriteFile(filepath.Join(path, pairAsset), key, 0600); err != nil {
		t.Fatal(err)
	}
	ext := filepath.Join(path, "extension")
	for _, file := range []string{"manifest.json", "background.js", "content.js"} {
		dst := filepath.Join(ext, file)
		src, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.ReplaceAll(string(src), "ws://"+bridgeAddr+"/bridge", url)
		s = strings.ReplaceAll(s, "https://flow.google.com/*", "http://127.0.0.1/*")
		s = strings.ReplaceAll(s, "https://flow.google.com", server.URL)
		s = strings.ReplaceAll(s, `https:\/\/flow\.google\.com`, strings.ReplaceAll(regexp.QuoteMeta(server.URL), "/", `\/`))
		if err = os.WriteFile(dst, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
	defer cancel()
	home := server.URL + "/u/1/project/boat"
	dir := t.TempDir()
	// Navigate the disposable tab explicitly once it exists. Chrome for Testing
	// can leave the initial command-line navigation pending during startup.
	launch := func() func() {
		if name == "edge" {
			return startTestBrowser(t, ctx, dir, name, home, "--load-extension="+ext)
		}
		stop := startTestBrowser(t, ctx, dir, name, "about:blank", "--load-extension="+ext)
		for i := 0; i < 20; i++ {
			pause(ctx)
			driver, e := openCDP(ctx, browserEndpoint(dir))
			if e != nil {
				continue
			}
			tabs, e := driver.tabs(ctx)
			if e != nil || len(tabs) != 1 || tabs[0].URL != "about:blank" {
				driver.close()
				continue
			}
			sess, e := driver.attach(ctx, tabs[0])
			if e != nil {
				t.Fatal(e)
			}
			var result struct{ ErrorText string }
			err := sess.call(ctx, sess.id, "Page.navigate", params{"url": home}, &result)
			if err != nil || result.ErrorText != "" {
				t.Fatal("navigate fixture", err, result.ErrorText)
			}
			sess.detach()
			driver.close()
			return stop
		}
		t.Fatal("no fixture")
		return stop
	}
	stopBrowser := launch()
	call := func(method string) error {
		q, _ := newRequest(method)
		return b.handle(ctx, q, func(Reply) {})
	}
	// The extension can authenticate before the first navigation commits.
	for attempt := 0; ; attempt++ {
		err := call("start")
		if err == nil {
			break
		}
		code := diagnose(nil, err)["code"]
		if (code != "PAGE_NOT_READY" && code != "PROJECT_REQUIRED") || attempt >= 18 || !pause(ctx) {
			t.Fatal("extension activation", err)
		}
	}
	first, _ := b.selectPeer("")
	if first == nil || first.browser != name {
		t.Fatal("wrong browser")
	}
	if os.Getenv("NANO_FLOW_IDLE_TEST") == "1" {
		time.Sleep(39 * time.Second)
		if same, _ := b.selectPeer(""); same != first || call("status") != nil {
			t.Fatal("heartbeat lost")
		}
	}
	first.conn.Close()
	for i := 0; i < 45 && pause(ctx); i++ {
		if next, _ := b.selectPeer(""); next != nil && next != first {
			break
		}
	}
	if err := call("status"); err != nil {
		t.Fatal("reconnect", err)
	}
	testBrowserAPI(t, b, pic)
	if os.Getenv("NANO_FLOW_RESTART_TEST") == "1" {
		stopBrowser()
		launch()
		var last error
		for i := 0; i < 5; i++ {
			last = call("status")
			if last == nil {
				break
			}
			pause(ctx)
		}
		if last != nil {
			t.Fatal("restart", last)
		}
	}
	client, err := openCDP(ctx, browserEndpoint(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer client.close()
	tabs, err := client.tabs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, tab := range tabs {
		if tab.URL != home {
			continue
		}
		s, err := client.attach(ctx, tab)
		if err != nil {
			t.Fatal(err)
		}
		defer s.detach()
		if err = s.eval(ctx, 0, "history.pushState({},'',location.pathname+'/edit/test')", nil); err != nil {
			t.Fatal(err)
		}
		if err = call("status"); diagnose(nil, err)["code"] != "PROJECT_DETAIL" {
			t.Fatal("detail", err)
		}
		if err = s.eval(ctx, 0, "history.back()", nil); err != nil {
			t.Fatal(err)
		}
		pause(ctx)
		if err = call("status"); err != nil {
			t.Fatal("back", err)
		}
		if err = s.call(ctx, s.id, "Page.reload", nil, nil); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 10 && pause(ctx); i++ {
			if err = call("status"); err == nil {
				return
			}
		}
		t.Fatal("reload", err)
	}
	t.Fatal("missing test project")
}
