package main

import (
	"bytes"
	"os"
	"path/filepath"
)

func removeUserPath(_ string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	// The login shell may have changed since installation. Match the
	// exact block written by setup, never arbitrary user PATH lines.
	for _, name := range []string{".zprofile", ".bash_profile", ".bash_login", ".profile"} {
		path := filepath.Join(home, name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Contains(data, []byte(shellBlock)) {
			continue
		}
		updated := bytes.Replace(data, []byte(shellBlock), nil, 1)
		if err = replaceFile(path, updated, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func unregister(root string, disconnect func() error) (bool, error) {
	files, err := manifestPaths()
	if err != nil {
		return false, err
	}
	var owned []string
	for _, path := range files {
		if !matchesHost(path, root) {
			continue
		}
		if err = checkParents(filepath.Dir(path), filepath.Base(path)); err != nil {
			return false, err
		}
		owned = append(owned, path)
	}
	if len(owned) == 0 {
		return false, nil
	}
	if err = disconnect(); err != nil {
		return false, err
	}
	for _, path := range owned {
		if err = removeFile(path); err != nil {
			return false, err
		}
	}
	if socket, err := socketPath(false); err == nil {
		removeEmpty(filepath.Dir(socket))
	}
	return true, nil
}

func removeProgram(path string) error { return removeFile(path) }
