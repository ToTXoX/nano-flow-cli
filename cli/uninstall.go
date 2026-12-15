package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

const receiptFile = ".nano-flow-files.json"

type receipt struct {
	Files     map[string]string `json:"files"`
	PathAdded bool              `json:"pathAdded"`
}

func checksum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func (r *receipt) save(root string) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return replaceFile(filepath.Join(root, receiptFile), data, 0600)
}

func readReceipt(root string) (*receipt, error) {
	path := filepath.Join(root, receiptFile)
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, errors.New("安装记录不是普通文件")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r receipt
	if json.Unmarshal(data, &r) != nil || r.Files == nil {
		return nil, errors.New("安装记录损坏，请先检查安装目录")
	}
	return &r, nil
}

// Never take deletion paths from the receipt. Only use checksums for
// known assets and versioned executables under the managed root.
var versionDir = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func checkParents(root, name string) error {
	dir := root
	for _, part := range strings.Split(filepath.Dir(name), string(os.PathSeparator)) {
		dir = filepath.Join(dir, part)
		fi, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("未操作链接或异常目录 %s", dir)
		}
	}
	return nil
}

func inInstall(root, host string) bool {
	if host == stableExe(root) {
		return true
	}
	dir := filepath.Dir(host)
	return filepath.Dir(dir) == filepath.Join(root, "versions") && versionDir.MatchString(filepath.Base(dir)) && filepath.Base(host) == programName()
}

func matchesHost(path, root string) bool {
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	host := manifestHost(path)
	if host == "" {
		return false
	}
	if root != "" {
		return inInstall(root, host)
	}
	// In-place installs have no managed directory. Match our manifest,
	// but never delete the external executable or its directory.
	data, err := os.ReadFile(path)
	var m struct{ Description string }
	return err == nil && json.Unmarshal(data, &m) == nil && m.Description == "Flow CLI" && filepath.Base(host) == programName()
}

func disconnectHost() error {
	conn, err := dialIPC()
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return nil
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	return disconnectClient(conn)
}

func disconnectClient(conn net.Conn) error {
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	q, err := newRequest("disconnect")
	if err != nil {
		return err
	}
	if err = sendJSON(conn, q); err != nil {
		return err
	}
	data, err := readFrame(conn, 4096)
	var reply Reply
	if err != nil || json.Unmarshal(data, &reply) != nil || reply.ID != q.ID || !reply.Done || reply.Error != "" {
		if reply.ID == q.ID && reply.Error == busyMessage {
			return &commandError{"BUSY", "WAIT", "none", busyMessage, nil}
		}
		return &commandError{"DISCONNECT_REQUIRED", "DISCONNECT", "none", "请先关闭浏览器中的纸船开关，再运行卸载。", nil}
	}
	return nil
}

func removeFile(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Only remove an actual empty directory. Unexpected files and pictures stay.
func removeEmpty(path string) {
	if info, err := os.Lstat(path); err == nil && info.IsDir() {
		if entries, err := os.ReadDir(path); err == nil && len(entries) == 0 {
			os.Remove(path)
		}
	}
}

func uninstallFiles(root string, r *receipt) ([]string, error) {
	names := strings.Fields(assetList)
	launcher, _ := uninstallLauncher()
	if r != nil {
		names = append(names, launcher)
	}
	if err := checkParents(root, filepath.Join("versions", "host")); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(root, "versions"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() && versionDir.MatchString(entry.Name()) && (r != nil || entry.Name() == "0.7.0") {
			names = append(names, filepath.Join("versions", entry.Name(), programName()))
		}
	}
	// Keep the stable command until the other files are gone so errors
	// can be retried from the same location.
	names = append(names, filepath.Join("bin", programName()))
	var files []string
	for _, name := range names {
		name = filepath.FromSlash(name)
		if err := checkParents(root, name); err != nil {
			return nil, err
		}
		path := filepath.Join(root, name)
		fi, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !fi.Mode().IsRegular() {
			continue
		}
		if r != nil {
			hash, ok := r.Files[name]
			if !ok {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			if checksum(data) != hash {
				continue
			}
		}
		files = append(files, path)
	}
	return files, nil
}

func removeInstall(root string, files []string) error {
	dirs := map[string]bool{}
	for _, path := range files {
		for dir := filepath.Dir(path); dir != root; dir = filepath.Dir(dir) {
			dirs[dir] = true
		}
		if filepath.Base(path) == programName() {
			if err := removeProgram(path); err != nil {
				return err
			}
		} else if err := removeFile(path); err != nil {
			return err
		}
	}
	if err := removeFile(filepath.Join(root, receiptFile)); err != nil {
		return err
	}
	if err := removeFile(filepath.Join(root, ".nano-flow")); err != nil {
		return err
	}
	var ordered []string
	for dir := range dirs {
		ordered = append(ordered, dir)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ordered)))
	for _, dir := range ordered {
		removeEmpty(dir)
	}
	removeEmpty(root)
	return nil
}

func uninstall(disconnect func() error) (map[string]any, error) {
	root, err := installRoot()
	if err != nil {
		return nil, err
	}
	if err = checkParents(root, ".nano-flow"); err != nil {
		return nil, err
	}
	var files []string
	var r *receipt
	marker, err := os.Lstat(filepath.Join(root, ".nano-flow"))
	if os.IsNotExist(err) {
		root = "" // Only in-place registrations can be removed.
	} else {
		if err != nil {
			return nil, err
		}
		if !marker.Mode().IsRegular() || !managed(root) {
			return nil, errors.New("无法确认安装目录归属，已停止卸载")
		}
		r, err = readReceipt(root)
		if err != nil {
			return nil, err
		}
		if r == nil {
			ownerData, err := os.ReadFile(filepath.Join(root, ".nano-flow"))
			if err != nil || string(ownerData) != legacyOwner {
				return nil, errors.New("安装记录丢失，请用完整安装包运行 setup 修复后重试")
			}
		}
		files, err = uninstallFiles(root, r)
		if err != nil {
			return nil, err
		}
	}
	registered, err := unregister(root, disconnect)
	if err != nil {
		return nil, err
	}
	if root == "" && !registered {
		return map[string]any{"code": "NOT_INSTALLED", "message": "未找到可卸载的 Nano Flow 安装。"}, nil
	}
	if root != "" {
		if r == nil || r.PathAdded {
			if err = removeUserPath(filepath.Dir(stableExe(root))); err != nil {
				return nil, err
			}
		}
		if err = removeInstall(root, files); err != nil {
			return nil, err
		}
	}
	_, err = os.Stat(root)
	message := "已卸载 Nano Flow。请在 Edge 或 Chrome 的扩展管理页移除纸船扩展。"
	if root == "" {
		message = "已移除原地安装的宿主注册。原程序和解压文件已保留，请在浏览器中移除扩展。"
	}
	return map[string]any{"code": "UNINSTALLED", "hostUnregistered": registered, "filesPreserved": root != "" && err == nil,
		"action": "REMOVE_BROWSER_EXTENSION", "message": message}, nil
}
