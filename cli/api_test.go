package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const pathGC = "/v1beta/models/gemini-3.1-flash-image-preview:generateContent"
const sampleGC = `{"contents":[{"role":"user","parts":[{"text":"白色背景"},{"text":"黄色纸船"}]}],"generationConfig":{"responseModalities":["TEXT","IMAGE"],"imageConfig":{"aspectRatio":"16:9"}}}`

func callAPI(h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1:8765"+path, strings.NewReader(body))
	r.Header.Set("X-Goog-Api-Key", "test")
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAPIGeneration(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	imageBytes := buf.Bytes()
	calls := 0
	h := &apiHandler{key: "test", generate: func(_ context.Context, req imageRequest) (imageResult, error) {
		calls++
		if req.Prompt != "白色背景\n黄色纸船" || req.Ratio != "16:9" {
			t.Fatal(req)
		}
		// Exercise the same in-memory reply path as the native host.
		var wire bytes.Buffer
		sendJSON(&wire, Reply{ID: "a", Count: 1, Index: 1, Original: true, Data: imageBytes})
		sendJSON(&wire, Reply{ID: "a", Count: 1, Done: true})
		result := imageResult{ID: "a", Model: "gemini-nano-banana-3"}
		_, err := receive(&wire, Request{ID: "a", Method: "generate"}, "", func(b []byte) { result.Images = append(result.Images, b) })
		return result, err
	}}
	for _, tc := range []struct{ path, body, want string }{
		{pathGC, sampleGC, `"inlineData"`},
		{"/v1/models/gemini-2.5-flash-image:generateContent", `{"contents":[{"parts":[{"text":"白色背景\n黄色纸船"}]}],"generation_config":{"response_modalities":["IMAGE"],"image_config":{"aspect_ratio":"16:9"}}}`, `"finishReason":"STOP"`},
		{"/v1beta/interactions", `{"model":"gemini-nano-banana-3","input":"白色背景\n黄色纸船","response_format":{"type":"image","aspect_ratio":"16:9"}}`, `"model_output"`},
		{"/v1/interactions", `{"model":"gemini-nano-banana-3","input":[{"type":"text","text":"白色背景"},{"type":"text","text":"黄色纸船"}],"response_format":{"type":"image","aspect_ratio":"16:9"}}`, `"mime_type":"image/png"`},
	} {
		w := callAPI(h, "POST", tc.path, tc.body, nil)
		s := w.Body.String()
		if w.Code != 200 || !json.Valid(w.Body.Bytes()) || !strings.Contains(s, tc.want) || !strings.Contains(s, base64.StdEncoding.EncodeToString(imageBytes)) || w.Header().Get("X-Flow-Model") != "gemini-nano-banana-3" {
			t.Fatal(w.Code, s)
		}
	}
	if calls != 4 {
		t.Fatal(calls)
	}
}

func TestAPIRejectsBeforeGeneration(t *testing.T) {
	h := &apiHandler{key: "test", generate: func(context.Context, imageRequest) (imageResult, error) {
		t.Fatal("unexpected generation")
		return imageResult{}, nil
	}}
	for _, tc := range []struct {
		path, body string
		headers    map[string]string
		code       int
	}{
		{pathGC, sampleGC, map[string]string{"X-Goog-Api-Key": "bad"}, 401},
		{pathGC, sampleGC, map[string]string{"Origin": "https://example.org"}, 403},
		{"/v1/models/unknown:generateContent", sampleGC, nil, 404},
		{pathGC, strings.Repeat("x", maxRequestBytes+1), nil, 413},
		{pathGC, sampleGC + "{}", nil, 400},
		{pathGC, `{"contents":[{"parts":[{"text":"a"},{"inlineData":{}}]}]}`, nil, 400},
		{pathGC, strings.Replace(sampleGC, "aspectRatio", "imageSize", 1), nil, 400},
		{pathGC, strings.Replace(sampleGC, `"TEXT","IMAGE"`, `"TEXT"`, 1), nil, 400},
		{"/v1/interactions", `{"model":"gemini-nano-banana-3","input":"abc","stream":true}`, nil, 400},
		{"/v1/interactions", `{"model":"gemini-nano-banana-3","input":[{"type":"image","data":"xyz"}]}`, nil, 400},
	} {
		w := callAPI(h, "POST", tc.path, tc.body, tc.headers)
		if w.Code != tc.code || !json.Valid(w.Body.Bytes()) || !strings.Contains(w.Body.String(), `"error"`) {
			t.Fatal(tc.path, w.Code, w.Body.String())
		}
	}
	h.busy.Store(true)
	if w := callAPI(h, "POST", pathGC, sampleGC, nil); w.Code != 409 {
		t.Fatal(w.Code)
	}
	w := callAPI(h, "GET", "/v1beta/models?key=test", "", map[string]string{"x-goog-api-key": ""})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "gemini-nano-banana-3") {
		t.Fatal(w.Body)
	}
}

