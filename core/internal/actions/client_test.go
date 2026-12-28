package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type fakeService struct {
	mutex    sync.Mutex
	tokens   int
	calls    []Call
	statuses []int
	delay    time.Duration
}

func (f *fakeService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if r.URL.Path == "/realm/protocol/openid-connect/token" {
		f.tokens++
		_, _ = fmt.Fprintf(w, `{"access_token":"t%d","expires_in":300}`, f.tokens)
		return
	}
	var call Call
	_ = json.NewDecoder(r.Body).Decode(&call)
	f.calls = append(f.calls, call)
	if len(f.statuses) > 0 {
		status := f.statuses[0]
		f.statuses = f.statuses[1:]
		if status == http.StatusGatewayTimeout {
			f.mutex.Unlock()
			time.Sleep(f.delay)
			f.mutex.Lock()
			return
		}
		w.WriteHeader(status)
		return
	}
	if r.Header.Get("Authorization") != fmt.Sprintf("Bearer t%d", f.tokens) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	_, _ = w.Write([]byte(`{"situation":"feito","undo":true}`))
}

func client(t *testing.T, service *fakeService) *Client {
	server := httptest.NewServer(service)
	t.Cleanup(server.Close)
	return NewClient(map[string]string{"casa": server.URL}, Credentials{Issuer: server.URL + "/realm", ClientID: "core", Secret: "s"},
		&http.Client{Timeout: 200 * time.Millisecond}, time.Now)
}

func TestRunsWithOneTokenAndRenewsIt(t *testing.T) {
	service := &fakeService{}
	c := client(t, service)
	for range 2 {
		if result, err := c.Run(context.Background(), "casa", "task.create", Call{}); err != nil || !result.Undo {
			t.Fatal(result, err)
		}
	}
	if service.tokens != 1 {
		t.Fatalf("asked for %d tokens", service.tokens)
	}
	service.statuses = []int{http.StatusUnauthorized}
	if _, err := c.Run(context.Background(), "casa", "task.create", Call{}); err != nil || service.tokens != 2 {
		t.Fatal(err, service.tokens)
	}
}

func TestAsksAgainWithTheSameIDWhenTheAnswerIsLost(t *testing.T) {
	service := &fakeService{statuses: []int{http.StatusGatewayTimeout}, delay: 400 * time.Millisecond}
	c := client(t, service)
	if _, err := c.Run(context.Background(), "casa", "task.create", Call{RequestID: "r1"}); err != nil {
		t.Fatal(err)
	}
	if len(service.calls) != 2 || service.calls[0].RequestID != "r1" || service.calls[1].RequestID != "r1" {
		t.Fatalf("got %+v", service.calls)
	}
}

func TestTellsTheFailuresApart(t *testing.T) {
	for status, expected := range map[int]error{503: ErrUnavailable, 502: ErrUnavailable, 403: ErrRefused, 500: ErrUncertain} {
		service := &fakeService{statuses: []int{status, status}}
		if _, err := client(t, service).Run(context.Background(), "casa", "task.create", Call{}); !errors.Is(err, expected) {
			t.Errorf("status %d: got %v", status, err)
		}
	}
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	c := NewClient(map[string]string{"casa": closed.URL}, Credentials{Issuer: closed.URL}, http.DefaultClient, time.Now)
	if _, err := c.Run(context.Background(), "casa", "x", Call{}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("got %v", err)
	}
	if _, err := c.Run(context.Background(), "outro", "x", Call{}); !errors.Is(err, ErrUnavailable) || c.Reaches("outro") {
		t.Errorf("got %v", err)
	}
}
