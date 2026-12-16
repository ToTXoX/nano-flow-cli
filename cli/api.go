package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const defaultAPIPort = 8765
const apiUsage = `flow api [--port 8765] [--copy-key]   启动前台服务，可选复制本机密钥
flow api info [--port 8765] [--json]  查询服务、当前模型和接入参数
flow api models [--json]              离线列出本机兼容的 Model ID

使用 FLOW_API_KEY 设置本机密钥，未设置时生成临时密钥。不要使用 Google 密钥。`

func runAPI(args []string) error {
	if len(args) > 0 && (args[0] == "models" || args[0] == "info" || args[0] == "config") {
		return runAPIQuery(args, os.Stdout)
	}
	flags := flag.NewFlagSet("flow api", flag.ContinueOnError)
	port := flags.Int("port", defaultAPIPort, "仅监听 127.0.0.1 的端口")
	copyKey := flags.Bool("copy-key", false, "将本机 API 密钥复制到系统剪贴板")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), apiUsage)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *port < 1 || *port > 65535 {
		return errors.New(apiUsage)
	}
	key := strings.TrimSpace(os.Getenv("FLOW_API_KEY"))
	addr := "127.0.0.1:" + strconv.Itoa(*port)
	if addr == bridgeAddr {
		return errors.New("8768 是扩展连接端口，请指定其他 API 端口。")
	}
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	restoreClient()
	temporary := key == ""
	if temporary {
		token, err := newRequest("")
		if err != nil {
			return err
		}
		key = "flow-" + token.ID
		if !*copyKey {
			fmt.Fprintln(os.Stderr, "仅本次有效的本机密钥", key)
		}
	}
	if *copyKey {
		if err := copyAPIKey(key); err != nil {
			return fmt.Errorf("复制本机密钥失败，服务未启动：%w", err)
		}
		fmt.Fprintln(os.Stderr, "本机 API 密钥已复制到系统剪贴板。")
	}
	if info, err := os.Stdin.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
		fmt.Fprintln(os.Stderr, "在此终端输入 c 并回车可复制本机 API 密钥。")
		go handleKeyCopy(os.Stdin, os.Stderr, key, copyAPIKey)
	}
	srv := localServer(&apiHandler{key: key, temporary: temporary, generate: generateViaFlow})
	fmt.Fprintf(os.Stderr, "Flow API 已启动，按 Ctrl+C 停止。\nBase URL   http://%s\n认证头     x-goog-api-key\n另开终端运行 flow api info --port %d 查看当前模型，或运行 flow api models 列出所有 Model ID。\n", addr, *port)
	return srv.Serve(listener)
}

type imageResult struct {
	ID, Model string
	Images    [][]byte
}
type apiHandler struct {
	key       string
	temporary bool
	busy      atomic.Bool
	generate  func(context.Context, imageRequest) (imageResult, error)
}

func respond(w http.ResponseWriter, code int, data any) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(data)
}

func apiError(w http.ResponseWriter, code int, status, message string) {
	respond(w, code, map[string]any{"error": map[string]any{"code": code, "status": status, "message": message}})
}

func (h *apiHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if (host != "127.0.0.1" && host != "localhost") || r.Header.Get("Origin") != "" {
		apiError(w, 403, "PERMISSION_DENIED", "仅支持本机程序调用。")
		return
	}
	key := r.Header.Get("x-goog-api-key")
	if key == "" {
		key = r.URL.Query().Get("key")
	}
	if h.key == "" || subtle.ConstantTimeCompare([]byte(key), []byte(h.key)) != 1 {
		// Discovery never sends a key, including to an unrelated service on this port.
		if r.Method == http.MethodGet && r.URL.Path == "/v1beta/models" {
			source := "FLOW_API_KEY"
			if h.temporary {
				source = "temporary"
			}
			w.Header().Set("X-Nano-Flow-Key-Source", source)
		}
		apiError(w, 401, "UNAUTHENTICATED", "请设置本机 Flow API 密钥。")
		return
	}
	version, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if version != "v1" && version != "v1beta" {
		apiError(w, 404, "NOT_FOUND", "未知 API 版本。")
		return
	}
	if r.Method == http.MethodGet && path == "models" {
		var models []any
		for _, m := range imageModels {
			models = append(models, m.description())
		}
		respond(w, 200, map[string]any{"models": models})
		return
	}
	interactions := path == "interactions"
	var model string
	if !interactions {
		name, ok := strings.CutPrefix(path, "models/")
		if !ok {
			apiError(w, 404, "NOT_FOUND", "不支持此接口。")
			return
		}
		if r.Method == http.MethodGet && findModel(name) != nil {
			respond(w, 200, findModel(name).description())
			return
		}
		model, ok = strings.CutSuffix(name, ":generateContent")
		if !ok || findModel(model) == nil {
			apiError(w, 404, "NOT_FOUND", "未知模型或方法。请查询 /v1beta/models。")
			return
		}
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		apiError(w, 405, "INVALID_ARGUMENT", "请使用 POST。")
		return
	}
	if r.URL.Query().Get("alt") == "sse" {
		apiError(w, 400, "INVALID_ARGUMENT", "不支持流式生成。")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		apiError(w, 413, "INVALID_ARGUMENT", "无效请求或超过 18 MiB。")
		return
	}
	req, err := parseImageRequest(body, model)
	if err != nil {
		apiError(w, 400, "INVALID_ARGUMENT", err.Error())
		return
	}
	if !h.busy.CompareAndSwap(false, true) {
		apiError(w, 409, "ABORTED", "已有生成任务，请等待完成。")
		return
	}
	defer h.busy.Store(false)
	result, err := h.generate(r.Context(), req)
	if err != nil {
		// Do not invite automatic SDK retries after Flow may have accepted a job.
		apiError(w, 400, "FAILED_PRECONDITION", err.Error())
		return
	}
	w.Header().Set("X-Flow-Model", result.Model)
	if req.Model != result.Model {
		w.Header().Set("X-Flow-Requested-Model", req.Model)
	}
	respond(w, 200, result.response(interactions, r.Header.Get("Api-Revision")))
}

