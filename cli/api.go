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

func runAPI(args []string) error {
	flags := flag.NewFlagSet("flow api", flag.ContinueOnError)
	port := flags.Int("port", 8765, "仅监听 127.0.0.1 的端口")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "flow api [--port 8765]\n使用 FLOW_API_KEY 设置本机密钥，未设置时生成临时密钥。不要使用 Google 密钥。")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *port < 1 || *port > 65535 {
		return errors.New("用法：flow api [--port 8765]")
	}
	key := strings.TrimSpace(os.Getenv("FLOW_API_KEY"))
	addr := "127.0.0.1:" + strconv.Itoa(*port)
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	if key == "" {
		token, err := newRequest("")
		if err != nil {
			return err
		}
		key = "flow-" + token.ID
		fmt.Fprintln(os.Stderr, "仅本次有效的本机密钥", key)
	}
	srv := &http.Server{
		Handler:           &apiHandler{key: key, generate: generateViaFlow},
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: deadline + 40*time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	fmt.Fprintf(os.Stderr, "Flow API http://%s  已启动。使用本机密钥，按 Ctrl+C 停止。\n", addr)
	return srv.Serve(listener)
}

type imageResult struct {
	ID, Model string
	Images    [][]byte
}
type apiHandler struct {
	key      string
	busy     atomic.Bool
	generate func(context.Context, imageRequest) (imageResult, error)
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
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128<<10))
	if err != nil {
		apiError(w, 413, "INVALID_ARGUMENT", "无效请求或超过 128 KiB。")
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
		return "", "", errors.New("请打开 Flow 图片项目、关闭智能体并清空提示框。")
	}
	if status["count"] != float64(1) {
		return "", "", errors.New("API 每次只生成一张，请先在 Flow 选择 x1。")
	}
	ratio := crop.FindStringSubmatch(settings)
	if req.Ratio != "" && (len(ratio) != 3 || ratio[1]+":"+ratio[2] != req.Ratio) {
		return "", "", fmt.Errorf("请先在 Flow 将比例设为 %s，未提交。", req.Ratio)
	}
	label := strings.TrimSpace(strings.TrimPrefix(settings, "🍌"))
	if len(ratio) > 0 {
		label = strings.TrimSpace(strings.SplitN(label, ratio[0], 2)[0])
	}
	for _, m := range imageModels {
		if strings.EqualFold(label, m.Label) {
			return settings, m.Name, nil
		}
	}
	return "", "", errors.New("请先在 Flow 选择 Nano Banana 图片模型。")
}

func generateViaFlow(ctx context.Context, req imageRequest) (imageResult, error) {
	var out imageResult
	status, err := cli([]string{"status"})
	if err != nil {
		return out, err
	}
	settings, actual, err := checkSettings(status, req)
	if err != nil {
		return out, err
	}
	q, err := newRequest("generate")
	if err != nil {
		return out, err
	}
	q.Prompt = req.Prompt
	q.ExpectedSettings = settings
	out.ID = q.ID
	out.Model = actual
	if err = ctx.Err(); err != nil {
		return out, err
	}
	_, err = dispatch(q, "", func(data []byte) { out.Images = append(out.Images, data) })
	return out, err
}
