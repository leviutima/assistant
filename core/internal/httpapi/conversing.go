package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"assistant/internal/conversation"
	"assistant/internal/identity"
	"assistant/internal/ids"
)

const (
	defaultMessages = 50
	maxMessages     = 200
)

func (s *Server) readConversation(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	values := r.URL.Query()
	limit, err := count(values.Get("limit"), defaultMessages, maxMessages)
	if err != nil {
		return err
	}
	before := int64(0)
	if text := values.Get("before"); text != "" {
		if before, err = strconv.ParseInt(text, 10, 64); err != nil || before < 1 {
			return invalid("before must be a positive number")
		}
	}
	reply, err := s.conversation.History(r.Context(), before, limit)
	if err != nil {
		return err
	}
	respond(w, http.StatusOK, reply)
	return nil
}

func (s *Server) say(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	var body struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	if err := read(w, r, &body); err != nil {
		return err
	}
	if !ids.Valid(body.ID) || strings.TrimSpace(body.Text) == "" || utf8.RuneCountInString(body.Text) > conversation.MaxText {
		return invalid("A message needs an id and a text with up to " + strconv.Itoa(conversation.MaxText) + " characters")
	}
	reply, err := s.conversation.Say(context.WithoutCancel(r.Context()), body.ID, body.Text)
	if err != nil {
		return err
	}
	respond(w, http.StatusOK, reply)
	return nil
}

func (s *Server) choose(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	var body struct {
		Option string `json:"option"`
	}
	if err := read(w, r, &body); err != nil {
		return err
	}
	return s.onItem(w, r, func(ctx context.Context, id string) (conversation.Reply, error) {
		return s.conversation.Choose(ctx, id, body.Option)
	})
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	return s.onItem(w, r, s.conversation.Confirm)
}

func (s *Server) dismiss(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	return s.onItem(w, r, s.conversation.Dismiss)
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	return s.onItem(w, r, s.conversation.Undo)
}

func (s *Server) onItem(w http.ResponseWriter, r *http.Request, work func(context.Context, string) (conversation.Reply, error)) error {
	id := r.PathValue("id")
	if !ids.Valid(id) {
		return invalid("The id is not valid")
	}
	reply, err := work(context.WithoutCancel(r.Context()), id)
	if err != nil {
		return err
	}
	respond(w, http.StatusOK, reply)
	return nil
}

func (s *Server) eraseConversation(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	if err := s.conversation.Erase(r.Context()); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) listLearned(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	found, err := s.conversation.Learned(r.Context())
	if err != nil {
		return err
	}
	respond(w, http.StatusOK, found)
	return nil
}

func (s *Server) forgetLearned(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	id := r.PathValue("id")
	if !ids.Valid(id) {
		return invalid("The id is not valid")
	}
	found, err := s.conversation.Forget(r.Context(), id)
	if err != nil {
		return err
	}
	if !found {
		return problem{http.StatusNotFound, "not_found", "This phrase does not exist"}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
