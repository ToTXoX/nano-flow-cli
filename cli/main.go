package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Resolve discovery requests before starting a service, touching files or
// contacting the browser. Match whole arguments, never words inside a prompt.
func commandInfo(args []string) string {
	if len(args) == 0 {
		return usage
	}
	topic := args[0]
	if len(args) > 1 && isHelp(topic) {
		topic = args[1]
	}
	for _, arg := range args {
		if isHelp(arg) {
			switch topic {
			case "generate":
				return generateUsage
			case "api":
				return apiUsage
			default:
				return usage
			}
		}
		if isVersion(arg) {
			return "Nano Flow " + version
		}
	}
	return ""
}

func isVersion(arg string) bool {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "version", "--version", "-version", "-v", "/version":
		return true
	}
	return false
}

func isHelp(arg string) bool {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "help", "--help", "-help", "-h", "-?", "?", "/?", "/h", "/help":
		return true
	}
	return false
}

func main() {
	args := os.Args[1:]
	if info := commandInfo(args); info != "" {
		fmt.Println(info)
		return
	}
	if len(args) == 1 && args[0] == "--browser-client" {
		if err := runClient(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if args[0] == "web" {
		if err := runWeb(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if args[0] == "api" {
		if err := runAPI(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	result, err := cli(args)
	if err != nil {
		if (args[0] == "setup" || args[0] == "uninstall") && len(args) == 1 {
			fmt.Fprintln(os.Stderr, err)
		} else {
			json.NewEncoder(os.Stdout).Encode(failure(args[0], err))
		}
		os.Exit(1)
	}
	if args[0] == "uninstall" && len(args) == 1 {
		fmt.Println(result["message"])
		if result["filesPreserved"] == true {
			fmt.Println("安装目录中还有用户文件或修改过的文件，已保留。")
		}
		return
	}
	if args[0] == "setup" && len(args) == 1 {
		fmt.Printf("Nano Flow %s 已安装\n命令路径  %s\n扩展目录  %s\n", version, result["executablePath"], result["extensionPath"])
		if result["pathStatus"] == "conflict" {
			fmt.Printf("已有同名命令 %s，请使用上方完整路径。\n", result["conflictPath"])
		}
		if result["pathWarning"] != nil {
			fmt.Println(result["pathWarning"])
		}
		fmt.Println(result["message"])
		return
	}
	result["schemaVersion"] = 1
	result["success"] = true
	json.NewEncoder(os.Stdout).Encode(result)
}

func cli(args []string) (map[string]any, error) {
	if len(args) == 0 {
		return nil, errors.New(usage)
	}
	if len(args) == 1 || (len(args) == 2 && args[1] == "--json") {
		switch args[0] {
		case "doctor":
			return doctor(probeStatus()), nil
		case "capabilities":
			return capabilities(), nil
		case "setup":
			return setup()
		case "uninstall":
			return uninstall(disconnectHost)
		}
	}
	if args[0] == "start" || args[0] == "stop" {
		return control(args)
	}
	q, err := newRequest(args[0])
	if err != nil {
		return nil, err
	}
	var path string
	switch {
	case q.Method == "status" && len(args) == 1:
	case q.Method == "prepare" && (len(args) == 1 || (len(args) == 2 && args[1] == "--json")):
	case q.Method == "generate":
		path, err = q.parseGenerate(args[1:])
		if err != nil {
			return nil, err
		}
		path, err = filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		targets := []string{path}
		if q.outputMime == "" {
			targets = []string{path + ".jpg", path + ".png"}
		}
		for _, file := range targets {
			if _, err = os.Lstat(file); !os.IsNotExist(err) {
				return nil, fmt.Errorf("输出路径不可用或文件已存在，未提交：%s", file)
			}
		}
		status, err := cli([]string{"status"})
		if err != nil {
			return nil, err
		}
		if err = requireOriginal(status); err != nil {
			return nil, err
		}
		q.ExpectedProject, _ = status["projectKey"].(string)
		if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New(usage)
	}
	return dispatch(q, path, nil)
}

const updateOriginal = "当前客户端不支持原图，请停止并更新 Nano Flow。"

func requireOriginal(status map[string]any) error {
	if status["originalImages"] != true {
		return &commandError{"VERSION_MISMATCH", "UPDATE_CLIENT", "none", updateOriginal, nil}
	}
	return nil
}

func newRequest(method string) (Request, error) {
	var nonce [12]byte
	_, err := rand.Read(nonce[:])
	return Request{ID: hex.EncodeToString(nonce[:]), Method: method}, err
}

// Tests use a private loopback listener so no request reaches the user's browser.
var connectClient func() (net.Conn, error) = dialIPC

// A nil image sink uses the CLI's file writer. The HTTP adapter uses only memory.
func dispatch(q Request, path string, sink func([]byte)) (map[string]any, error) {
	conn, err := connectClient()
	if err != nil {
		return nil, &commandError{"FLOW_NOT_CONNECTED", "RUN_DOCTOR", "none", "未连接，请运行 flow doctor --json。", nil}
	}
	defer conn.Close()
	limit := deadline + 5*time.Second
	if q.Method == "status" {
		limit = 14 * time.Second
	} else if q.Method == "start" {
		limit = startTimeout + 2*time.Second
	} else if q.Method == "prepare" {
		limit = 32 * time.Second
	}
	conn.SetDeadline(time.Now().Add(limit))
	var result map[string]any
	if err = sendJSON(conn, q); err == nil {
		result, err = receive(conn, q, path, sink)
	}
	var known *commandError
	if err != nil && (q.Method == "generate" || q.Method == "generateWithOptions") && !errors.As(err, &known) {
		return nil, &commandError{"SUBMISSION_UNKNOWN", "CHECK_PROJECT", "unknown", err.Error(), nil}
	}
	return result, err
}

func receive(r io.Reader, q Request, path string, sink func([]byte)) (map[string]any, error) {
	var paths []string
	var format string
	received := 0
	count := 0
	for {
		raw, err := readFrame(r, maxFrame)
		if err != nil {
			return nil, fmt.Errorf("连接中断，请先核对项目，避免重复提交（已保存 %v）：%w", paths, err)
		}
		var reply Reply
		if err = json.Unmarshal(raw, &reply); err != nil {
			return nil, err
		}
		if reply.ID != q.ID {
			return nil, errors.New("请求 ID 不匹配")
		}
		if reply.Error == busyMessage && received == 0 {
			return nil, &commandError{"BUSY", "WAIT", "none", busyMessage, nil}
		}
		if reply.Error != "" {
			if reply.Code != "" && received == 0 {
				return nil, issue(reply.Code, reply.Action, reply.Error)
			}
			if len(paths) > 0 {
				return nil, fmt.Errorf("%s 已保存 %v", reply.Error, paths)
			}
			return nil, errors.New(reply.Error)
		}
		if q.Method == "status" || q.Method == "prepare" || q.Method == "start" {
			var status map[string]any
			if json.Unmarshal(reply.Status, &status) != nil || status == nil {
				return nil, errors.New("状态无效")
			}
			describeSelection(status, status)
			return status, nil
		}
		if reply.Count < 1 || reply.Count > 4 || (count != 0 && reply.Count != count) {
			return nil, errors.New("返回张数无效")
		}
		count = reply.Count
		if reply.Done {
			if received != count {
				return nil, errors.New("返回图片不完整，请检查项目")
			}
			if sink != nil {
				return nil, nil
			}
			return map[string]any{"path": paths[0], "paths": paths, "count": len(paths), "requestId": q.ID, "format": format}, nil
		}
		if reply.Index != received+1 || reply.Index > count {
			return nil, errors.New("图片序号无效")
		}
		if !reply.Original {
			return nil, errors.New("客户端未确认返回原图，请在项目中下载原始大小")
		}
		data, kind, err := outputImage(reply.Data, q.outputMime)
		if err != nil {
			return nil, err
		}
		received++
		if sink != nil {
			sink(data)
			continue
		}
		if received == 1 {
			format = kind
		} else if format != kind {
			format = "mixed"
		}
		ext := filepath.Ext(path)
		base := strings.TrimSuffix(path, ext)
		if ext == "" {
			ext = "." + kind
			if kind == "jpeg" {
				ext = ".jpg"
			}
		}
		if reply.Index > 1 {
			base += fmt.Sprintf("-%d", reply.Index)
		}
		target := base + ext
		if err = saveImage(target, data); err != nil {
			return nil, &commandError{"SAVE_FAILED", "RECOVER_FROM_PROJECT", "submitted", fmt.Sprintf("已生成，保存失败（已保存 %v）：%v", paths, err), paths}
		}
		paths = append(paths, target)
	}
}

// Validate the full file, preserving its exact bytes and metadata by default.
// Re-encode at the same dimensions only for an explicit format conversion.
func outputImage(data []byte, want string) ([]byte, string, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (kind != "png" && kind != "jpeg") || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || len(data) > 20<<20 {
		return nil, "", errors.New("原图格式或尺寸异常")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", err
	}
	if want == "" || want == "image/"+kind {
		return data, kind, nil
	}
	var buf bytes.Buffer
	switch want {
	case "image/png":
		err = png.Encode(&buf, img)
	case "image/jpeg":
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95})
	default:
		return nil, "", errors.New("输出格式无效")
	}
	return buf.Bytes(), strings.TrimPrefix(want, "image/"), err
}

func saveImage(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".flow-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	// Publish only complete images. A concurrent process may have taken this name.
	return os.Link(tmp.Name(), path)
}
