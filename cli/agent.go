package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const version = "0.8.4"
const generateUsage = `flow generate "prompt" [--ratio 9:16] [--reference photo.png] [-o result.png]
flow generate --prompt "prompt" [options]

  --prompt TEXT               Explicit prompt. Use --prompt=TEXT for literal flags or help.
  --ratio, --aspect-ratio     Image aspect ratio, e.g. 16:9
  --reference, --ref FILE     Reference image (repeat up to 4 times)
  -o, --output FILE           Save as JPEG or PNG. Omit to keep the original.
  -h, --help                  Show this help offline

Generation uses the current Flow settings and may cost credits.`

const usage = `Nano Flow · local Google Flow image generation

  flow help [command]         Show help offline, also available with -h or --help
  flow setup --json           Install this bundle for the current user
  flow uninstall [--json]     Disconnect and remove this user's Nano Flow installation
  flow web [--port 8765] [--no-open]   Start or reuse the shared console and API
  flow start [--browser chrome|edge]   Connect to an open Flow project
  flow stop                   Disconnect without closing any tabs
  flow doctor --json          Check ready, code and action before generation
  flow capabilities --json    Discover commands, formats and API offline
  flow status                 Read the connected project's settings
  flow prepare --json         Switch to direct image mode without generating
  flow generate "prompt" [--ratio 9:16] [--reference photo.png] [-o result.png]
  flow generate --prompt "prompt" [options]
  flow api [--port 8765] [--copy-key]   Start or resume the shared API and optionally copy its key
  flow api info [--port 8765] [--json]  Show API settings and the current model
  flow api models [--json]    List supported local model IDs offline
  flow --version

Load the extensionPath returned by flow setup in Chrome or Edge. Open one
Flow project, then run flow start. Disconnect with flow stop.
Omit -o for the original JPEG or PNG. An explicit extension selects the format.
Generation uses the current page settings including count and may cost
credits. Check the project before retrying an interrupted request.`

type commandError struct {
	code, action, submission, message string
	paths                             []string
}

func (e *commandError) Error() string { return e.message }

func failure(command string, err error) map[string]any {
	var e *commandError
	if !errors.As(err, &e) {
		e = &commandError{"INVALID_ARGUMENT", "CHECK_ARGUMENTS", "none", err.Error(), nil}
		switch command {
		case "setup":
			e.code, e.action = "INSTALL_FAILED", "CHECK_INSTALLATION"
		case "uninstall":
			e.code, e.action = "UNINSTALL_FAILED", "CHECK_INSTALLATION"
		case "prepare":
			e.code, e.action = "PREPARE_FAILED", "CHECK_SETTINGS"
		case "start", "stop":
			e.code, e.action = "CLIENT_FAILED", "RUN_DOCTOR"
		case "status":
			e.code, e.action = "STATUS_FAILED", "RUN_DOCTOR"
		}
	}
	out := map[string]any{"schemaVersion": 1, "success": false, "error": e.message, "code": e.code,
		"action": e.action, "submission": e.submission, "retryable": false}
	if len(e.paths) > 0 {
		out["paths"] = e.paths
	}
	return out
}

func capabilities() map[string]any {
	names := []string{}
	for _, m := range imageModels {
		names = append(names, m.Name)
	}
	return map[string]any{
		"version": version, "os": runtime.GOOS, "arch": runtime.GOARCH,
		"commands": []string{"setup", "uninstall", "doctor", "capabilities", "status", "prepare", "generate", "api", "web", "start", "stop"},
		"browser":  params{"names": []string{"chrome", "edge"}, "transport": "extensionWebSocket", "existingSession": true, "requiresExtension": true, "autoReconnect": true},
		"generate": map[string]any{"usage": `flow generate --prompt "prompt" [--ratio 9:16] [--reference photo.png] [-o file.png]`, "flags": generateFlags, "maxReferences": maxReferences, "maxReferenceBytes": maxReferenceBytes,
			"format": "original", "formats": []string{"jpeg", "png"}, "countFromPage": true, "maxCount": 4, "maxPromptLength": 10000, "autoRetry": false},
		"api": map[string]any{"foreground": true, "singleInstance": true, "sharedConsole": true, "queries": []string{"info", "config", "models"}, "defaultURL": "http://127.0.0.1:8765", "versions": []string{"v1", "v1beta"},
			"methods": []string{"generateContent", "interactions", "models.list", "models.get"}, "modelAliases": names, "modelFromPage": true, "count": 1},
	}
}

