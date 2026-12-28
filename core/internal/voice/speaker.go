package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
)

const longestSpeech = 20 << 20

type Speaker struct {
	address string
	client  *http.Client
	sounds  map[string]string
	turn    chan struct{}
}

func NewSpeaker(address string, client *http.Client, sounds map[string]string) *Speaker {
	return &Speaker{address: address, client: client, sounds: sounds, turn: make(chan struct{}, 1)}
}

func (s *Speaker) Speak(ctx context.Context, text string) ([]byte, error) {
	if s.address == "" {
		return nil, ErrOff
	}
	if err := take(ctx, s.turn); err != nil {
		return nil, err
	}
	defer func() { <-s.turn }()
	body, err := json.Marshal(map[string]string{"text": aloud(text, s.sounds)})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.address+"/speak", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	return exchange(s.client, request, longestSpeech)
}
