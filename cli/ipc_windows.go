package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func pipeInfo() (string, string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", "", err
	}
	sid := user.User.Sid.String()
	return `\\.\pipe\flow-cli-` + sid, sid, nil
}
func listenIPC() (net.Listener, error) {
	name, sid, err := pipeInfo()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(name, &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;" + sid + ")",
		InputBufferSize:    65536, OutputBufferSize: 65536,
	})
}
func dialIPC() (net.Conn, error) {
	name, _, err := pipeInfo()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return winio.DialPipeContext(ctx, name)
}
func register(manifest []byte) error {
	root, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	file := filepath.Join(root, "FlowCLI", hostName+".json")
	if err := writeManifest(file, manifest); err != nil {
		return err
	}
	for _, browser := range []string{`Microsoft\Edge`, `Google\Chrome`} {
		key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\`+browser+`\NativeMessagingHosts\`+hostName, registry.SET_VALUE)
		if err != nil {
			return err
		}
		err = key.SetStringValue("", file)
		key.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
