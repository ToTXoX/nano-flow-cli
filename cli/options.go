package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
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

var generateFlags = []string{"--prompt", "-o", "--output", "--ratio", "--aspect-ratio", "--reference", "--ref"}

func (q *Request) parseGenerate(args []string) (string, error) {
	// Preserve the original positional prompt, but never turn an option or
	// a discovery command into a billable request, even when called directly.
	if len(args) > 0 {
		first := strings.TrimSpace(args[0])
		if !strings.HasPrefix(first, "-") {
			if first == "" || isHelp(first) || isVersion(first) {
				return "", errors.New(generateUsage)
			}
			q.Prompt, args = first, args[1:]
		}
	}
	path, err := q.parseOptions(args)
	if err != nil {
		return "", err
	}
	if q.Prompt == "" || utf8.RuneCountInString(q.Prompt) > 10000 {
		return "", errors.New("请输入 1 到 10000 个字符的提示词。使用 flow generate --help 查看帮助。")
	}
	return path, nil
}

func (q *Request) parseOptions(args []string) (string, error) {
	var ratio, path string
	var refs []reference
	remaining := maxReferenceBytes
	for len(args) > 0 {
		name, value, ok := strings.Cut(args[0], "=")
		args = args[1:]
		if !slices.Contains(generateFlags, name) {
			return "", fmt.Errorf("未知参数 %s，未提交。使用 flow generate --help 查看帮助。", name)
		}
		if !ok {
			if len(args) == 0 || strings.HasPrefix(strings.TrimSpace(args[0]), "-") || isHelp(args[0]) || isVersion(args[0]) {
				return "", fmt.Errorf("%s 缺少参数", name)
			}
			value, args = args[0], args[1:]
		}
		if value == "" {
			return "", fmt.Errorf("%s 不能为空", name)
		}
		switch name {
		case "--prompt":
			if q.Prompt != "" {
				return "", errors.New("提示词不能重复。")
			}
			q.Prompt = strings.TrimSpace(value)
			if q.Prompt == "" {
				return "", errors.New("提示词不能为空。")
			}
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
