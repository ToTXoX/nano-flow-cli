package main

import (
	"os"
	"path/filepath"
)

func browserPaths(name string) []string {
	var paths []string
	for _, root := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		dir := os.Getenv(root)
		if !filepath.IsAbs(dir) {
			continue
		}
		if name == "chrome" {
			paths = append(paths, filepath.Join(dir, "Google", "Chrome", "Application", "chrome.exe"))
		} else {
			paths = append(paths, filepath.Join(dir, "Microsoft", "Edge", "Application", "msedge.exe"))
		}
	}
	return paths
}
