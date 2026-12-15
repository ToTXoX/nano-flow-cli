package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelDiscovery(t *testing.T) {
	t.Setenv("FLOW_API_KEY", "secret-for-test")
	var out bytes.Buffer
	if err := runAPIQuery([]string{"models", "--json"}, &out); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Success bool
		Models  []struct{ ID, DisplayName, PreviewAlias string }
	}
	if json.Unmarshal(out.Bytes(), &result) != nil || !result.Success || len(result.Models) != len(imageModels) || strings.Contains(out.String(), "secret-for-test") {
		t.Fatal(out.String())
	}
	for _, m := range result.Models {
		if findModel(m.ID) == nil || findModel(m.ID) != findModel(m.PreviewAlias) || findModel(m.ID).Label != m.DisplayName {
			t.Fatal(m)
		}
		page := map[string]any{"ready": true, "connected": true, "code": "READY", "settings": "🍌 " + m.DisplayName + " crop_16_9 x1", "count": float64(1)}
		info := apiInfo("http://127.0.0.1:8877", "running", "temporary", page)
		if info["ready"] != true || info["modelId"] != m.ID || info["aspectRatio"] != "16:9" ||
			info["generateContentUrl"] != "http://127.0.0.1:8877/v1beta/models/"+m.ID+":generateContent" {
			t.Fatal(info)
		}
		out.Reset()
		printAPIInfo(&out, info, 8877)
		if !strings.Contains(out.String(), m.ID) || strings.Contains(out.String(), "secret-for-test") {
			t.Fatal(out.String())
		}
	}
	for _, args := range [][]string{{"models", "extra"}, {"info", "--port", "0"}, {"info", "--port", "65536"}, {"info", "--bad"}} {
		if runAPIQuery(args, &out) == nil {
			t.Fatal("accepted invalid arguments", args)
		}
	}
}

func TestAPIInfoReadiness(t *testing.T) {
	page := map[string]any{"ready": true, "connected": true, "settings": "Nano Banana Pro crop_1_1 x2", "count": float64(2)}
	check := func(state string, code string, id any) map[string]any {
		t.Helper()
		result := apiInfo("http://127.0.0.1:8765", state, "", page)
		if result["code"] != code || result["modelId"] != id || result["ready"] != false {
			t.Fatal(result)
		}
		return result
	}
	check("running", "COUNT_MISMATCH", "gemini-3-pro-image")
	page["count"] = float64(1)
	check("unreachable", "API_UNREACHABLE", "gemini-3-pro-image")
	check("unrecognized", "API_UNRECOGNIZED", "gemini-3-pro-image")
	page["settings"] = "Other crop_16_9 x1"
	check("running", "UNKNOWN_MODEL", nil)
	page["ready"], page["code"], page["count"], page["settings"] = false, "SETTINGS_UNAVAILABLE", float64(0), ""
	if result := check("running", "SETTINGS_UNAVAILABLE", nil); result["count"] != nil {
		t.Fatal(result)
	}
	page["connected"], page["code"] = false, "FLOW_NOT_CONNECTED"
	check("running", "FLOW_NOT_CONNECTED", nil)
}

func TestLocalAPIProbe(t *testing.T) {
	t.Setenv("FLOW_API_KEY", "never-send-me")
	for _, temporary := range []bool{true, false} {
		srv := httptest.NewServer(&apiHandler{key: "never-send-me", temporary: temporary})
		state, source := probeAPI(srv.URL)
		srv.Close()
		if state != "running" || temporary != (source == "temporary") || (!temporary && source != "FLOW_API_KEY") {
			t.Fatal(state, source)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1beta/models" || r.URL.RawQuery != "" || r.Header.Get("x-goog-api-key") != "" {
			t.Error("unexpected request", r.URL)
		}
		http.Redirect(w, r, "/redirect", http.StatusFound)
	}))
	if state, source := probeAPI(srv.URL); state != "unrecognized" || source != "" {
		t.Fatal(state, source)
	}
	srv.Close()
	if state, _ := probeAPI(srv.URL); state != "unreachable" {
		t.Fatal(state)
	}
}

func TestKeyCopyRequiresExplicitCommand(t *testing.T) {
	const secret = "test-only-secret"
	var out bytes.Buffer
	calls := 0
	handleKeyCopy(strings.NewReader("other\n\n c \r\nC\n"), &out, secret, func(value string) error {
		calls++
		if value != secret {
			t.Fatal("wrong key")
		}
		if calls == 1 {
			return errors.New(secret)
		}
		return nil
	})
	if calls != 2 || strings.Contains(out.String(), secret) || !strings.Contains(out.String(), "已复制") || !strings.Contains(out.String(), "无法访问") {
		t.Fatal("unexpected copy result")
	}
}
