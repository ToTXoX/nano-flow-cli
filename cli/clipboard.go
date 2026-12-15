package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Keep the secret out of command arguments, inherited settings and logs.
func copyAPIKey(key string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		root := os.Getenv("SystemRoot")
		if !filepath.IsAbs(root) {
			return errors.New("找不到 Windows 系统目录")
		}
		shell := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		cmd = exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-Command",
			"$ErrorActionPreference='Stop'; [Console]::InputEncoding=[Text.Encoding]::UTF8; Set-Clipboard -Value ([Console]::In.ReadToEnd())")
	case "darwin":
		cmd = exec.CommandContext(ctx, "/usr/bin/pbcopy")
	default:
		return errors.New("当前平台不支持复制")
	}
	cmd.Env = append(os.Environ(), "FLOW_API_KEY=")
	cmd.Stdin = strings.NewReader(key)
	return cmd.Run()
}

func handleKeyCopy(in io.Reader, out io.Writer, key string, copyKey func(string) error) {
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		if !strings.EqualFold(strings.TrimSpace(scanner.Text()), "c") {
			continue
		}
		if err := copyKey(key); err != nil {
			fmt.Fprintln(out, "无法访问系统剪贴板，请检查后重试。")
			continue
		}
		fmt.Fprintln(out, "本机 API 密钥已复制到系统剪贴板。")
	}
}
