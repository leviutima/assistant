package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"assistant/internal/identity"
	"assistant/internal/voice"
)

const (
	largestAudio  = 2 << 20
	longestSpoken = 1500
)

type Listener interface {
	Hear(ctx context.Context, audio []byte, names []string) (string, error)
}

type Speaker interface {
	Speak(ctx context.Context, text string) ([]byte, error)
}

func (s *Server) hear(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	audio, err := io.ReadAll(http.MaxBytesReader(w, r.Body, largestAudio))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return voiceProblem(voice.ErrTooLong)
	}
	if err != nil || len(audio) == 0 {
		return invalid("The body must be the recorded audio")
	}
	known, err := s.history.Services(r.Context())
	if err != nil {
		return err
	}
	names := make([]string, len(known))
	for index, service := range known {
		names[index] = service.Title
	}
	text, err := s.listener.Hear(r.Context(), audio, names)
	if err != nil {
		return s.voiceFailure(r, err)
	}
	respond(w, http.StatusOK, map[string]string{"text": text})
	return nil
}

func (s *Server) speak(w http.ResponseWriter, r *http.Request, _ identity.Caller) error {
	var body struct {
		Text string `json:"text"`
	}
	if err := read(w, r, &body); err != nil {
		return err
	}
	if strings.TrimSpace(body.Text) == "" || utf8.RuneCountInString(body.Text) > longestSpoken {
		return invalid("The text is empty or too long to be spoken")
	}
	audio, err := s.speaker.Speak(r.Context(), body.Text)
	if err != nil {
		return s.voiceFailure(r, err)
	}
	w.Header().Set("Content-Type", "audio/wav")
	_, _ = w.Write(audio)
	return nil
}

func (s *Server) voiceFailure(r *http.Request, err error) error {
	if errors.Is(err, voice.ErrOff) && r.Context().Err() == nil {
		s.logger.Warn("the voice did not answer", "route", r.Pattern, "error", err)
	}
	return voiceProblem(err)
}

func voiceProblem(err error) error {
	switch {
	case errors.Is(err, voice.ErrNothing):
		return problem{http.StatusUnprocessableEntity, "nothing_heard", "There are no words in the audio"}
	case errors.Is(err, voice.ErrTooLong):
		return problem{http.StatusRequestEntityTooLarge, "too_long", "The audio is too long"}
	case errors.Is(err, voice.ErrFormat):
		return invalid("The audio must be an MPEG-4 recording")
	case errors.Is(err, voice.ErrOff):
		return problem{http.StatusServiceUnavailable, "voice_off", "The voice is not available now"}
	}
	return err
}
