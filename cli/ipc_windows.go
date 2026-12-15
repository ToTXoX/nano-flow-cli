package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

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

var settingsKey registry.Key = registry.CURRENT_USER

var browserKeys = map[string]string{
	"edge":   `Software\Microsoft\Edge\NativeMessagingHosts\` + hostName,
	"chrome": `Software\Google\Chrome\NativeMessagingHosts\` + hostName,
}

func registeredHosts() map[string]string {
	found := map[string]string{}
	for name, sub := range browserKeys {
		key, err := registry.OpenKey(settingsKey, sub, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		file, _, err := key.GetStringValue("")
		key.Close()
		if err == nil && filepath.IsAbs(file) {
			if host := readHost(file); host != "" {
				found[name] = host
			}
		}
	}
	return found
}

func installRoot() (string, error) {
	dir, err := os.UserCacheDir() // LOCALAPPDATA on Windows
	if err != nil || !filepath.IsAbs(dir) {
		return "", errors.New("未找到 LOCALAPPDATA")
	}
	return filepath.Join(dir, "NanoFlow"), nil
}

func addUserPath(dir string) (string, error) {
	if strings.ContainsAny(dir, ";%") {
		return "manual", errors.New("安装路径包含 PATH 特殊字符，请使用绝对路径")
	}
	k, _, err := registry.CreateKey(settingsKey, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return "manual", err
	}
	defer k.Close()
	value, typ, err := k.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return "manual", err
	}
	for _, entry := range filepath.SplitList(value) {
		if typ == registry.EXPAND_SZ {
			if expanded, e := registry.ExpandString(entry); e == nil {
				entry = expanded
			}
		}
		if strings.EqualFold(filepath.Clean(entry), dir) {
			return "present", nil
		}
	}
	if value != "" && !strings.HasSuffix(value, ";") {
		value += ";"
	}
	if typ == registry.EXPAND_SZ {
		err = k.SetExpandStringValue("Path", value+dir)
	} else {
		err = k.SetStringValue("Path", value+dir)
	}
	if err != nil {
		return "manual", err
	}
	notifyPathChange()
	return "added", nil
}

func notifyPathChange() {
	if settingsKey == registry.CURRENT_USER {
		// Let Explorer pick up the updated user PATH for new terminals.
		env, _ := windows.UTF16PtrFromString("Environment")
		send := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
		const hwndBroadcast, wmSettingChange, abortIfHung = 0xffff, 0x001a, 2
		send.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), abortIfHung, 1000, 0)
	}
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
	for _, sub := range browserKeys {
		key, _, err := registry.CreateKey(settingsKey, sub, registry.SET_VALUE)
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
