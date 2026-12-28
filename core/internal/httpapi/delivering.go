package httpapi

import (
	"fmt"
	"net/http"

	"assistant/internal/delivery"
)

const unchanging = "public, max-age=31536000, immutable"

type Delivery struct {
	Update   *delivery.Update
	Releases *delivery.Releases
}

func (s *Server) readUpdate(w http.ResponseWriter, r *http.Request) {
	header := w.Header()
	header.Set("Cache-Control", "private, max-age=0")
	header.Set("expo-protocol-version", "1")
	header.Set("expo-sfv-version", "0")
	update := s.delivery.Update
	if !update.For(r.Header.Get("expo-platform"), r.Header.Get("expo-runtime-version"), r.Header.Get("expo-current-update-id")) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	header.Set("Content-Type", "application/expo+json")
	header.Set("expo-signature", fmt.Sprintf(`sig="%s", keyid="main", alg="rsa-v1_5-sha256"`, update.Signature))
	_, _ = w.Write(update.Manifest)
}

func (s *Server) readUpdateFile(w http.ResponseWriter, r *http.Request) {
	file, found := s.delivery.Update.File(r.PathValue("hash"))
	if !found {
		s.fail(w, r, problem{http.StatusNotFound, "not_found", "This file does not exist"})
		return
	}
	w.Header().Set("Cache-Control", unchanging)
	w.Header().Set("Content-Type", file.Type)
	http.ServeFile(w, r, file.Path)
}

func (s *Server) readRelease(w http.ResponseWriter, r *http.Request) {
	release, err := s.delivery.Releases.Latest()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	respond(w, http.StatusOK, map[string]any{"release": release})
}

func (s *Server) readReleaseFile(w http.ResponseWriter, r *http.Request) {
	path, found := s.delivery.Releases.Path(r.PathValue("code"))
	if !found {
		s.fail(w, r, problem{http.StatusNotFound, "not_found", "This version does not exist"})
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	http.ServeFile(w, r, path)
}
