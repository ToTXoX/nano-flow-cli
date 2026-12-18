package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

//go:embed web/*
var webFiles embed.FS

type console struct {
	host, token string
	working     atomic.Bool
	exit        context.CancelFunc
	mu          sync.Mutex
	closing     bool
	api         apiHandler
	port        int
}

func openConsole(url string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("/usr/bin/open", url).Run()
	}
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(root) {
		return errors.New("无法找到系统浏览器入口")
	}
	return exec.Command(filepath.Join(root, "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", url).Run()
}

func runWeb(args []string) error {
	flags := flag.NewFlagSet("flow web", flag.ContinueOnError)
	port := flags.Int("port", defaultAPIPort, "控制台和 API 端口")
	noOpen := flags.Bool("no-open", false, "仅打印地址，不打开浏览器")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *port < 1 || *port > 65535 {
		return errors.New("用法：flow web [--port 8765] [--no-open]")
	}
	return runService(launchOptions{port: *port, explicit: explicitPort(flags), open: !*noOpen})
}

func runService(opts launchOptions) error {
	l, owner, actual, err := listenService(opts)
	if err != nil {
		return err
	}
	host := localAddr(actual)
	url := "http://" + host + "/"
	if l == nil {
		fmt.Println("Nano Flow 已在运行，复用", url)
		if opts.copyKey {
			fmt.Println("本机 API 密钥已复制到系统剪贴板。")
		}
		if opts.open {
			return openConsole(url)
		}
		return nil
	}
	defer owner.Close()
	defer l.Close()
	nonce, err := newRequest("")
	if err != nil {
		return err
	}
	ui := &console{host: host, token: nonce.ID, port: actual}
	ui.api.generate = generateViaFlow
	if err = ui.api.initKey(opts); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	ui.exit = cancel
	srv := localServer(ui)
	go ui.advertise(owner)
	fmt.Printf("Nano Flow 控制台和 API  %s\n请保持此窗口打开。按 Ctrl+C 退出服务。\n", url)
	if opts.open {
		go func() {
			if err := openConsole(url); err != nil {
				fmt.Println("请手动打开上方地址。")
			}
		}()
	}
	go restoreClient()
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		stop, finish := context.WithTimeout(context.Background(), 4*time.Second)
		defer finish()
		_ = srv.Shutdown(stop)
		close(done)
	}()
	err = srv.Serve(l)
	cancel()
	<-done
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (ui *console) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/v1/") || strings.HasPrefix(r.URL.Path, "/v1beta/") {
		ui.api.ServeHTTP(w, r)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'none'")
	if r.Host != ui.host {
		http.Error(w, "Forbidden", 403)
		return
	}
	if r.Method == "GET" {
		name := r.URL.Path
		mime := map[string]string{"/": "text/html; charset=utf-8", "/app.css": "text/css", "/app.js": "text/javascript", "/boat.svg": "image/svg+xml", "/lake.svg": "image/svg+xml"}[name]
		if mime == "" {
			http.NotFound(w, r)
			return
		}
		if name == "/" {
			name = "/index.html"
		}
		data, err := webFiles.ReadFile("web" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if name == "/index.html" {
			data = bytes.Replace(data, []byte("{{nonce}}"), []byte(ui.token), 1)
		}
		h.Set("Content-Type", mime)
		w.Write(data)
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != "http://"+ui.host || r.Header.Get("Content-Type") != "application/json" || ui.token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Nano-Flow")), []byte(ui.token)) != 1 {
		http.Error(w, "Forbidden", 403)
		return
	}
	h.Set("Content-Type", "application/json; charset=utf-8")
	var input struct {
		Browser, Prompt, Ratio, Project, Settings string
		References                                []reference
	}
	limit := int64(2048)
	if r.URL.Path == "/generate" {
		limit = maxRequestBytes
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil || !json.Valid(body) || decodeStrict(body, &input) != nil {
		respond(w, 400, params{"error": "请求无效或文件过大。"})
		return
	}
	if !ui.working.CompareAndSwap(false, true) {
		respond(w, 409, params{"error": "控制台正在执行操作，请稍后再试。"})
		return
	}
	defer ui.working.Store(false)
	var result params
	switch r.URL.Path {
	case "/exit":
		if ui.exit == nil {
			err = errors.New("无法退出当前会话。")
			break
		}
		ui.mu.Lock()
		if !ui.api.busy.CompareAndSwap(false, true) {
			ui.mu.Unlock()
			err = errors.New(busyMessage)
			break
		}
		ui.closing = true
		ui.api.paused.Store(true)
		ui.mu.Unlock()
		ui.exit()
	case "/state":
		result = ui.state()
	case "/start":
		args := []string{"start"}
		if input.Browser != "" {
			args = append(args, "--browser", input.Browser)
		}
		result, err = control(args)
	case "/stop", "/prepare":
		result, err = cli([]string{r.URL.Path[1:]})
	case "/api/start", "/api/stop", "/api/copy":
		err = ui.manageAPI(r.URL.Path)
	case "/generate":
		prompt := strings.TrimSpace(input.Prompt)
		if prompt == "" || utf8.RuneCountInString(prompt) > 10000 || input.Project == "" || input.Settings == "" {
			err = errors.New("请连接项目，确认图片设置并输入提示词。")
			break
		}
		if err = validateOptions(input.Ratio, input.References); err != nil {
			break
		}
		var page params
		page, err = probeStatus()
		if err != nil {
			break
		}
		if page["projectKey"] != input.Project || page["settings"] != input.Settings || page["count"] != float64(1) || page["draft"] != false || page["directMode"] != true || page["originalImages"] != true {
			err = errors.New("项目、草稿或图片设置已变化。请确认直接生图模式与 x1 后刷新。")
			break
		}
		var q Request
		q, err = newRequest("generate")
		if err != nil {
			break
		}
		q.Prompt, q.ExpectedProject, q.ExpectedSettings = prompt, input.Project, input.Settings
		q.setOptions(input.Ratio, input.References)
		var image []byte
		_, err = dispatch(q, "", func(data []byte) { image = data })
		if err == nil && len(image) > 0 {
			h.Set("Content-Type", http.DetectContentType(image))
			h.Set("X-Request-ID", q.ID)
			w.Write(image)
			return
		}
		if err == nil {
			err = errors.New("未收到原图，请检查项目，避免重复生成。")
		}
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		respond(w, 400, params{"error": err.Error()})
		return
	}
	if result == nil {
		result = params{"success": true}
	}
	respond(w, 200, result)
}

func (ui *console) state() params {
	page := doctor(probeStatus())
	server := "running"
	if ui.api.paused.Load() {
		server = "paused"
	}
	info := apiInfo("http://"+ui.host, server, ui.api.keySource(), page)
	info["owned"] = true
	info["port"] = ui.port
	return params{"page": page, "api": info}
}

func (ui *console) manageAPI(action string) error {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	if ui.closing {
		return errors.New("服务正在退出。")
	}
	switch action {
	case "/api/start":
		ui.api.paused.Store(false)
	case "/api/stop":
		if !ui.api.busy.CompareAndSwap(false, true) {
			return errors.New(busyMessage)
		}
		ui.api.paused.Store(true)
		ui.api.busy.Store(false)
	case "/api/copy":
		if err := copyAPIKey(ui.api.key); err != nil {
			return errors.New("复制失败，请检查系统剪贴板。")
		}
	default:
		return errors.New("操作无效。")
	}
	return nil
}
