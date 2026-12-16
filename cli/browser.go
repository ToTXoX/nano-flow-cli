package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type params = map[string]any

const bridgeAddr = "127.0.0.1:8768"
const startTimeout = 26 * time.Second

func issue(code, action, message string) error {
	return &commandError{code, action, "none", message, nil}
}

var identifier = regexp.MustCompile("^[a-f0-9]{32}$")
var projectKey = regexp.MustCompile("^(?:u/[0-9]+/)?project/[a-zA-Z0-9_-]+$")

type binding struct{ Browser, Profile, Project string }
type peer struct {
	browser, profile string
	conn             *websocket.Conn
	write            sync.Mutex
	replies          chan Reply
	done             chan struct{}
}
type bridge struct {
	key, root string
	mu        sync.Mutex
	peers     map[string]*peer
	// Only accessed inside the IPC server's serialized task slot.
	bound binding
}

func proof(key, message string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(message))
	return hex.EncodeToString(h.Sum(nil))
}

func (p *peer) send(value any) error {
	p.write.Lock()
	defer p.write.Unlock()
	p.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return p.conn.WriteJSON(value)
}

// The extension must authenticate the local listener before accepting commands.
// Bind both proofs to fresh nonces and to the specific browser profile.
func (b *bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool {
		return r.Header.Get("Origin") == strings.TrimSuffix(origin, "/")
	}}
	if r.Host != bridgeAddr || r.URL.RequestURI() != "/bridge" || r.Method != "GET" {
		http.NotFound(w, r)
		return
	}
	c, err := u.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer c.Close()
	c.SetReadLimit(2048)
	c.SetReadDeadline(time.Now().Add(6 * time.Second))
	var hello struct{ Browser, Profile, Nonce, Version string }
	if c.ReadJSON(&hello) != nil || (hello.Browser != "edge" && hello.Browser != "chrome") || !identifier.MatchString(hello.Profile) || !identifier.MatchString(hello.Nonce) || hello.Version != version {
		return
	}
	challenge, err := newRequest("")
	if err != nil {
		return
	}
	p := &peer{browser: hello.Browser, profile: hello.Profile, conn: c, replies: make(chan Reply), done: make(chan struct{})}
	session := strings.Join([]string{hello.Browser, hello.Profile, hello.Nonce, challenge.ID, version}, ":")
	if p.send(params{"nonce": challenge.ID, "proof": proof(b.key, "server:"+session)}) != nil {
		return
	}
	var auth struct{ Proof string }
	if c.ReadJSON(&auth) != nil || !hmac.Equal([]byte(auth.Proof), []byte(proof(b.key, "extension:"+session))) {
		return
	}
	if p.send(params{"ready": true}) != nil {
		return
	}
	b.mu.Lock()
	old := b.peers[p.profile]
	b.peers[p.profile] = p
	b.mu.Unlock()
	if old != nil {
		old.conn.Close()
	}
	defer func() {
		b.mu.Lock()
		if b.peers[p.profile] == p {
			delete(b.peers, p.profile)
		}
		b.mu.Unlock()
		close(p.done)
	}()
	c.SetReadLimit(maxFrame)
	for {
		c.SetReadDeadline(time.Now().Add(55 * time.Second))
		kind, data, err := c.ReadMessage()
		if err != nil || kind != websocket.TextMessage {
			return
		}
		if len(data) == 4 && string(data) == "ping" {
			if p.send(params{"pong": true}) != nil {
				return
			}
			continue
		}
		var reply Reply
		if json.Unmarshal(data, &reply) != nil || reply.ID == "" {
			return
		}
		timer := time.NewTimer(5 * time.Second)
		select {
		case p.replies <- reply:
			timer.Stop()
		case <-timer.C:
			return
		}
	}
}

