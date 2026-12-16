package main

import (
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
)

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
