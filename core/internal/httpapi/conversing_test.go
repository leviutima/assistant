package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"assistant/internal/conversation"
	"assistant/internal/ids"
)

func TestOnlyTheOwnerTalks(t *testing.T) {
	w := newWorld(t)
	body := `{"id":"` + ids.New() + `","text":"oi"}`
	w.call("", "POST", "/v1/conversation/messages", body, http.StatusUnauthorized)
	w.call(w.token("life-hub-events", "x"), "POST", "/v1/conversation/messages", body, http.StatusForbidden)
	w.call(w.token("app", "user-2"), "GET", "/v1/conversation", "", http.StatusForbidden)

	owner := w.token("app", "user-1")
	reply := decode[conversation.Reply](t, w.call(owner, "POST", "/v1/conversation/messages", body, http.StatusOK))
	if len(reply.Messages) != 2 || reply.Messages[1].Author != conversation.Assistant {
		t.Fatalf("got %+v", reply)
	}
	page := decode[conversation.Reply](t, w.call(owner, "GET", "/v1/conversation?limit=1", "", http.StatusOK))
	if len(page.Messages) != 1 || page.Messages[0].ID != reply.Messages[1].ID {
		t.Fatalf("got %+v", page)
	}
	w.call(owner, "DELETE", "/v1/conversation", "", http.StatusNoContent)
}

func TestRefusesMessagesThatAreNotValid(t *testing.T) {
	w := newWorld(t)
	owner := w.token("app", "user-1")
	for _, body := range []string{
		`{"id":"1","text":"oi"}`, `{"id":"` + ids.New() + `","text":" "}`, `{"id":"` + ids.New() + `","text":"` + strings.Repeat("a", 501) + `"}`,
	} {
		w.call(owner, "POST", "/v1/conversation/messages", body, http.StatusBadRequest)
	}
	w.call(owner, "POST", "/v1/conversation/questions/x/confirm", "", http.StatusBadRequest)
	w.call(owner, "DELETE", "/v1/learned/"+ids.New(), "", http.StatusNotFound)
	w.call(owner, "GET", "/v1/learned", "", http.StatusOK)
}
