package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"assistant/internal/identity"
	"assistant/internal/postgres"
)

const (
	defaultEvents = 50
	maxEvents     = 200
	defaultDays   = 7
	maxDays       = 366
)

func (s *Server) listServices(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	found, err := s.history.Services(r.Context())
	if err != nil {
		return err
	}
	respond(w, http.StatusOK, found)
	return nil
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	values := r.URL.Query()
	limit, err := count(values.Get("limit"), defaultEvents, maxEvents)
	if err != nil {
		return err
	}
	query := postgres.EventQuery{Service: values.Get("service"), Type: values.Get("type"), Limit: limit}
	if text := values.Get("before"); text != "" {
		before, err := time.Parse(time.RFC3339Nano, text)
		if err != nil {
			return invalid("before must be a date and time")
		}
		query.Before = &before
	}
	found, err := s.history.Events(r.Context(), query)
	if err != nil {
		return err
	}
	respond(w, http.StatusOK, found)
	return nil
}

func (s *Server) listHours(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	values := r.URL.Query()
	service, name := values.Get("service"), values.Get("name")
	if service == "" || name == "" {
		return invalid("service and name are required")
	}
	days, err := count(values.Get("days"), defaultDays, maxDays)
	if err != nil {
		return err
	}
	found, err := s.history.Hours(r.Context(), service, name, s.now().AddDate(0, 0, -days))
	if err != nil {
		return err
	}
	respond(w, http.StatusOK, found)
	return nil
}

func count(text string, standard, limit int) (int, error) {
	if text == "" {
		return standard, nil
	}
	number, err := strconv.Atoi(text)
	if err != nil || number < 1 || number > limit {
		return 0, invalid("The number must be between 1 and " + strconv.Itoa(limit))
	}
	return number, nil
}
