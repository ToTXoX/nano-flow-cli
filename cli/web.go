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
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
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
	server      *http.Server
	api         *apiHandler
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
	port := flags.Int("port", 8766, "控制台端口")
	noOpen := flags.Bool("no-open", false, "仅打印地址，不打开浏览器")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *port < 1 || *port > 65535 {
		return errors.New("用法：flow web [--port 8766] [--no-open]")
	}
	host := "127.0.0.1:" + strconv.Itoa(*port)
	if host == bridgeAddr {
		return errors.New("8768 是扩展连接端口，请指定其他控制台端口。")
	}
	l, err := net.Listen("tcp4", host)
	explicit := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			explicit = true
		}
	})
	if err != nil && !explicit {
		l, err = net.Listen("tcp4", "127.0.0.1:0")
		if err == nil {
			host = l.Addr().String()
		}
	}
	if err != nil {
		return fmt.Errorf("无法监听 %s，请用 flow web --port 指定空闲端口：%w", host, err)
	}
	defer l.Close()
	restoreClient()
	nonce, err := newRequest("")
	if err != nil {
		return err
	}
	ui := &console{host: host, token: nonce.ID, port: defaultAPIPort}
	srv := localServer(ui)
	url := "http://" + host + "/"
	fmt.Printf("Nano Flow 控制台  %s\n请保持此窗口打开。按 Ctrl+C 退出控制台及其启动的 API。\n", url)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	ui.exit = cancel
	if !*noOpen {
		go func() {
			if err := openConsole(url); err != nil {
				fmt.Println("请手动打开上方地址。")
			}
		}()
	}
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
	ui.mu.Lock()
	if ui.server != nil {
		ui.server.Close()
	}
	ui.mu.Unlock()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (ui *console) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
		Port                                      int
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
		active := ui.api != nil && ui.api.busy.Load()
		ui.mu.Unlock()
		if active {
			err = errors.New(busyMessage)
			break
		}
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
	case "/api/start", "/api/stop", "/api/copy", "/api/port":
		err = ui.manageAPI(r.URL.Path, input.Port)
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
	ui.mu.Lock()
	port, owned := ui.port, ui.server != nil
	ui.mu.Unlock()
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	server, source := probeAPI(base)
	info := apiInfo(base, server, source, page)
	info["owned"] = owned
	info["port"] = port
	return params{"page": page, "api": info}
}

func (ui *console) manageAPI(action string, port int) error {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	switch action {
	case "/api/port":
		if ui.server != nil {
			return errors.New("请先停止控制台启动的 API。")
		}
		if port < 1 || port > 65535 || ui.host == "127.0.0.1:"+strconv.Itoa(port) || "127.0.0.1:"+strconv.Itoa(port) == bridgeAddr {
			return errors.New("请选择未被控制台或扩展占用的有效端口。")
		}
		ui.port = port
	case "/api/start":
		if ui.server != nil {
			return errors.New("服务已启动。")
		}
		key := strings.TrimSpace(os.Getenv("FLOW_API_KEY"))
		temporary := key == ""
		if temporary {
			nonce, err := newRequest("")
			if err != nil {
				return err
			}
			key = "flow-" + nonce.ID
		}
		l, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(ui.port))
		if err != nil {
			return errors.New("无法启动 API，请检查端口是否已占用。")
		}
		ui.api = &apiHandler{key: key, temporary: temporary, generate: generateViaFlow}
		srv := localServer(ui.api)
		ui.server = srv
		go func() {
			_ = srv.Serve(l)
			ui.mu.Lock()
			defer ui.mu.Unlock()
			if ui.server == srv {
				ui.server = nil
				ui.api = nil
			}
		}()
	case "/api/stop":
		if ui.server == nil {
			return errors.New("只能关闭本控制台启动的 API。")
		}
		if !ui.api.busy.CompareAndSwap(false, true) {
			return errors.New(busyMessage)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		err := ui.server.Shutdown(ctx)
		ui.server = nil
		ui.api = nil
		return err
	case "/api/copy":
		if ui.api == nil {
			return errors.New("外部服务请在其终端输入 c 并回车复制。")
		}
		if err := copyAPIKey(ui.api.key); err != nil {
			return errors.New("复制失败，请检查系统剪贴板。")
		}
	default:
		return errors.New("操作无效。")
	}
	return nil
}
