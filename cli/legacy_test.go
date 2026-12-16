package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func writeManifest(file string, manifest []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	return replaceFile(file, manifest, 0600)
}

func registerExecutable(exe string) (map[string]any, error) {
	data, err := json.MarshalIndent(map[string]any{
		"name": hostName, "description": "Flow CLI", "path": exe, "type": "stdio",
		"allowed_origins": []string{origin},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	if err = register(data); err != nil {
		return nil, err
	}
	return map[string]any{"host": exe, "browsers": []string{"edge", "chrome"}}, nil
}

// A host is usable only if the manifest still points to a real program and
// permits this extension alone. Never launch a program found in a manifest.
func readHost(file string) string {
	path := manifestHost(file)
	if !isProgram(path) {
		return ""
	}
	return path
}
