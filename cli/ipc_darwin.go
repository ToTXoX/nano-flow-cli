package main

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func socketPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".flow-cli")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return "", errors.New("~/.flow-cli 必须为当前用户私有目录")
	}
	return filepath.Join(dir, "flow.sock"), nil
}

func listenIPC() (net.Listener, error) {
	path, err := socketPath()
	if err != nil {
		return nil, err
	}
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
func dialIPC() (net.Conn, error) {
	path, err := socketPath()
	if err != nil {
		return nil, err
	}
	return net.DialTimeout("unix", path, 2*time.Second)
}
func register(manifest []byte) error {
	root, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	for _, browser := range []string{"Google/Chrome", "Microsoft Edge"} {
		file := filepath.Join(root, browser, "NativeMessagingHosts", hostName+".json")
		if err := writeManifest(file, manifest); err != nil {
			return err
		}
	}
	return nil
}
