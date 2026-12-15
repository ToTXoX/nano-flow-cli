package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type imageModel struct{ Name, Label string }

var imageModels = []imageModel{
	{"gemini-nano-banana-3", "Nano Banana 3"},
	{"gemini-nano-banana-2.1", "Nano Banana 2.1"},
	{"gemini-3.1-flash-lite-image", "Nano Banana 2 Lite"},
	{"gemini-3.1-flash-image", "Nano Banana 2"},
	{"gemini-3-pro-image", "Nano Banana Pro"},
	{"gemini-2.5-flash-image", "Nano Banana"},
}

func findModel(name string) *imageModel {
	for i := range imageModels {
		if strings.TrimSuffix(name, "-preview") == imageModels[i].Name {
			return &imageModels[i]
		}
	}
	return nil
}

func (m imageModel) description() any {
	return map[string]any{"name": "models/" + m.Name, "displayName": m.Label, "supportedGenerationMethods": []string{"generateContent"}}
}

type imageRequest struct{ Model, Prompt, Ratio string }

type imageConfig struct {
	Type     string `json:"type"`
	Ratio    string `json:"aspectRatio"`
	Size     string `json:"imageSize"`
	MimeType string `json:"mimeType"`
}

type generateBody struct {
	Contents []struct {
		Role  string `json:"role"`
		Parts []struct {
			Text string `json:"text"`
		} `json:"parts"`
	} `json:"contents"`
	Config struct {
		Modalities []string    `json:"responseModalities"`
		Count      *int        `json:"candidateCount"`
		Image      imageConfig `json:"imageConfig"`
	} `json:"generationConfig"`
}

type interactionBody struct {
	Model      string          `json:"model"`
	Input      json.RawMessage `json:"input"`
	Format     imageConfig     `json:"responseFormat"`
	Store      bool            `json:"store"`
	Stream     bool            `json:"stream"`
	Background bool            `json:"background"`
}

// Accept the REST API's snake_case and camelCase names, without altering text.
func decodeRequest(raw []byte, dst any) error {
	var obj any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return errors.New("无效的 JSON 请求。")
	}
	if err := normalizeKeys(obj, 0); err != nil {
		return err
	}
	normalized, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	return decodeStrict(normalized, dst)
}

func decodeStrict(raw []byte, dst any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("仅支持单轮文生图，参数错误：%w", err)
	}
	return nil
}

var restKeys = map[string]string{
	"generation_config": "generationConfig", "response_modalities": "responseModalities",
	"candidate_count": "candidateCount", "image_config": "imageConfig", "aspect_ratio": "aspectRatio",
	"response_format": "responseFormat", "image_size": "imageSize", "mime_type": "mimeType",
}

func normalizeKeys(value any, depth int) error {
	if depth > 12 {
		return errors.New("请求嵌套过深。")
	}
	switch v := value.(type) {
	case []any:
		for _, child := range v {
			if err := normalizeKeys(child, depth+1); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, child := range v {
			if err := normalizeKeys(child, depth+1); err != nil {
				return err
			}
			if name, ok := restKeys[key]; ok {
				if _, exists := v[name]; exists {
					return errors.New("重复参数。")
				}
				delete(v, key)
				v[name] = child
			}
		}
	}
	return nil
}

var ratioPattern = regexp.MustCompile(`^[1-9][0-9]?:[1-9][0-9]?$`)

func parseImageRequest(raw []byte, model string) (imageRequest, error) {
	var req imageRequest
	var parts []string
	var format imageConfig
	if model != "" {
		var b generateBody
		if err := decodeRequest(raw, &b); err != nil {
			return req, err
		}
		if len(b.Contents) != 1 || (b.Contents[0].Role != "" && b.Contents[0].Role != "user") {
			return req, errors.New("contents 只支持一条 user 消息。")
		}
		for _, p := range b.Contents[0].Parts {
			parts = append(parts, p.Text)
		}
		cfg := b.Config
		if cfg.Count != nil && *cfg.Count != 1 {
			return req, errors.New("只支持 candidateCount=1。")
		}
		image := len(cfg.Modalities) == 0
		for _, m := range cfg.Modalities {
			switch strings.ToUpper(m) {
			case "IMAGE":
				image = true
			case "TEXT":
			default:
				return req, errors.New("不支持此响应类型。")
			}
		}
		if !image {
			return req, errors.New("responseModalities 必须包含 IMAGE。")
		}
		format = cfg.Image
	} else {
		var b interactionBody
		if err := decodeRequest(raw, &b); err != nil {
			return req, err
		}
		if b.Stream || b.Background || b.Store {
			return req, errors.New("仅支持同步响应，不支持流式、后台执行或保存会话。")
		}
		model = strings.TrimPrefix(b.Model, "models/")
		format = b.Format
		var text string
		if json.Unmarshal(b.Input, &text) == nil {
			parts = append(parts, text)
		} else {
			var blocks []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			if err := decodeStrict(b.Input, &blocks); err != nil {
				return req, err
			}
			for _, p := range blocks {
				if p.Type != "text" {
					return req, errors.New("input 只支持 text。")
				}
				parts = append(parts, p.Text)
			}
		}
	}
	if findModel(model) == nil {
		return req, errors.New("请使用 Nano Banana 模型。")
	}
	if (format.Type != "" && format.Type != "image") || (format.MimeType != "" && format.MimeType != "image/png") || format.Size != "" {
		return req, errors.New("仅返回 Flow 原始规格 PNG，不支持指定 imageSize 或其他输出格式。")
	}
	if format.Ratio != "" && !ratioPattern.MatchString(format.Ratio) {
		return req, errors.New("图片比例格式应为 16:9 或 1:1 等。")
	}
	req = imageRequest{Model: model, Prompt: strings.TrimSpace(strings.Join(parts, "\n")), Ratio: format.Ratio}
	if req.Prompt == "" || utf8.RuneCountInString(req.Prompt) > 10000 {
		return req, errors.New("请输入 1 到 10000 个字符。")
	}
	return req, nil
}

func (out imageResult) response(interactions bool, revision string) any {
	var parts []any
	for _, img := range out.Images {
		if interactions {
			parts = append(parts, map[string]any{"type": "image", "mime_type": "image/png", "data": img})
		} else {
			parts = append(parts, map[string]any{"inlineData": map[string]any{"mimeType": "image/png", "data": img}})
		}
	}
	if interactions {
		now := time.Now().UTC().Format(time.RFC3339)
		value := map[string]any{"id": out.ID, "object": "interaction", "model": out.Model, "created": now, "updated": now, "status": "completed"}
		if revision != "" && revision < "2026-05-20" {
			value["outputs"] = parts
		} else {
			value["steps"] = []any{map[string]any{"type": "model_output", "content": parts}}
		}
		return value
	}
	return map[string]any{"responseId": out.ID, "modelVersion": out.Model, "candidates": []any{
		map[string]any{"index": 0, "finishReason": "STOP", "content": map[string]any{"role": "model", "parts": parts}},
	}}
}