func (b *bridge) selectPeer(want string) (*peer, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.bound.Project != "" {
		if want != "" && want != b.bound.Browser {
			return nil, issue("BROWSER_IN_USE", "STOP", "请先断开当前项目，再切换浏览器。")
		}
		p := b.peers[b.bound.Profile]
		if p == nil || p.browser != b.bound.Browser {
			return nil, nil
		}
		return p, nil
	}
	var match *peer
	for _, p := range b.peers {
		if want != "" && p.browser != want {
			continue
		}
		if match != nil {
			return nil, issue("CHOOSE_BROWSER", "SELECT_BROWSER", "检测到多个扩展实例。请指定 Chrome 或 Edge，同一浏览器只保留一个已启用扩展的个人资料。")
		}
		match = p
	}
	return match, nil
}

func (b *bridge) handle(ctx context.Context, q Request, send func(Reply)) error {
	if q.Method == "disconnect" {
		return clearBinding(b.root, b.key)
	}
	p, err := b.selectPeer(q.Browser)
	if q.Method == "start" || q.Method == "status" && b.bound.Project != "" {
		wait := 13 * time.Second
		if q.Method == "status" {
			wait = 1500 * time.Millisecond
		}
		end := time.Now().Add(wait)
		for p == nil && err == nil && time.Now().Before(end) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
			p, err = b.selectPeer(q.Browser)
		}
	}
	if err != nil {
		return err
	}
	if p == nil {
		if b.bound.Project != "" {
			return issue("RECONNECTING", "WAIT", "等待原浏览器的扩展重新连接，请保持原 Flow 项目打开。")
		}
		return issue("EXTENSION_OFFLINE", "LOAD_EXTENSION", "等待扩展连接。请加载安装目录中的 Nano Flow 扩展，并刷新 Flow 项目页。")
	}
	if q.Method != "start" && b.bound.Project == "" {
		return issue("BIND_REQUIRED", "START", "扩展已就绪，请打开一个 Flow 项目并点击连接项目。")
	}
	if q.ExpectedProject != "" && q.ExpectedProject != b.bound.Project {
		return issue("PROJECT_CHANGED", "CHECK_PROJECT", "预检后项目已变化，未提交。")
	}
	q.ExpectedProject = b.bound.Project
	start := q.Method == "start"
	if start {
		q.Method = "status"
	}
	generating := q.Method == "generate" || q.Method == "generateWithOptions"
	interrupted := func() error {
		p.conn.Close()
		if generating {
			return errors.New("扩展连接中断，生成可能已提交。请检查项目，避免重复生成。")
		}
		return issue("RECONNECTING", "WAIT", "扩展连接中断，等待自动恢复。")
	}
	if p.send(q) != nil {
		return interrupted()
	}
	for {
		select {
		case <-ctx.Done():
			return interrupted()
		case <-p.done:
			return interrupted()
		case r := <-p.replies:
			if r.ID != q.ID {
				return interrupted()
			}
			if r.Error != "" {
				if generating {
					return errors.New(r.Error)
				}
				if r.Code == "" {
					r.Code = "PAGE_NOT_READY"
				}
				return issue(r.Code, "CHECK_PROJECT", r.Error)
			}
			if generating {
				if r.Status != nil || (!r.Original && !r.Done) {
					return interrupted()
				}
				send(r)
				if r.Done {
					return nil
				}
				continue
			}
			var status params
			if json.Unmarshal(r.Status, &status) != nil {
				return interrupted()
			}
			key, _ := status["projectKey"].(string)
			if !projectKey.MatchString(key) || q.ExpectedProject != "" && q.ExpectedProject != key {
				return issue("PROJECT_CHANGED", "CHECK_PROJECT", "项目已切换，请返回原项目。")
			}
			if start && b.bound.Project == "" {
				if status["editor"] != true {
					return issue("PAGE_NOT_READY", "CHECK_PROJECT", "项目编辑器尚未就绪，请等待加载后再连接。")
				}
				selected := binding{p.browser, p.profile, key}
				if err := saveBinding(b.root, b.key, selected); err != nil {
					return err
				}
				b.bound = selected
			}
			status["browser"], status["version"] = p.browser, version
			r.Status, err = json.Marshal(status)
			if err != nil {
				return err
			}
			send(r)
			return nil
		}
	}
}
