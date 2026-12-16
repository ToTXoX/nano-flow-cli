package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sampleReference(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestGenerateOptions(t *testing.T) {
	data := sampleReference(t)
	file := filepath.Join(t.TempDir(), "参考 图片.png")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	q := Request{ID: "a", Method: "generate"}
	path, err := q.parseOptions([]string{"--ref", file, "--ratio=9:16", "-o", "out.png", "--reference", file})
	if err != nil || path != "out.png" || q.Method != "generateWithOptions" || q.Ratio != "9:16" || len(q.References) != 2 || !bytes.Equal(q.References[1].Data, data) {
		t.Fatal(q, err)
	}
	raw, _ := json.Marshal(q)
	if bytes.Contains(raw, []byte("参考 图片")) {
		t.Fatal("path in native request")
	}
	for _, args := range [][]string{{"--ratio", "1/1"}, {"--aspect-ratio", "0:9"}, {"--ref"}, {"--ref", t.TempDir()}, {"--ratio", "1:1", "--ratio", "3:2"}, {"--ref", file, "--ref", file, "--ref", file, "--ref", file, "--ref", file}} {
		var bad Request
		if _, err := bad.parseOptions(args); err == nil {
			t.Fatal(args)
		}
	}
	if err := validateOptions("", []reference{{MimeType: "image/png", Data: make([]byte, maxReferenceBytes+1)}}); err == nil {
		t.Fatal("oversized image")
	}
}

func TestImageParts(t *testing.T) {
	data := sampleReference(t)
	enc := base64.StdEncoding.EncodeToString(data)
	for _, tc := range []struct{ model, body string }{
		{"gemini-nano-banana-3", `{"contents":[{"parts":[{"inline_data":{"mime_type":"image/png","data":"` + enc + `"}},{"text":"boat"},{"inlineData":{"mimeType":"image/png","data":"` + enc + `"}}]}],"generationConfig":{"imageConfig":{"aspectRatio":"4:5"}}}`},
		{"", `{"model":"gemini-nano-banana-3","input":[{"type":"image","mime_type":"image/png","data":"` + enc + `"},{"type":"text","text":"boat"},{"type":"image","mime_type":"image/png","data":"` + enc + `"}],"response_format":{"type":"image","aspect_ratio":"4:5"}}`},
	} {
		req, err := parseImageRequest([]byte(tc.body), tc.model)
		if err != nil || req.Ratio != "4:5" || req.Prompt != "boat" || len(req.References) != 2 || !bytes.Equal(req.References[0].Data, data) {
			t.Fatal(req, err)
		}
		for _, bad := range []string{strings.Replace(tc.body, enc, "!", 1), strings.Replace(tc.body, "image/png", "image/jpeg", 1), strings.Replace(tc.body, "boat", "", 1), strings.Replace(tc.body, "4:5", "free", 1)} {
			if _, err := parseImageRequest([]byte(bad), tc.model); err == nil {
				t.Fatal("accepted invalid input")
			}
		}
	}
}

func TestNativeRequestChunks(t *testing.T) {
	var wire, raw bytes.Buffer
	q := Request{ID: "a", Method: "generateWithOptions", Prompt: "竖版", Ratio: "9:16", References: []reference{{MimeType: "image/png", Data: bytes.Repeat([]byte{3}, 2<<20)}}}
	if err := sendRequest(&wire, q); err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ {
		frame, err := readFrame(&wire, 1<<20)
		var msg struct {
			ID, Method, Data string
			Index            int
			Last             bool
		}
		if err != nil || json.Unmarshal(frame, &msg) != nil || msg.ID != q.ID || msg.Method != "requestChunk" || msg.Index != i {
			t.Fatal(i, err)
		}
		raw.WriteString(msg.Data)
		if msg.Last {
			break
		}
	}
	expected, _ := json.Marshal(q)
	if !bytes.Equal(raw.Bytes(), expected) || wire.Len() != 0 {
		t.Fatal("incomplete transfer")
	}
}
