package delivery

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, directory, name, content string) {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func places(t *testing.T) (Places, *rsa.PrivateKey) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	found := Places{Update: t.TempDir(), App: t.TempDir(), Public: "https://argos.example", Issuer: "https://login.example/realms/home"}
	write(t, found.App, keyFile, string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})))
	write(t, found.Update, "metadata.json", `{"fileMetadata":{"android":{"bundle":"_expo/a.hbc","assets":[{"path":"assets\\b","ext":"ttf"}]}}}`)
	write(t, found.Update, "update.json", `{"createdAt":"2026-12-28T18:00:00.000Z","runtimeVersion":"0.2.0"}`)
	write(t, found.Update, "expo-config.json", `{"name":"Argos","extra":{"router":{}}}`)
	write(t, found.Update, "_expo/a.hbc", "code")
	write(t, found.Update, "assets/b", "font")
	return found, key
}

func TestSignsTheUpdateWithTheAddressesOfThisServer(t *testing.T) {
	where, key := places(t)
	update, err := ReadUpdate(where)
	if err != nil {
		t.Fatal(err)
	}
	signature, _ := base64.StdEncoding.DecodeString(update.Signature)
	digest := sha256.Sum256(update.Manifest)
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], signature); err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		ID          string
		CreatedAt   string
		LaunchAsset struct{ Hash, URL string }
		Assets      []struct{ FileExtension, ContentType string }
		Extra       struct {
			ExpoClient struct{ Extra map[string]any }
		}
	}
	if err := json.Unmarshal(update.Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	extra := manifest.Extra.ExpoClient.Extra
	if extra["assistantUrl"] != where.Public || extra["issuer"] != where.Issuer || extra["router"] == nil {
		t.Fatalf("got %v", extra)
	}
	if manifest.LaunchAsset.URL != where.Public+"/app/update/files/"+manifest.LaunchAsset.Hash || manifest.Assets[0].FileExtension != ".ttf" || manifest.Assets[0].ContentType != "font/ttf" {
		t.Fatalf("got %s", update.Manifest)
	}
	if file, found := update.File(manifest.LaunchAsset.Hash); !found || filepath.Base(file.Path) != "a.hbc" {
		t.Fatalf("got %v %v", file, found)
	}
	again, err := ReadUpdate(where)
	if err != nil || again.ID != update.ID || len(update.ID) != 36 {
		t.Fatalf("the id changed: %v %v", again, err)
	}
	if !update.For("android", "0.2.0", "") || update.For("android", "0.2.0", strings.ToUpper(update.ID)) || update.For("android", "0.1.0", "") || update.For("ios", "0.2.0", "") {
		t.Fatal("offered to the wrong app")
	}
}

func TestOffersNothingWithoutAnUpdate(t *testing.T) {
	where, _ := places(t)
	empty := where
	empty.Update = t.TempDir()
	if update, err := ReadUpdate(empty); update != nil || err != nil {
		t.Fatalf("got %v %v", update, err)
	}
	noKey := where
	noKey.App = t.TempDir()
	if update, err := ReadUpdate(noKey); update != nil || err == nil {
		t.Fatalf("got %v %v", update, err)
	}
	var none *Update
	if _, found := none.File("x"); found || none.For("android", "0.2.0", "") {
		t.Fatal("nothing should be offered")
	}
}

func TestRefusesFilesOutsideTheFolder(t *testing.T) {
	where, _ := places(t)
	write(t, where.Update, "metadata.json", `{"fileMetadata":{"android":{"bundle":"../secret","assets":[]}}}`)
	if _, err := ReadUpdate(where); err == nil {
		t.Fatal("accepted a file outside the folder")
	}
}

func TestOffersTheReleaseOnlyWhenTheFileIsWhole(t *testing.T) {
	app := t.TempDir()
	releases := NewReleases(app)
	if found, err := releases.Latest(); found != nil || err != nil {
		t.Fatalf("got %v %v", found, err)
	}
	write(t, app, "releases/release.json", `{"versionCode":2,"version":"0.2.0","size":3,"sha256":"`+strings.Repeat("a", 64)+`"}`)
	write(t, app, "releases/argos-2.apk", "ap")
	if found, err := releases.Latest(); found != nil || err == nil {
		t.Fatalf("got %v %v", found, err)
	}
	write(t, app, "releases/argos-2.apk", "apk")
	if found, err := releases.Latest(); err != nil || found.VersionCode != 2 {
		t.Fatalf("got %v %v", found, err)
	}
	for code, want := range map[string]bool{"2": true, "3": false, "../2": false, "0": false} {
		if _, found := releases.Path(code); found != want {
			t.Errorf("%s: got %v", code, found)
		}
	}
}
