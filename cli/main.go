package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const usage = "flow install | flow status | flow generate \"提示词\" [-o result.png]"

func main() {
	args := os.Args[1:]
	if len(args) > 0 && strings.HasPrefix(args[0], "chrome-extension://") {
		if args[0] != origin {
			os.Exit(1)
		}
		if err := host(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(args) == 0 || args[0] == "--help" {
		fmt.Println(usage)
		return
	}
	result, err := cli(args)
	if err != nil {
		json.NewEncoder(os.Stdout).Encode(map[string]any{"success": false, "error": err.Error()})
		os.Exit(1)
	}
	result["success"] = true
	json.NewEncoder(os.Stdout).Encode(result)
}

func writeManifest(file string, manifest []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	return os.WriteFile(file, manifest, 0600)
}

func install() (map[string]any, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(map[string]any{
		"name": hostName, "description": "Flow CLI", "path": exe, "type": "stdio",
		"allowed_origins": []string{origin},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	if err = register(data); err != nil {
		return nil, err
	}
	return map[string]any{"host": exe, "browsers": []string{"edge", "chrome"}}, nil
}

func cli(args []string) (map[string]any, error) {
	if len(args) == 1 && args[0] == "install" {
		return install()
	}
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	q := Request{ID: hex.EncodeToString(nonce[:]), Method: args[0]}
	var path string
	switch {
	case q.Method == "status" && len(args) == 1:
	case q.Method == "generate" && (len(args) == 2 || (len(args) == 4 && (args[2] == "-o" || args[2] == "--output"))):
		q.Prompt = strings.TrimSpace(args[1])
		if q.Prompt == "" || utf8.RuneCountInString(q.Prompt) > 10000 {
			return nil, errors.New("请输入 1 到 10000 个字符")
		}
		path = "flow-" + q.ID + ".png"
		if len(args) == 4 {
			path = args[3]
		}
		if !strings.EqualFold(filepath.Ext(path), ".png") {
			return nil, errors.New("输出路径须使用 .png 后缀")
		}
		var err error
		path, err = filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		if _, err = os.Lstat(path); !os.IsNotExist(err) {
			return nil, fmt.Errorf("输出路径不可用或文件已存在，未提交：%s", path)
		}
		if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New(usage)
	}
	conn, err := dialIPC()
	if err != nil {
		return nil, errors.New("未连接。请运行 flow install，在 Flow 项目页点击扩展图标至 ON。")
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(deadline + 5*time.Second))
	if err = sendJSON(conn, q); err != nil {
		return nil, err
	}
	return receive(conn, q, path)
}

func receive(r io.Reader, q Request, path string) (map[string]any, error) {
	var paths []string
	count := 0
	for {
		raw, err := readFrame(r, maxFrame)
		if err != nil {
			return nil, fmt.Errorf("连接中断，请检查项目后再重试（已保存 %v）：%w", paths, err)
		}
		var reply Reply
		if err = json.Unmarshal(raw, &reply); err != nil {
			return nil, err
		}
		if reply.ID != q.ID {
			return nil, errors.New("请求 ID 不匹配")
		}
		if reply.Error != "" {
			if len(paths) > 0 {
				return nil, fmt.Errorf("%s 已保存 %v", reply.Error, paths)
			}
			return nil, errors.New(reply.Error)
		}
		if q.Method == "status" {
			var status map[string]any
			if json.Unmarshal(reply.Status, &status) != nil || status == nil {
				return nil, errors.New("状态无效")
			}
			return status, nil
		}
		if reply.Count < 1 || reply.Count > 4 || (count != 0 && reply.Count != count) {
			return nil, errors.New("返回张数无效")
		}
		count = reply.Count
		if reply.Done {
			if len(paths) != count {
				return nil, errors.New("返回图片不完整，请检查项目")
			}
			return map[string]any{"path": paths[0], "paths": paths, "count": len(paths)}, nil
		}
		if reply.Index != len(paths)+1 || reply.Index > count {
			return nil, errors.New("图片序号无效")
		}
		target := path
		if reply.Index > 1 {
			target = fmt.Sprintf("%s-%d.png", strings.TrimSuffix(path, filepath.Ext(path)), reply.Index)
		}
		if err = savePNG(target, reply.Data); err != nil {
			return nil, fmt.Errorf("已生成，保存失败（已保存 %v）：%w", paths, err)
		}
		paths = append(paths, target)
	}
}

func savePNG(path string, data []byte) error {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 8192 || cfg.Height > 8192 {
		return errors.New("图片格式或尺寸异常")
	}
	if _, err = png.Decode(bytes.NewReader(data)); err != nil {
		return err
	}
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
