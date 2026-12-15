package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed assets.txt
var assetList string

//go:embed Uninstall.cmd
var windowsUninstall string

//go:embed Uninstall.command
var macUninstall string

func uninstallLauncher() (string, []byte) {
	if runtime.GOOS == "windows" {
		return "Uninstall.cmd", []byte(strings.ReplaceAll(strings.ReplaceAll(windowsUninstall, "\r\n", "\n"), "\n", "\r\n"))
	}
	return "Uninstall.command", []byte(strings.ReplaceAll(macUninstall, "\r\n", "\n"))
}

// scripts/package.py pins the exact files shipped alongside release binaries.
var assetHash string

const legacyOwner = "nano-flow-cli\n"
const owner = "nano-flow-cli v2\n"

func programName() string {
	if runtime.GOOS == "windows" {
		return "flow.exe"
	}
	return "flow"
}
func stableExe(root string) string { return filepath.Join(root, "bin", programName()) }
func locations(root string) map[string]any {
	launcher, _ := uninstallLauncher()
	return map[string]any{"executablePath": stableExe(root), "extensionPath": filepath.Join(root, "extension"),
		"skillPath": filepath.Join(root, "skills", "nano-flow"), "uninstallPath": filepath.Join(root, launcher)}
}
func managed(root string) bool {
	data, err := os.ReadFile(filepath.Join(root, ".nano-flow"))
	return err == nil && (string(data) == owner || string(data) == legacyOwner)
}

func replaceFile(path string, data []byte, mode os.FileMode) error {
	fi, err := os.Lstat(path)
	if err == nil {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("目标不是普通文件：%s", path)
		}
		if old, e := os.ReadFile(path); e == nil && bytes.Equal(old, data) {
			if runtime.GOOS != "windows" && fi.Mode().Perm() != mode {
				return os.Chmod(path, mode)
			}
			return nil
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".nano-flow-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(mode)
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func loadAssets(src string) (map[string][]byte, error) {
	assets := map[string][]byte{}
	h := sha256.New()
	for _, name := range strings.Fields(assetList) {
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return nil, fmt.Errorf("请完整解压安装包：%w", err)
		}
		assets[name] = data
		fmt.Fprintf(h, "%x  %s\n", sha256.Sum256(data), name)
	}
	if assetHash != "" && fmt.Sprintf("%x", h.Sum(nil)) != assetHash {
		return nil, errors.New("安装包资源校验失败，请重新下载")
	}
	var m struct{ Version string }
	if json.Unmarshal(assets["extension/manifest.json"], &m) != nil || m.Version != version {
		return nil, fmt.Errorf("请使用同一版本 (%s) 的 CLI 和扩展", version)
	}
	return assets, nil
}

// Check every managed subdirectory before staging a file. Never traverse
// a symlink or directory junction inside the installation.
func ensureDirectory(root, relative string) error {
	dir := root
	for _, part := range strings.Split(filepath.Clean(relative), string(os.PathSeparator)) {
		dir = filepath.Join(dir, part)
		if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
			return err
		}
		fi, err := os.Lstat(dir)
		if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("安装目录不可用：%s", dir)
		}
	}
	return nil
}

