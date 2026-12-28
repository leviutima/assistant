package notices_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"assistant/internal/notices"
)

func TestSendsTheNotification(t *testing.T) {
	var body map[string]any
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(status)
	}))
	defer server.Close()
	sender := notices.NewNtfy(server.URL, "secret-topic", server.Client())
	if err := sender.Push(context.Background(), "Oi", 4); err != nil {
		t.Fatal(err)
	}
	if body["topic"] != "secret-topic" || body["message"] != "Oi" || body["priority"] != 4.0 || body["title"] != "Argos" {
		t.Fatalf("got %v", body)
	}
	status = http.StatusTooManyRequests
	if err := sender.Push(context.Background(), "Oi", 4); err == nil {
		t.Fatal("a refused notification must be tried again")
	}
	server.Close()
	if err := sender.Push(context.Background(), "Oi", 4); err == nil || strings.Contains(err.Error(), "secret-topic") {
		t.Fatalf("got %v", err)
	}
}
