package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Probe only the caller-selected loopback port. Never forward environment
// credentials, use a proxy or follow redirects from an unrelated process.
func probeAPI(baseURL string) (string, string) {
	client := &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		Timeout:       1500 * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Get(baseURL + "/v1beta/models")
	if err != nil {
		return "unreachable", ""
	}
	defer resp.Body.Close()
	source := resp.Header.Get("X-Nano-Flow-Key-Source")
	if source == "temporary" || source == "FLOW_API_KEY" {
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return "running", source
		case http.StatusServiceUnavailable:
			return "paused", source
		}
	}
	return "unrecognized", ""
}

func modelList() []map[string]string {
	models := make([]map[string]string, 0, len(imageModels))
	for _, m := range imageModels {
		models = append(models, map[string]string{"id": m.Name, "displayName": m.Label, "previewAlias": m.Name + "-preview"})
	}
	return models
}

func apiInfo(baseURL, server, source string, page map[string]any) map[string]any {
	out := map[string]any{
		"schemaVersion": 1, "success": true, "version": version, "baseUrl": baseURL,
		"serverStatus": server, "running": server == "running", "authHeader": "x-goog-api-key",
		"keySource": nil, "connected": page["connected"], "modelId": nil, "modelName": nil,
		"modelFromPage": true, "models": modelList(), "aspectRatio": nil, "count": nil,
		"modelsUrl": baseURL + "/v1beta/models", "interactionsUrl": baseURL + "/v1beta/interactions",
		"ready": false, "code": page["code"], "message": page["message"], "action": page["action"],
	}
	if source != "" {
		out["keySource"] = source
	}
	id := "{model}"
	if page["connected"] == true {
		if count, ok := page["count"].(float64); ok && count >= 1 && count <= 4 && float64(int(count)) == count {
			out["count"] = count
		}
		describeSelection(out, page)
		if modelID, ok := out["modelId"].(string); ok {
			id = modelID
		}
	}
	out["generateContentUrl"] = baseURL + "/v1beta/models/" + id + ":generateContent"
	if page["ready"] == true {
		switch {
		case page["count"] != float64(1):
			out["code"], out["action"], out["message"] = "COUNT_MISMATCH", "SELECT_X1", "请在 Flow 中选择 x1。"
		case out["modelId"] == nil:
			out["code"], out["action"], out["message"] = "UNKNOWN_MODEL", "SELECT_MODEL", "请在 Flow 中选择可识别的 Nano Banana 图片模型。"
		case server == "paused":
			out["code"], out["action"], out["message"] = "API_PAUSED", "START_API", "API 已暂停，请在控制台启用或运行 flow api。"
		case server == "unrecognized":
			out["code"], out["action"], out["message"] = "API_UNRECOGNIZED", "CHECK_PORT", "无法确认服务身份，请核对端口和版本。"
		case server != "running":
			out["code"], out["action"], out["message"] = "API_UNREACHABLE", "START_API", "请启动本机 API 并核对端口。"
		default:
			out["ready"], out["message"] = true, "本机服务与网页设置已就绪。"
		}
	}
	return out
}

func printModels(w io.Writer) {
	fmt.Fprintln(w, "Model ID                       Flow 网页名称")
	for _, m := range imageModels {
		fmt.Fprintf(w, "%-30s %s\n", m.Name, m.Label)
	}
	fmt.Fprintln(w, "这些 ID 供本机兼容接口使用，也接受 -preview 后缀。实际模型由 Flow 网页选择。")
}

func printAPIInfo(w io.Writer, info map[string]any, port int) {
	fmt.Fprintln(w, "Base URL        ", info["baseUrl"])
	switch info["serverStatus"] {
	case "running":
		fmt.Fprintln(w, "API 服务         运行中")
	case "paused":
		fmt.Fprintln(w, "API 服务         已暂停，可运行 flow api 恢复")
	case "unrecognized":
		fmt.Fprintln(w, "API 服务         端口有响应，无法确认是新版 Nano Flow")
	default:
		fmt.Fprintf(w, "API 服务         未连接，请核对端口或运行 flow api --port %d\n", port)
	}
	switch info["keySource"] {
	case "temporary":
		fmt.Fprintln(w, "API Key          临时密钥，在服务终端输入 c 并回车复制")
	case "FLOW_API_KEY":
		fmt.Fprintln(w, "API Key          来自 FLOW_API_KEY，在服务终端输入 c 并回车复制")
	default:
		fmt.Fprintln(w, "API Key          启动时加 --copy-key 复制本机密钥")
	}
	fmt.Fprintln(w, "认证头          ", info["authHeader"])
	if info["connected"] == true {
		fmt.Fprintln(w, "Flow 项目        已连接")
	} else if info["code"] == "BUSY" {
		fmt.Fprintln(w, "Flow 项目        忙碌中")
	} else {
		fmt.Fprintln(w, "Flow 项目        未连接")
	}
	if info["modelId"] != nil {
		fmt.Fprintf(w, "当前 Model ID    %s  (%s)\n", info["modelId"], info["modelName"])
	} else {
		fmt.Fprintln(w, "当前 Model ID    未确认")
	}
	if info["aspectRatio"] != nil {
		fmt.Fprintln(w, "网页比例        ", info["aspectRatio"])
	}
	if info["count"] != nil {
		fmt.Fprintf(w, "网页张数         x%v\n", info["count"])
	}
	fmt.Fprintln(w, "接入检查        ", info["message"])
	fmt.Fprintln(w, "generateContent ", info["generateContentUrl"])
	fmt.Fprintln(w, "interactions    ", info["interactionsUrl"])
	fmt.Fprintln(w, "模型列表        ", info["modelsUrl"])
	fmt.Fprintln(w)
	printModels(w)
}

func runAPIQuery(args []string, w io.Writer) error {
	modelsOnly := args[0] == "models"
	flags := flag.NewFlagSet("flow api "+args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "JSON")
	port := defaultAPIPort
	if !modelsOnly {
		flags.IntVar(&port, "port", defaultAPIPort, "本机服务端口")
	}
	err := flags.Parse(args[1:])
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(w, apiUsage)
		return nil
	}
	if err != nil || flags.NArg() != 0 || port < 1 || port > 65535 {
		return errors.New(apiUsage)
	}
	if modelsOnly {
		if *asJSON {
			return json.NewEncoder(w).Encode(map[string]any{"schemaVersion": 1, "success": true, "version": version, "modelFromPage": true, "models": modelList()})
		}
		printModels(w)
		return nil
	}
	if !explicitPort(flags) {
		if active, err := existingService(launchOptions{}); err == nil {
			port = active
		}
	}
	baseURL := "http://" + localAddr(port)
	server, source := probeAPI(baseURL)
	info := apiInfo(baseURL, server, source, doctor(probeStatus()))
	if *asJSON {
		return json.NewEncoder(w).Encode(info)
	}
	printAPIInfo(w, info, port)
	return nil
}