func manifestHost(file string) string {
	var m struct {
		Name, Path, Type string
		Origins          []string `json:"allowed_origins"`
	}
	data, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(data, &m) != nil || m.Name != hostName || m.Type != "stdio" ||
		len(m.Origins) != 1 || m.Origins[0] != origin || !filepath.IsAbs(m.Path) {
		return ""
	}
	return m.Path
}

func isProgram(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0111 != 0)
}

func probeStatus() (map[string]any, error) { return cli([]string{"status"}) }

func doctor(status map[string]any, err error) map[string]any {
	root, _ := installRoot()
	out := diagnose(status, err)
	if root != "" && managed(root) {
		for k, v := range locations(root) {
			out[k] = v
		}
		out["installed"] = isProgram(stableExe(root))
		if record, err := readReceipt(root); err == nil && record != nil {
			installed := record.Version
			// Older receipts track a versioned executable but lack a version field.
			if installed == "" {
				hash := record.Files[filepath.Join("bin", programName())]
				for file, sum := range record.Files {
					dir := filepath.Dir(file)
					if hash != "" && hash == sum && filepath.Dir(dir) == "versions" && filepath.Base(file) == programName() && versionDir.MatchString(filepath.Base(dir)) {
						installed = filepath.Base(dir)
					}
				}
			}
			out["installedVersion"] = installed
			out["updateRequired"] = installed != version
		}
	}
	return out
}

func diagnose(status params, err error) params {
	connected := status["connected"] == true
	out := params{"version": version, "installed": false, "connected": connected, "ready": false}
	if connected {
		for _, k := range []string{"project", "projectKey", "browser", "settings", "count", "busy", "draft", "originalImages", "autoSubmit", "directMode", "canPrepare", "editor", "submit"} {
			out[k] = status[k]
		}
		describeSelection(out, status)
	}
	v, _ := status["version"].(string)
	count, _ := status["count"].(float64)
	settings, _ := status["settings"].(string)
	var ce *commandError
	set := func(code, action, message string) {
		out["code"], out["action"], out["message"] = code, action, message
	}
	switch {
	case errors.As(err, &ce) && ce.code == "BUSY" || status["busy"] == true:
		set("BUSY", "WAIT", busyMessage)
	case errors.As(err, &ce) && ce.code != "FLOW_NOT_CONNECTED":
		set(ce.code, ce.action, ce.message)
	case err != nil && ce == nil && !errors.Is(err, os.ErrNotExist):
		set("BROWSER_UNAVAILABLE", "CHECK_BROWSER", err.Error())
	case !connected:
		set("FLOW_NOT_CONNECTED", "START", "请在 Chrome 或 Edge 加载安装目录中的扩展，打开 Flow 项目并运行 flow start。")
	case v != version || status["autoSubmit"] != true || status["originalImages"] != true:
		set("VERSION_MISMATCH", "UPDATE_CLIENT", updateOriginal)
	case status["draft"] == true:
		set("DRAFT_PRESENT", "RESOLVE_DRAFT", "提示框中有草稿或参考素材，请先处理。")
	case status["canPrepare"] == true:
		set("MODE_SWITCH_REQUIRED", "PREPARE_IMAGE", "生成前会自动切换到直接生图模式。可用 flow prepare --json 提前切换并查看图片设置。")
	case status["directMode"] != true || status["editor"] != true || status["submit"] != true || status["draft"] != false ||
		strings.TrimSpace(settings) == "" || count < 1 || count > 4 || float64(int(count)) != count:
		set("SETTINGS_UNAVAILABLE", "CHECK_SETTINGS", "请进入所有媒体，检查模式开关、提示框和图片张数。")
	default:
		out["ready"] = true
		set("READY", "NONE", "已连接，请按当前网页设置核对项目和张数。")
	}
	return out
}
