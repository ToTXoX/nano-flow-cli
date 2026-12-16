package main

import (
	"os"
	"path/filepath"
)

func browserPaths(name string) []string {
	app := "Google Chrome"
	if name == "edge" {
		app = "Microsoft Edge"
	}
	binary := filepath.Join("Applications", app+".app", "Contents", "MacOS", app)
	paths := []string{"/" + binary}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, binary))
	}
	return paths
}
