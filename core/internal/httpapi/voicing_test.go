package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"assistant/internal/httpapi"
	"assistant/internal/voice"
)

type ear struct {
	names []string
	err   error
}

func (e *ear) Hear(_ context.Context, _ []byte, names []string) (string, error) {
	e.names = names
	return "como está o servidor", e.err
}

type mouth struct{ err error }

func (m *mouth) Speak(context.Context, string) ([]byte, error) { return []byte("RIFF"), m.err }

func TestHearsAndSpeaksOnlyForTheOwner(t *testing.T) {
	w := newWorld(t)
	owner, stranger, service := w.token("app", "user-1"), w.token("app", "user-2"), w.token("life-hub-events", "x")
	w.call(service, "PUT", "/v1/services/life-hub", registration, http.StatusNoContent)
	w.call(owner, "POST", "/v1/voice/hear", "audio", http.StatusServiceUnavailable)
	w.call(owner, "POST", "/v1/voice/speak", `{"text":"Oi"}`, http.StatusServiceUnavailable)

	hearing, speaking := &ear{}, &mouth{}
	w.parts.Listener, w.parts.Speaker = hearing, speaking
	w.api = httpapi.New(w.parts)
	for _, token := range []string{stranger, service} {
		w.call(token, "POST", "/v1/voice/hear", "audio", http.StatusForbidden)
		w.call(token, "POST", "/v1/voice/speak", `{"text":"Oi"}`, http.StatusForbidden)
	}
	heard := decode[struct{ Text string }](t, w.call(owner, "POST", "/v1/voice/hear", "audio", http.StatusOK))
	if heard.Text != "como está o servidor" || !slices.Equal(hearing.names, []string{"Servidor"}) {
		t.Fatalf("got %v with %v", heard, hearing.names)
	}
	if audio := w.call(owner, "POST", "/v1/voice/speak", `{"text":"Oi"}`, http.StatusOK); string(audio) != "RIFF" {
		t.Fatalf("got %q", audio)
	}
	w.call(owner, "POST", "/v1/voice/hear", "", http.StatusBadRequest)
	w.call(owner, "POST", "/v1/voice/hear", strings.Repeat("a", 3<<20), http.StatusRequestEntityTooLarge)
	w.call(owner, "POST", "/v1/voice/speak", `{"text":" "}`, http.StatusBadRequest)
	hearing.err = voice.ErrNothing
	w.call(owner, "POST", "/v1/voice/hear", "audio", http.StatusUnprocessableEntity)
}

func TestOffersNothingToTheAppBeforeAnUpdate(t *testing.T) {
	w := newWorld(t)
	w.call("", "GET", "/app/update", "", http.StatusNoContent)
	w.call("", "GET", "/app/update/files/x", "", http.StatusNotFound)
	if body := w.call("", "GET", "/app/release", "", http.StatusOK); strings.TrimSpace(string(body)) != `{"release":null}` {
		t.Fatalf("got %s", body)
	}
	w.call("", "GET", "/app/release/2/argos.apk", "", http.StatusNotFound)
	recorder := httptest.NewRecorder()
	w.api.ServeHTTP(recorder, httptest.NewRequest("GET", "/app/update", nil))
	if recorder.Header().Get("expo-protocol-version") != "1" {
		t.Fatal("the app needs the version of the protocol")
	}
}
