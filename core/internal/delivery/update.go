package delivery

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const keyFile = "update-key.pem"

type Places struct {
	Update string
	App    string
	Public string
	Issuer string
}

type Update struct {
	ID             string
	RuntimeVersion string
	Manifest       []byte
	Signature      string
	files          map[string]File
}

func ReadUpdate(places Places) (*Update, error) {
	if places.Update == "" || places.Public == "" {
		return nil, nil
	}
	found, err := readBundle(places.Update)
	if err != nil || found == nil {
		return nil, err
	}
	key, err := readKey(filepath.Join(places.App, keyFile))
	if err != nil {
		return nil, err
	}
	content := describeUpdate(found, places)
	plain, err := json.Marshal(content)
	if err != nil {
		return nil, err
	}
	update := &Update{ID: identify(plain), RuntimeVersion: found.RuntimeVersion, files: map[string]File{found.Launch.Hash: found.Launch}}
	for _, asset := range found.Assets {
		update.files[asset.Hash] = asset
	}
	content["id"] = update.ID
	if update.Manifest, err = json.Marshal(content); err != nil {
		return nil, err
	}
	digest := sha256.Sum256(update.Manifest)
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return nil, err
	}
	update.Signature = base64.StdEncoding.EncodeToString(signature)
	return update, nil
}

func (u *Update) For(platform, runtimeVersion, current string) bool {
	return u != nil && platform == "android" && runtimeVersion == u.RuntimeVersion && !strings.EqualFold(current, u.ID)
}

func (u *Update) File(hash string) (File, bool) {
	if u == nil {
		return File{}, false
	}
	file, found := u.files[hash]
	return file, found
}

func describeUpdate(found *bundle, places Places) map[string]any {
	asset := func(file File) map[string]any {
		return map[string]any{
			"hash": file.Hash, "key": file.Key, "contentType": file.Type, "fileExtension": file.Extension,
			"url": places.Public + "/app/update/files/" + file.Hash,
		}
	}
	assets := make([]map[string]any, len(found.Assets))
	for index, file := range found.Assets {
		assets[index] = asset(file)
	}
	extra := map[string]any{}
	if given, ok := found.Config["extra"].(map[string]any); ok {
		maps.Copy(extra, given)
	}
	extra["assistantUrl"], extra["issuer"] = places.Public, places.Issuer
	config := maps.Clone(found.Config)
	config["extra"] = extra
	return map[string]any{
		"createdAt": found.CreatedAt.UTC().Format(time.RFC3339Nano), "runtimeVersion": found.RuntimeVersion,
		"launchAsset": asset(found.Launch), "assets": assets, "metadata": map[string]any{},
		"extra": map[string]any{"expoClient": config},
	}
}

func identify(content []byte) string {
	sum := sha256.Sum256(content)
	sum[6], sum[8] = sum[6]&0x0f|0x80, sum[8]&0x3f|0x80
	text := hex.EncodeToString(sum[:16])
	return strings.Join([]string{text[:8], text[8:12], text[12:16], text[16:20], text[20:]}, "-")
}

func readKey(path string) (*rsa.PrivateKey, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(content)
	if block == nil {
		return nil, fmt.Errorf("%s is not a PEM key", keyFile)
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read", keyFile)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("the update key must be RSA")
	}
	return key, nil
}
