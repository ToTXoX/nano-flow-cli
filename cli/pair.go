package main

import (
	"crypto/hmac"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const pairAsset = "extension/pair.json"
const bindingFile = ".nano-flow-project.json"

func readPair(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, pairAsset))
	if err != nil {
		return "", err
	}
	var key string
	if json.Unmarshal(data, &key) != nil || len(key) != 64 {
		return "", errors.New("本机扩展配对文件损坏，请重新安装。")
	}
	if _, err = hex.DecodeString(key); err != nil {
		return "", err
	}
	return key, nil
}

func pairAssetData(root string) ([]byte, error) {
	key, err := readPair(root)
	if os.IsNotExist(err) {
		buf := make([]byte, 32)
		if _, err = rand.Read(buf); err != nil {
			return nil, err
		}
		key = hex.EncodeToString(buf)
	} else if err != nil {
		return nil, err
	}
	return json.Marshal(key)
}

type projectRecord struct {
	binding
	MAC string
}

func (b binding) sign(key string) string {
	return proof(key, "binding:"+b.Browser+":"+b.Profile+":"+b.Project)
}

func loadBinding(root, key string) (binding, error) {
	var rec projectRecord
	data, err := os.ReadFile(filepath.Join(root, bindingFile))
	if os.IsNotExist(err) {
		return binding{}, nil
	}
	if err != nil {
		return binding{}, err
	}
	if json.Unmarshal(data, &rec) != nil || !hmac.Equal([]byte(rec.MAC), []byte(rec.sign(key))) || !projectKey.MatchString(rec.Project) || !identifier.MatchString(rec.Profile) {
		return binding{}, errors.New("无法确认已保存的项目记录，请检查 " + bindingFile)
	}
	return rec.binding, nil
}

func saveBinding(root, key string, b binding) error {
	if _, err := loadBinding(root, key); err != nil {
		return err
	}
	data, err := json.Marshal(projectRecord{b, b.sign(key)})
	if err != nil {
		return err
	}
	return replaceFile(filepath.Join(root, bindingFile), data, 0600)
}

func clearBinding(root, key string) error {
	saved, err := loadBinding(root, key)
	if err != nil || saved.Project == "" {
		return err
	}
	return removeFile(filepath.Join(root, bindingFile))
}
