package delivery

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

var digest = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Release struct {
	VersionCode int    `json:"versionCode"`
	Version     string `json:"version"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
}

type Releases struct{ directory string }

func NewReleases(app string) *Releases {
	if app == "" {
		return &Releases{}
	}
	return &Releases{directory: filepath.Join(app, "releases")}
}

func (r *Releases) Latest() (*Release, error) {
	if r.directory == "" {
		return nil, nil
	}
	var found Release
	if err := readJSON(r.directory, "release.json", &found); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if found.VersionCode < 1 || found.Version == "" || found.Size < 1 || !digest.MatchString(found.SHA256) {
		return nil, errors.New("release.json is not valid")
	}
	about, err := os.Stat(r.path(found.VersionCode))
	if err != nil {
		return nil, err
	}
	if about.Size() != found.Size {
		return nil, fmt.Errorf("the published app has %d bytes and should have %d", about.Size(), found.Size)
	}
	return &found, nil
}

func (r *Releases) Path(code string) (string, bool) {
	number, err := strconv.Atoi(code)
	if err != nil || number < 1 || r.directory == "" {
		return "", false
	}
	path := r.path(number)
	about, err := os.Stat(path)
	return path, err == nil && about.Mode().IsRegular()
}

func (r *Releases) path(code int) string {
	return filepath.Join(r.directory, fmt.Sprintf("argos-%d.apk", code))
}