func TestAPICheckSettings(t *testing.T) {
	state := map[string]any{"originalImages": true, "directMode": true, "editor": true, "submit": true, "draft": false, "count": float64(1), "settings": "🍌 Nano Banana 3 crop_16_9 x1"}
	_, name, err := checkSettings(state, imageRequest{Ratio: "16:9"})
	if err != nil || name != "gemini-nano-banana-3" {
		t.Fatal(name, err)
	}
	if _, _, err = checkSettings(state, imageRequest{Ratio: "1:1"}); err != nil {
		t.Fatal("allow extension to change crop", err)
	}
	if m, ratio := pageSelection(params{"settings": "Nano Banana 3 crop_square x1"}); m == nil || ratio != "1:1" {
		t.Fatal(m, ratio)
	}
	state["count"] = float64(2)
	if _, _, err = checkSettings(state, imageRequest{}); err == nil {
		t.Fatal("extra image")
	}
}

func TestIndependentPageSelection(t *testing.T) {
	for _, tc := range []struct {
		settings     string
		model, ratio any
	}{
		{"🍌 Nano Banana 3 crop_portrait x1", "gemini-nano-banana-3", "3:4"},
		{"Nano Banana 2.1 crop_landscape ×1", "gemini-nano-banana-2.1", "4:3"},
		{"Nano Banana 2 Lite crop_square x1", "gemini-3.1-flash-lite-image", "1:1"},
		{"Nano Banana 2 aspect_ratio_9_16 x1", "gemini-3.1-flash-image", "9:16"},
		{"Nano Banana Pro 4：5 x1", "gemini-3-pro-image", "4:5"},
		{"Nano Banana x1", "gemini-2.5-flash-image", nil},
		{"Nano Banana 3 crop_future x1", "gemini-nano-banana-3", nil},
		{"Nano Banana 3 aspect_ratio_unknown x1", "gemini-nano-banana-3", nil},
		{"Nano Banana 3 Ultra crop_portrait x1", nil, "3:4"},
		{"Nano Banana 20 crop_16_9 x1", nil, "16:9"},
		{"Veo 3 crop_landscape x1", nil, "4:3"},
	} {
		t.Run(tc.settings, func(t *testing.T) {
			state := params{"connected": true, "ready": true, "directMode": true, "editor": true, "submit": true, "draft": false, "count": float64(1), "settings": tc.settings}
			info := apiInfo("http://127.0.0.1:8765", "running", "FLOW_API_KEY", state)
			if info["modelId"] != tc.model || info["aspectRatio"] != tc.ratio || info["ready"] != (tc.model != nil) {
				t.Fatal(info)
			}
			raw, id, err := checkSettings(state, imageRequest{Ratio: "9:16"})
			if tc.model == nil {
				if err == nil {
					t.Fatal("unexpected model accepted", id)
				}
			} else if err != nil || id != tc.model || raw != tc.settings {
				t.Fatal(raw, id, err)
			}
		})
	}
	state := params{"settings": "new layout", "modelName": "Nano Banana 2.1", "aspectRatio": "4:5"}
	if m, ratio := pageSelection(state); m == nil || m.Name != "gemini-nano-banana-2.1" || ratio != "4:5" {
		t.Fatal(m, ratio)
	}
}

func TestGenerationSettings(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		count                   float64
		draft, canceled, wantOK bool
		wantCalls               string
	}{
		{"agent", 1, false, false, true, "status,prepare"},
		{"restored batch", 2, false, false, false, "status,prepare"},
		{"draft", 1, true, false, false, "status"},
		{"canceled", 1, false, true, false, "status"},
		{"already direct", 1, false, false, true, "status"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			var calls []string
			got, model, err := generationSettings(ctx, imageRequest{Ratio: "16:9"}, func(args []string) (map[string]any, error) {
				calls = append(calls, args[0])
				if args[0] == "status" && tc.name != "already direct" {
					return map[string]any{"originalImages": true, "canPrepare": true, "directMode": false, "draft": tc.draft}, nil
				}
				return map[string]any{"originalImages": true, "directMode": true, "editor": true, "submit": true, "draft": false, "count": tc.count, "settings": "Nano Banana 3 crop_16_9 x1"}, nil
			})
			if (err == nil) != tc.wantOK || strings.Join(calls, ",") != tc.wantCalls || tc.wantOK && (got == "" || model != "gemini-nano-banana-3") {
				t.Fatal(calls, got, model, err)
			}
		})
	}
}
