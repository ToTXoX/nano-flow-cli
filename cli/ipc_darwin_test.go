package main

func register(manifest []byte) error {
	files, err := manifestPaths()
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := writeManifest(file, manifest); err != nil {
			return err
		}
	}
	return nil
}

func registeredHosts() map[string]string {
	files, _ := manifestPaths()
	found := map[string]string{}
	for name, file := range files {
		if host := readHost(file); host != "" {
			found[name] = host
		}
	}
	return found
}
