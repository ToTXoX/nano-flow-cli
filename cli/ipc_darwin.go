package main

import (
	"bytes"
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func socketPath(create bool) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".flow-cli")
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return "", errors.New("~/.flow-cli 必须为当前用户私有目录")
	}
	return filepath.Join(dir, "bridge.sock"), nil
}

func listenIPC() (net.Listener, error) {
	return listenLocal("")
}
func listenLocal(suffix string) (net.Listener, error) {
	path, err := socketPath(true)
	if err != nil {
		return nil, err
	}
	// Serialize bind and stale socket removal. A concurrent startup must not
	// unlink a freshly bound socket before its owner starts listening.
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if err = syscall.Flock(int(dir.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	path += suffix
	l, err := net.Listen("unix", path)
	if !errors.Is(err, syscall.EADDRINUSE) {
		return l, err
	}
	info, statErr := os.Lstat(path)
	if statErr != nil || info.Mode()&os.ModeSocket == 0 {
		return nil, err
	}
	c, dialErr := net.DialTimeout("unix", path, time.Second)
	if dialErr == nil {
		c.Close()
		return nil, err
	}
	if !errors.Is(dialErr, syscall.ECONNREFUSED) {
		return nil, err
	}
	if err = os.Remove(path); err != nil {
		return nil, err
	}
	return net.Listen("unix", path)
}
func dialLocal(suffix string) (net.Conn, error) {
	path, err := socketPath(false)
	if err != nil {
		return nil, err
	}
	return net.DialTimeout("unix", path+suffix, time.Second)
}
func dialIPC() (net.Conn, error) { return dialClient(false) }
func dialClient(legacy bool) (net.Conn, error) {
	path, err := socketPath(false)
	if err != nil {
		return nil, err
	}
	if legacy {
		path = filepath.Join(filepath.Dir(path), "flow.sock")
	}
	return net.DialTimeout("unix", path, 2*time.Second)
}
func installRoot() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(root) {
		return "", errors.New("未找到 Application Support 目录")
	}
	return filepath.Join(root, "NanoFlow"), nil
}

const shellLine = `export PATH="$PATH:$HOME/Library/Application Support/NanoFlow/bin"`
const shellBlock = "\n# Nano Flow\n" + shellLine + "\n"

func addUserPath(dir string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "manual", err
	}
	var name string
	switch filepath.Base(os.Getenv("SHELL")) {
	case "zsh":
		name = ".zprofile"
	case "bash":
		name = ".bash_profile"
		for _, candidate := range []string{".bash_profile", ".bash_login", ".profile"} {
			if _, err := os.Lstat(filepath.Join(home, candidate)); err == nil {
				name = candidate
				break
			}
		}
	default:
		return "manual", errors.New("请使用绝对路径，当前 shell 需手动配置 PATH")
	}
	path := filepath.Join(home, name)
	if fi, e := os.Lstat(path); e == nil && !fi.Mode().IsRegular() {
		return "manual", errors.New("未修改特殊 shell 配置文件")
	}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "manual", err
	}
	for _, v := range bytes.Split(data, []byte("\n")) {
		if string(v) == shellLine {
			return "present", nil
		}
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return "manual", err
	}
	_, err = f.WriteString(shellBlock)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return "manual", errors.Join(err, closeErr)
	}
	return "added", nil
}
func manifestPaths() (map[string]string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for name, dir := range map[string]string{"chrome": "Google/Chrome", "edge": "Microsoft Edge"} {
		files[name] = filepath.Join(root, dir, "NativeMessagingHosts", hostName+".json")
	}
	return files, nil
}
