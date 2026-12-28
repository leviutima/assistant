package delivery

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var contentTypes = map[string]string{
	"gif": "image/gif", "jpeg": "image/jpeg", "jpg": "image/jpeg", "json": "application/json", "otf": "font/otf",
	"png": "image/png", "svg": "image/svg+xml", "ttf": "font/ttf", "webp": "image/webp", "xml": "application/xml",
}

type File struct {
	Hash      string
	Key       string
	Type      string
	Extension string
	Path      string
}

type bundle struct {
	CreatedAt      time.Time
	RuntimeVersion string
	Config         map[string]any
	Launch         File
	Assets         []File
}

func readBundle(directory string) (*bundle, error) {
	var metadata struct {
		FileMetadata struct {
			Android struct {
				Bundle string `json:"bundle"`
				Assets []struct {
					Path string `json:"path"`
					Ext  string `json:"ext"`
				} `json:"assets"`
			} `json:"android"`
		} `json:"fileMetadata"`
	}
	if err := readJSON(directory, "metadata.json", &metadata); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var about struct {
		CreatedAt      time.Time `json:"createdAt"`
		RuntimeVersion string    `json:"runtimeVersion"`
	}
	if err := readJSON(directory, "update.json", &about); err != nil {
		return nil, err
	}
	found := &bundle{CreatedAt: about.CreatedAt, RuntimeVersion: about.RuntimeVersion}
	if err := readJSON(directory, "expo-config.json", &found.Config); err != nil {
		return nil, err
	}
	android := metadata.FileMetadata.Android
	if android.Bundle == "" || found.RuntimeVersion == "" {
		return nil, errors.New("the app update has no bundle or no version")
	}
	var err error
	if found.Launch, err = describe(directory, android.Bundle, "bundle", "application/javascript"); err != nil {
		return nil, err
	}
	for _, asset := range android.Assets {
		kind, known := contentTypes[strings.ToLower(asset.Ext)]
		if !known {
			kind = "application/octet-stream"
		}
		file, err := describe(directory, asset.Path, asset.Ext, kind)
		if err != nil {
			return nil, err
		}
		found.Assets = append(found.Assets, file)
	}
	return found, nil
}

func describe(directory, name, extension, kind string) (File, error) {
	name = filepath.FromSlash(strings.ReplaceAll(name, `\`, "/"))
	if !filepath.IsLocal(name) {
		return File{}, fmt.Errorf("the app update points outside its folder: %s", name)
	}
	path := filepath.Join(directory, name)
	content, err := os.ReadFile(path)
	if err != nil {
		return File{}, err
	}
	hash, key := sha256.Sum256(content), md5.Sum(content)
	return File{
		Hash: base64.RawURLEncoding.EncodeToString(hash[:]), Key: hex.EncodeToString(key[:]),
		Type: kind, Extension: "." + extension, Path: path,
	}, nil
}

func readJSON(directory, name string, into any) error {
	content, err := os.ReadFile(filepath.Join(directory, name))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(content, into); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
