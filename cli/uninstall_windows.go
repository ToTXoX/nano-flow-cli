package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func removeUserPath(dir string) error {
	key, err := registry.OpenKey(settingsKey, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err == registry.ErrNotExist {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	value, typ, err := key.GetStringValue("Path")
	if err == registry.ErrNotExist {
		return nil
	}
	if err != nil {
		return err
	}
	// Preserve quoting, expansion tokens, empty entries and registry type.
	entries := strings.Split(value, ";")
	for i := len(entries) - 1; i >= 0; i-- {
		if !strings.EqualFold(entries[i], dir) {
			continue
		}
		value = strings.Join(append(entries[:i], entries[i+1:]...), ";")
		if len(entries) == 1 {
			err = key.DeleteValue("Path")
		} else if typ == registry.EXPAND_SZ {
			err = key.SetExpandStringValue("Path", value)
		} else {
			err = key.SetStringValue("Path", value)
		}
		if err == nil {
			notifyPathChange()
		}
		return err
	}
	return nil
}

func unregister(root string, disconnect func() error) (bool, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return false, err
	}
	dir := filepath.Join(base, "FlowCLI")
	file := filepath.Join(dir, hostName+".json")
	if !matchesHost(file, root) {
		return false, nil
	}
	if err = checkParents(dir, hostName+".json"); err != nil {
		return false, err
	}
	if err = disconnect(); err != nil {
		return false, err
	}
	for _, sub := range browserKeys {
		key, err := registry.OpenKey(settingsKey, sub, registry.QUERY_VALUE|registry.SET_VALUE)
		if err == registry.ErrNotExist {
			continue
		}
		if err != nil {
			return false, err
		}
		current, _, err := key.GetStringValue("")
		if err == registry.ErrNotExist || (err == nil && !strings.EqualFold(current, file)) {
			key.Close()
			continue
		}
		if err == nil {
			err = key.DeleteValue("")
		}
		var info *registry.KeyInfo
		if err == nil {
			info, err = key.Stat()
		}
		key.Close()
		if err != nil {
			return false, err
		}
		if info.ValueCount == 0 && info.SubKeyCount == 0 {
			if err = registry.DeleteKey(settingsKey, sub); err != nil && err != registry.ErrNotExist {
				return false, err
			}
		}
	}
	if err = removeFile(file); err != nil {
		return false, err
	}
	removeEmpty(dir)
	return true, nil
}

// Windows holds a running executable open. The browser host may need a
// moment to exit after acknowledging disconnect. Only defer our own exe.
func removeProgram(path string) error {
	err := removeFile(path)
	if err == nil {
		return nil
	}
	exe, e := os.Executable()
	if e != nil || !strings.EqualFold(exe, path) {
		for i := 0; err != nil && i < 20; i++ {
			time.Sleep(100 * time.Millisecond)
			err = removeFile(path)
		}
		return err
	}
	system, e := windows.GetSystemDirectory()
	if e != nil {
		return e
	}
	// Move out of the installation first. A delayed cleanup can never
	// touch the command installed by a subsequent setup.
	tmp, e := os.CreateTemp(os.TempDir(), "nano-flow-uninstall-*.tmp")
	if e != nil {
		return e
	}
	if e = tmp.Close(); e != nil {
		return e
	}
	if e = os.Rename(path, tmp.Name()); e != nil {
		os.Remove(tmp.Name())
		return e
	}
	const cleanup = `for ($i=0; $i -lt 100; $i++) {
        try { [System.IO.File]::Delete($env:NANOFLOW_RETIRED_EXE); exit 0 }
        catch { Start-Sleep -Milliseconds 100 }
    }
    exit 1`
	cmd := exec.Command(filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", cleanup)
	cmd.Dir = system
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(), "NANOFLOW_RETIRED_EXE="+tmp.Name())
	if e = cmd.Start(); e != nil {
		return errors.Join(e, os.Rename(tmp.Name(), path))
	}
	return cmd.Process.Release()
}
