package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func runClient() error {
	root, err := installRoot()
	if err != nil {
		return err
	}
	key, err := readPair(root)
	if err != nil {
		return err
	}
	saved, err := loadBinding(root, key)
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp4", bridgeAddr)
	if err != nil {
		return err
	}
	defer l.Close()
	listener, err := listenIPC()
	if err != nil {
		return err
	}
	defer listener.Close()
	b := &bridge{key: key, root: root, peers: map[string]*peer{}, bound: saved}
	srv := localServer(b)
	defer srv.Close()
	go func() {
		if srv.Serve(l) != nil {
			listener.Close()
		}
	}()
	return serve(listener, b.handle)
}

// Starting the console or API restores the last binding, but cannot bind a new project.
func restoreClient() {
	root, err := installRoot()
	if err == nil && managed(root) {
		if _, err = readPair(root); err == nil {
			if err = startClient(); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}
	}
}

func startClient() error {
	if conn, err := dialIPC(); err == nil {
		conn.Close()
		return nil
	}
	root, err := installRoot()
	if err != nil {
		return err
	}
	pair, err := readPair(root)
	if err != nil || !managed(root) {
		return issue("SETUP_REQUIRED", "SETUP", "请先从新版完整安装包执行 flow setup，加载返回的 extensionPath 目录。")
	}
	if _, err = loadBinding(root, pair); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--browser-client")
	cmd.Dir = filepath.Dir(exe)
	detach(cmd)
	if err = cmd.Start(); err != nil {
		return err
	}
	defer cmd.Process.Release()
	end := time.Now().Add(6 * time.Second)
	for time.Now().Before(end) {
		time.Sleep(80 * time.Millisecond)
		if conn, e := dialIPC(); e == nil {
			conn.Close()
			return nil
		}
	}
	return issue("CLIENT_UNAVAILABLE", "CHECK_INSTALLATION", "无法启动 Nano Flow 后台进程，请检查本机端口 8768 是否被占用，以及用户目录权限。")
}

func control(args []string) (params, error) {
	q, err := newRequest(args[0])
	if err != nil {
		return nil, err
	}
	args = args[1:]
	if len(args) > 0 && args[len(args)-1] == "--json" {
		args = args[:len(args)-1]
	}
	if q.Method == "start" && len(args) == 2 && args[0] == "--browser" && (args[1] == "edge" || args[1] == "chrome") {
		q.Browser = args[1]
	} else if len(args) != 0 {
		return nil, errors.New(usage)
	}
	if q.Method == "stop" {
		if err = disconnectHost(); err != nil {
			return nil, err
		}
		if root, e := installRoot(); e == nil && managed(root) {
			if key, e := readPair(root); e == nil {
				if e = clearBinding(root, key); e != nil {
					return nil, e
				}
			}
		}
		return params{"connected": false, "message": "已断开连接，浏览器和标签页保持打开。"}, nil
	}
	if err = startClient(); err != nil {
		return nil, err
	}
	return dispatch(q, "", nil)
}