func deploy(root, exe string) (string, error) {
	src := filepath.Dir(exe)
	if filepath.Clean(exe) == stableExe(root) && managed(root) {
		src = root
	}
	assets, err := loadAssets(src)
	if err != nil {
		return "", err
	}
	binary, err := os.ReadFile(exe)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(filepath.Dir(root), 0700); err != nil {
		return "", err
	}
	if err = ensureDirectory(root, "."); err != nil {
		return "", err
	}
	existing := managed(root)
	if !existing {
		entries, err := os.ReadDir(root)
		if err != nil {
			return "", err
		}
		if len(entries) != 0 {
			return "", fmt.Errorf("目录已有其他文件，未覆盖：%s", root)
		}
		if err = replaceFile(filepath.Join(root, ".nano-flow"), []byte(owner), 0600); err != nil {
			return "", err
		}
	}
	record, err := readReceipt(root)
	if err != nil {
		return "", err
	}
	if record == nil {
		marker, _ := os.ReadFile(filepath.Join(root, ".nano-flow"))
		legacy := string(marker) == legacyOwner
		record = &receipt{Files: map[string]string{}, PathAdded: legacy}
		if legacy { // v0.7.0 predates receipts.
			oldHost := filepath.Join("versions", "0.7.0", programName())
			if err := checkParents(root, oldHost); err != nil {
				return "", err
			}
			if b, err := os.ReadFile(filepath.Join(root, oldHost)); err == nil {
				record.Files[oldHost] = checksum(b)
			}
		}
	}
	// Use a versioned host so a browser holding the previous exe open
	// doesn't prevent installation of a new entry point.
	host := filepath.Join("versions", version, programName())
	for _, name := range append(strings.Fields(assetList), host, "bin/"+programName()) {
		if err = ensureDirectory(root, filepath.Dir(name)); err != nil {
			return "", err
		}
	}
	for name, data := range assets {
		if err = replaceFile(filepath.Join(root, name), data, 0600); err != nil {
			return "", err
		}
	}
	if err = replaceFile(filepath.Join(root, host), binary, 0700); err != nil {
		return "", err
	}
	if err = replaceFile(stableExe(root), binary, 0700); err != nil {
		return "", err
	}
	launcher, script := uninstallLauncher()
	if err = replaceFile(filepath.Join(root, launcher), script, 0700); err != nil {
		return "", err
	}
	for name, data := range assets {
		record.Files[filepath.FromSlash(name)] = checksum(data)
	}
	record.Files[launcher] = checksum(script)
	record.Files[host] = checksum(binary)
	record.Files[filepath.Join("bin", programName())] = record.Files[host]
	if err = record.save(root); err != nil {
		return "", err
	}
	if err = replaceFile(filepath.Join(root, ".nano-flow"), []byte(owner), 0600); err != nil {
		return "", err
	}
	return filepath.Join(root, host), nil
}

func configurePath(out map[string]any, root, existing string, add func(string) (string, error)) {
	if existing != "" {
		a, ea := os.Stat(existing)
		b, eb := os.Stat(stableExe(root))
		if ea != nil || eb != nil || !os.SameFile(a, b) {
			out["pathStatus"], out["conflictPath"] = "conflict", existing
			return
		}
	}
	state, err := add(filepath.Dir(stableExe(root)))
	out["pathStatus"] = state
	if err != nil {
		out["pathWarning"] = err.Error()
	}
}

// On Windows LookPath("flow") also searches the extraction directory.
func findFlow() string {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		if path, err := exec.LookPath(filepath.Join(dir, "flow")); err == nil {
			return path
		}
	}
	return ""
}

func setup() (map[string]any, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return nil, err
	}
	return setupFrom(exe, probeStatus)
}

func setupFrom(exe string, probe func() (map[string]any, error)) (map[string]any, error) {
	root, err := installRoot()
	if err != nil {
		return nil, err
	}
	existing := findFlow()
	status, err := probe()
	var ce *commandError
	if status["busy"] == true || (errors.As(err, &ce) && ce.code == "BUSY") {
		return nil, &commandError{"BUSY", "WAIT", "none", busyMessage, nil}
	}
	host, err := deploy(root, exe)
	if err != nil {
		return nil, err
	}
	if _, err = registerExecutable(host); err != nil {
		return nil, err
	}
	out := doctor(probe())
	hosts := out["hosts"].(map[string]string)
	if hosts["edge"] != host || hosts["chrome"] != host {
		return nil, errors.New("宿主注册校验失败")
	}
	configurePath(out, root, existing, addUserPath)
	if out["pathStatus"] == "added" {
		record, err := readReceipt(root)
		if err != nil {
			return nil, err
		}
		if record == nil {
			return nil, errors.New("安装记录丢失")
		}
		record.PathAdded = true
		if err = record.save(root); err != nil {
			return nil, err
		}
	}
	return out, nil
}
