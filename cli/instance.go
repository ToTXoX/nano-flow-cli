package main

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"net"
	"strconv"
	"time"
)

// The current user's private endpoint is also the single-instance lock.
// Only a loopback port and command acknowledgements travel over it.
var serviceSuffix = "-service"

func localAddr(port int) string { return "127.0.0.1:" + strconv.Itoa(port) }

func explicitPort(flags *flag.FlagSet) bool {
	explicit := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			explicit = true
		}
	})
	return explicit
}

type launchOptions struct {
	port                         int
	explicit, open, api, copyKey bool
}

func existingService(opts launchOptions) (int, error) {
	c, err := dialLocal(serviceSuffix)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	var port uint16
	if err = binary.Read(c, binary.BigEndian, &port); err != nil {
		return 0, err
	}
	actual := int(port)
	if actual == 0 || localAddr(actual) == bridgeAddr {
		return 0, errors.New("服务端口无效")
	}
	if opts.explicit && opts.port != actual {
		return 0, fmt.Errorf("Nano Flow 已运行在 http://%s，请先退出服务再改用端口 %d。", localAddr(actual), opts.port)
	}
	if opts.api {
		action := byte('A')
		if opts.copyKey {
			action = 'C'
		}
		c.SetDeadline(time.Now().Add(7 * time.Second))
		if _, err = c.Write([]byte{action}); err != nil {
			return 0, err
		}
		var ack byte
		if err = binary.Read(c, binary.BigEndian, &ack); err != nil {
			return 0, err
		}
		if ack != action {
			return 0, errors.New("未能启用 API 或复制密钥，请检查控制台。")
		}
	}
	return actual, nil
}

func (ui *console) advertise(owner net.Listener) {
	for {
		c, err := owner.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			c.SetDeadline(time.Now().Add(2 * time.Second))
			if binary.Write(c, binary.BigEndian, uint16(ui.port)) != nil {
				return
			}
			// Waiting for EOF also keeps the Windows pipe open until the port is read.
			var action byte
			if binary.Read(c, binary.BigEndian, &action) != nil || (action != 'A' && action != 'C') {
				return
			}
			c.SetDeadline(time.Now().Add(7 * time.Second))
			if ui.manageAPI("/api/start") != nil || action == 'C' && ui.manageAPI("/api/copy") != nil {
				action = 0
			}
			c.Write([]byte{action})
			binary.Read(c, binary.BigEndian, &action)
		}()
	}
}

// Acquire ownership before binding TCP, so simultaneous starts on different
// ports cannot create two servers. The OS releases ownership on process exit.
func listenService(opts launchOptions) (net.Listener, net.Listener, int, error) {
	if localAddr(opts.port) == bridgeAddr {
		return nil, nil, 0, errors.New("8768 是扩展连接端口，请指定其他端口。")
	}
	owner, err := listenLocal(serviceSuffix)
	if err != nil {
		port, reuseErr := existingService(opts)
		if reuseErr != nil {
			return nil, nil, 0, fmt.Errorf("无法复用 Nano Flow 服务：%w", reuseErr)
		}
		return nil, nil, port, nil
	}
	tcp, err := net.Listen("tcp4", localAddr(opts.port))
	if err != nil {
		owner.Close()
		return nil, nil, 0, fmt.Errorf("端口 %d 已被占用或不可用，请用 --port 指定其他端口：%w", opts.port, err)
	}
	return tcp, owner, tcp.Addr().(*net.TCPAddr).Port, nil
}
