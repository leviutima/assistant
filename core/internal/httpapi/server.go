package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"assistant/internal/conversation"
	"assistant/internal/identity"
	"assistant/internal/postgres"
)

const maxBody = 5 << 20

type TokenVerifier interface {
	Verify(ctx context.Context, token string) (identity.Principal, error)
}

type Server struct {
	access       identity.Access
	verifier     TokenVerifier
	history      *postgres.History
	conversation *conversation.Engine
	delivery     Delivery
	listener     Listener
	speaker      Speaker
	now          func() time.Time
	logger       *slog.Logger
	draining     atomic.Bool
	mux          *http.ServeMux
}

type handler func(w http.ResponseWriter, r *http.Request, caller identity.Caller) error

type problem struct {
	Status  int    `json:"statusCode"`
	Code    string `json:"error"`
	Message string `json:"message"`
}

func (p problem) Error() string { return p.Message }

type Parts struct {
	Access       identity.Access
	Verifier     TokenVerifier
	History      *postgres.History
	Conversation *conversation.Engine
	Delivery     Delivery
	Listener     Listener
	Speaker      Speaker
	Now          func() time.Time
	Logger       *slog.Logger
}

func New(parts Parts) *Server {
	server := &Server{
		access: parts.Access, verifier: parts.Verifier, history: parts.History, conversation: parts.Conversation,
		delivery: parts.Delivery, listener: parts.Listener, speaker: parts.Speaker, now: parts.Now, logger: parts.Logger,
		mux: http.NewServeMux(),
	}
	server.mux.HandleFunc("GET /health/live", server.live)
	server.mux.HandleFunc("GET /health/ready", server.ready)
	server.mux.HandleFunc("PUT /v1/services/{name}", server.serviceOnly(server.register))
	server.mux.HandleFunc("POST /v1/events", server.serviceOnly(server.receiveEvents))
	server.mux.HandleFunc("POST /v1/measurements", server.serviceOnly(server.receiveMeasurements))
	server.mux.HandleFunc("GET /v1/services", server.ownerOnly(server.listServices))
	server.mux.HandleFunc("GET /v1/events", server.ownerOnly(server.listEvents))
	server.mux.HandleFunc("GET /v1/measurements/hours", server.ownerOnly(server.listHours))
	server.mux.HandleFunc("GET /v1/conversation", server.ownerOnly(server.readConversation))
	server.mux.HandleFunc("DELETE /v1/conversation", server.ownerOnly(server.eraseConversation))
	server.mux.HandleFunc("POST /v1/conversation/messages", server.ownerOnly(server.say))
	server.mux.HandleFunc("POST /v1/conversation/questions/{id}/choose", server.ownerOnly(server.choose))
	server.mux.HandleFunc("POST /v1/conversation/questions/{id}/confirm", server.ownerOnly(server.confirm))
	server.mux.HandleFunc("POST /v1/conversation/questions/{id}/dismiss", server.ownerOnly(server.dismiss))
	server.mux.HandleFunc("POST /v1/conversation/actions/{id}/undo", server.ownerOnly(server.undo))
	server.mux.HandleFunc("POST /v1/voice/hear", server.ownerOnly(server.hear))
	server.mux.HandleFunc("POST /v1/voice/speak", server.ownerOnly(server.speak))
	server.mux.HandleFunc("GET /app/update", server.readUpdate)
	server.mux.HandleFunc("GET /app/update/files/{hash}", server.readUpdateFile)
	server.mux.HandleFunc("GET /app/release", server.readRelease)
	server.mux.HandleFunc("GET /app/release/{code}/argos.apk", server.readReleaseFile)
	server.mux.HandleFunc("GET /v1/learned", server.ownerOnly(server.listLearned))
	server.mux.HandleFunc("DELETE /v1/learned/{id}", server.ownerOnly(server.forgetLearned))
	return server
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) Drain() { s.draining.Store(true) }

func (s *Server) live(w http.ResponseWriter, _ *http.Request) {
	respond(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if s.draining.Load() || s.history.Ping(ctx) != nil {
		respond(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	respond(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) serviceOnly(next handler) http.HandlerFunc {
	return s.authenticated(func(caller identity.Caller) bool { return caller.Service != "" }, next)
}

func (s *Server) ownerOnly(next handler) http.HandlerFunc {
	return s.authenticated(func(caller identity.Caller) bool { return caller.Owner }, next)
}

func (s *Server) authenticated(allowed func(identity.Caller) bool, next handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		principal, err := identity.Principal{}, identity.ErrInvalidToken
		if strings.EqualFold(scheme, "Bearer") && token != "" {
			principal, err = s.verifier.Verify(r.Context(), token)
		}
		if errors.Is(err, identity.ErrInvalidToken) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			err = problem{http.StatusUnauthorized, "unauthorized", "The access token is missing or not valid"}
		}
		if err == nil {
			caller, known := s.access.Identify(principal)
			if !known || !allowed(caller) {
				err = problem{http.StatusForbidden, "forbidden", "This account may not do that"}
			} else {
				err = next(w, r, caller)
			}
		}
		if err != nil {
			s.fail(w, r, err)
		}
	}
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var known problem
	if errors.As(err, &known) {
		respond(w, known.Status, known)
		return
	}
	if r.Context().Err() == nil {
		s.logger.Error("request failed", "method", r.Method, "route", r.Pattern, "error", err)
	}
	respond(w, http.StatusServiceUnavailable, problem{http.StatusServiceUnavailable, "unavailable", "Try again in a moment"})
}

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func read(w http.ResponseWriter, r *http.Request, body any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(body)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return problem{http.StatusRequestEntityTooLarge, "too_large", "The body is too large"}
	}
	if err != nil || decoder.More() {
		return invalid("The body is not the expected JSON")
	}
	return nil
}

func invalid(message string) problem {
	return problem{http.StatusBadRequest, "invalid_request", message}
}