var crop = regexp.MustCompile(`(?:crop_|aspect_ratio_)?([0-9]+)\s*[_:：/]\s*([0-9]+)`)

func checkSettings(status map[string]any, req imageRequest) (string, string, error) {
	settings, _ := status["settings"].(string)
	if status["directMode"] != true || status["editor"] != true || status["submit"] != true || status["draft"] != false {
		return "", "", errors.New("无法确认直接生图模式，请检查项目、提示框和客户端版本。")
	}
	if status["count"] != float64(1) {
		return "", "", errors.New("API 每次只生成一张，请先在 Flow 选择 x1。")
	}
	if err := validateOptions(req.Ratio, req.References); err != nil {
		return "", "", err
	}
	model, _ := pageModel(settings)
	if model == nil {
		return "", "", errors.New("请先在 Flow 选择 Nano Banana 图片模型。")
	}
	return settings, model.Name, nil
}

func pageModel(settings string) (*imageModel, string) {
	label := strings.TrimSpace(strings.TrimPrefix(settings, "🍌"))
	aspect := ""
	label = strings.Replace(label, "crop_square", "crop_1_1", 1)
	if ratio := crop.FindStringSubmatch(label); len(ratio) == 3 {
		label = strings.TrimSpace(strings.SplitN(label, ratio[0], 2)[0])
		aspect = ratio[1] + ":" + ratio[2]
	}
	for i := range imageModels {
		if strings.EqualFold(label, imageModels[i].Label) {
			return &imageModels[i], aspect
		}
	}
	return nil, aspect
}

// Read-only discovery stays separate from generation. The agent composer
// hides model, aspect ratio and count until the client switches modes.
func generationSettings(ctx context.Context, req imageRequest, run func([]string) (map[string]any, error)) (string, string, error) {
	status, err := run([]string{"status"})
	if err != nil {
		return "", "", err
	}
	if err := requireOriginal(status); err != nil {
		return "", "", err
	}
	if status["canPrepare"] == true && status["draft"] == false {
		if err := ctx.Err(); err != nil {
			return "", "", err
		}
		status, err = run([]string{"prepare"})
		if err != nil {
			return "", "", err
		}
	}
	return checkSettings(status, req)
}

func generateViaFlow(ctx context.Context, req imageRequest) (imageResult, error) {
	var out imageResult
	var project string
	settings, actual, err := generationSettings(ctx, req, func(args []string) (params, error) {
		page, err := cli(args)
		if err == nil {
			key, _ := page["projectKey"].(string)
			if project != "" && project != key {
				return nil, errors.New("预检期间项目已变化，未提交。")
			}
			project = key
		}
		return page, err
	})
	if err != nil {
		return out, err
	}
	q, err := newRequest("generate")
	if err != nil {
		return out, err
	}
	q.ExpectedProject = project
	q.Prompt = req.Prompt
	q.outputMime = req.OutputMime
	q.setOptions(req.Ratio, req.References)
	q.ExpectedSettings = settings
	out.ID = q.ID
	out.Model = actual
	if err = ctx.Err(); err != nil {
		return out, err
	}
	_, err = dispatch(q, "", func(data []byte) { out.Images = append(out.Images, data) })
	return out, err
}

func localServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: deadline + 40*time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
	}
}
