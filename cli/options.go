package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxReferences     = 4
	maxReferenceBytes = 12 << 20
	maxRequestBytes   = 18 << 20
)

type reference struct {
	MimeType string `json:"mimeType"`
	Data     []byte `json:"data"`
}

func validateOptions(ratio string, refs []reference) error {
	if ratio != "" && !ratioPattern.MatchString(ratio) {
		return errors.New("图片比例格式应为 16:9 或 1:1 等。")
	}
	if len(refs) > maxReferences {
		return errors.New("最多支持 4 张参考图。")
	}
	total := 0
	for i, r := range refs {
		total += len(r.Data)
		if total > maxReferenceBytes {
			return errors.New("参考图合计不能超过 12 MiB。")
		}
		if (r.MimeType != "image/png" && r.MimeType != "image/jpeg" && r.MimeType != "image/webp") || http.DetectContentType(r.Data) != r.MimeType {
			return fmt.Errorf("第 %d 张参考图无效，请使用类型匹配的 PNG、JPEG 或 WebP。", i+1)
		}
	}
	return nil
}

// Only CLI arguments may point to files. The API and the browser receive bytes.
func readReference(path string, remaining int) (reference, error) {
	f, err := os.Open(path)
	if err != nil {
		return reference{}, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return reference{}, err
	}
	if !stat.Mode().IsRegular() || stat.Size() > int64(remaining) {
		return reference{}, errors.New("参考图须为普通文件，合计不能超过 12 MiB。")
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(remaining)+1))
	if err != nil {
		return reference{}, err
	}
	return reference{MimeType: http.DetectContentType(b), Data: b}, nil
}

func (q *Request) setOptions(ratio string, refs []reference) {
	if ratio != "" || len(refs) > 0 {
		// Older hosts must reject the request instead of dropping the options.
		q.Method = "generateWithOptions"
		q.Ratio = ratio
		q.References = refs
	}
}

func (q *Request) parseOptions(args []string) (string, error) {
	var ratio, path string
	var refs []reference
	remaining := maxReferenceBytes
	for len(args) > 0 {
		name, value, ok := strings.Cut(args[0], "=")
		args = args[1:]
		if !ok {
			if len(args) == 0 {
				return "", fmt.Errorf("%s 缺少参数", name)
			}
			value, args = args[0], args[1:]
		}
		if value == "" {
			return "", fmt.Errorf("%s 不能为空", name)
		}
		switch name {
		case "-o", "--output":
			if path != "" {
				return "", errors.New("输出路径不能重复。")
			}
			switch strings.ToLower(filepath.Ext(value)) {
			case ".png":
				q.outputMime = "image/png"
			case ".jpg", ".jpeg":
				q.outputMime = "image/jpeg"
			default:
				return "", errors.New("输出路径须使用 .png、.jpg 或 .jpeg 后缀")
			}
			path = value
		case "--ratio", "--aspect-ratio":
			if ratio != "" {
				return "", errors.New("图片比例不能重复。")
			}
			ratio = value
		case "--reference", "--ref":
			if len(refs) >= maxReferences {
				return "", errors.New("最多支持 4 张参考图。")
			}
			ref, err := readReference(value, remaining)
			if err != nil {
				return "", err
			}
			refs = append(refs, ref)
			remaining -= len(ref.Data)
		default:
			return "", fmt.Errorf("未知参数 %s", name)
		}
	}
	if err := validateOptions(ratio, refs); err != nil {
		return "", err
	}
	q.setOptions(ratio, refs)
	if path == "" {
		path = "flow-" + q.ID
	}
	return path, nil
}
