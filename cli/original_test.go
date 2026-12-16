package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOriginalJPEG(t *testing.T) {
	var pic bytes.Buffer
	if err := jpeg.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 1530, 2720)), nil); err != nil {
		t.Fatal(err)
	}
	checkOriginalJPEG(t, pic.Bytes())
}

func checkOriginalJPEG(t *testing.T, original []byte) {
	t.Helper()
	wire := func(confirmed bool) *bytes.Buffer {
		var b bytes.Buffer
		sendJSON(&b, Reply{ID: "boat", Index: 1, Count: 1, Original: confirmed, Data: original})
		sendJSON(&b, Reply{ID: "boat", Count: 1, Done: true})
		return &b
	}
	q := Request{Method: "generate", ID: "boat"}
	path, err := q.parseOptions(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	result, err := receive(wire(true), q, filepath.Join(dir, path), nil)
	if err != nil || result["format"] != "jpeg" || result["path"] != filepath.Join(dir, "flow-boat.jpg") {
		t.Fatal(result, err)
	}
	got, err := os.ReadFile(result["path"].(string))
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("CLI changed original", err)
	}

	var api imageResult
	_, err = receive(wire(true), q, "", func(data []byte) { api.Images = append(api.Images, data) })
	if err != nil {
		t.Fatal(err)
	}
	for _, interactions := range []bool{false, true} {
		raw, err := json.Marshal(api.response(interactions, ""))
		key := "mimeType"
		if interactions {
			key = "mime_type"
		}
		if err != nil || !strings.Contains(string(raw), "\""+key+"\":\"image/jpeg\"") || !bytes.Contains(raw, []byte(base64.StdEncoding.EncodeToString(original))) {
			t.Fatal("API changed MIME or bytes", err)
		}
	}
	if _, err = receive(wire(false), q, "", func([]byte) { t.Fatal("accepted preview") }); err == nil {
		t.Fatal("accepted unconfirmed result")
	}
	if err = requireOriginal(map[string]any{"version": "0.7.2"}); err == nil {
		t.Fatal("accepted old extension")
	}

	_, err = q.parseOptions([]string{"-o", "photo.png"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = receive(wire(true), q, "", func(data []byte) {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || format != "png" || cfg.Width != 1530 || cfg.Height != 2720 {
			t.Fatal("conversion resized original", cfg, format, err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestOriginalFormatOptions(t *testing.T) {
	for _, name := range []string{"test.jpeg", "test.JPG"} {
		q := Request{}
		if _, err := q.parseOptions([]string{"-o", name}); err != nil || q.outputMime != "image/jpeg" {
			t.Fatal(q, err)
		}
	}
	for _, mime := range []string{"image/jpeg", "image/png", "image/gif"} {
		raw := strings.Replace(sampleGC, "\"aspectRatio\"", "\"mimeType\":\""+mime+"\",\"aspectRatio\"", 1)
		req, err := parseImageRequest([]byte(raw), "gemini-nano-banana-3")
		if mime == "image/gif" {
			if err == nil {
				t.Fatal("accepted GIF")
			}
		} else if err != nil || req.OutputMime != mime {
			t.Fatal(req, err)
		}
	}
}
