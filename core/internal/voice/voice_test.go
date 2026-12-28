package voice

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func recording(length time.Duration) []byte {
	header := append([]byte("....mvhd"), make([]byte, 100)...)
	binary.BigEndian.PutUint32(header[20:], 1000)
	binary.BigEndian.PutUint32(header[24:], uint32(length.Milliseconds()))
	return header
}

func listening(t *testing.T, answer string, status int) (*Listener, *http.Request) {
	seen := &http.Request{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		*seen = *r
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(server.Close)
	return NewListener(server.URL, server.Client()), seen
}

func TestHears(t *testing.T) {
	listener, seen := listening(t, `{"text":" Reinicia o\n Gatehouse. [Música]","segments":[{"no_speech_prob":0.01}]}`, http.StatusOK)
	text, err := listener.Hear(context.Background(), recording(3*time.Second), []string{"Gatehouse"})
	if err != nil || text != "Reinicia o Gatehouse." {
		t.Fatalf("got %q %v", text, err)
	}
	if seen.FormValue("audio_ctx") != "320" || seen.FormValue("temperature_inc") != "0" || seen.FormValue("language") != "pt" {
		t.Fatalf("got %v", seen.Form)
	}
}

func TestDoesNotInventWords(t *testing.T) {
	for name, answer := range map[string]string{
		"silence": `{"text":"Obrigado.","segments":[{"no_speech_prob":0.93}]}`,
		"music":   `{"text":"[Música]","segments":[{"no_speech_prob":0.1}]}`,
		"nothing": `{"text":" ","segments":[]}`,
	} {
		listener, _ := listening(t, answer, http.StatusOK)
		if text, err := listener.Hear(context.Background(), recording(time.Second), nil); !errors.Is(err, ErrNothing) {
			t.Errorf("%s: got %q %v", name, text, err)
		}
	}
}

func TestSaysWhyItCouldNotHear(t *testing.T) {
	fine, _ := listening(t, `{"text":"oi"}`, http.StatusOK)
	broken, _ := listening(t, "", http.StatusInternalServerError)
	busy, _ := listening(t, `{"text":"oi"}`, http.StatusOK)
	busy.turn <- struct{}{}
	short, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	for name, test := range map[string]struct {
		listener *Listener
		ctx      context.Context
		audio    []byte
		want     error
	}{
		"not configured": {NewListener("", nil), context.Background(), recording(time.Second), ErrOff},
		"not audio":      {fine, context.Background(), []byte("hello"), ErrFormat},
		"cut header":     {fine, context.Background(), []byte("....mvhd1234"), ErrFormat},
		"too long":       {fine, context.Background(), recording(31 * time.Second), ErrTooLong},
		"broken":         {broken, context.Background(), recording(time.Second), ErrOff},
		"busy":           {busy, short, recording(time.Second), ErrOff},
	} {
		if _, err := test.listener.Hear(test.ctx, test.audio, nil); !errors.Is(err, test.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestGivesTheModelRoomForTheWholeAudio(t *testing.T) {
	for length, want := range map[time.Duration]int{time.Second: 320, 5 * time.Second: 320, 10 * time.Second: 564, 30 * time.Second: 1500} {
		if got := frames(length); got != want {
			t.Errorf("%s: got %d, want %d", length, got, want)
		}
	}
}

func TestReadsNumbersAloud(t *testing.T) {
	for text, want := range map[string]string{
		"O servidor está fora da tomada desde hoje às 14:05. A bateria está em 97%.": "O servidor está fora da tomada desde hoje às 14 e 5. A bateria está em 97 por cento.",
		"Temperatura em 91 °C, desde 07:00.":                                         "Temperatura em 91 graus, desde 7 horas.",
		"Loja (web) está fora do ar desde 27/12.":                                    "Loja, web, está fora do ar desde 27 de dezembro.",
		`Da próxima vez que você disser "oi", já sei.`:                               "Da próxima vez que você disser oi, já sei.",
		"O Gatehouse, o gatehouses e o Life Hub.":                                    "O guêit ráus, o gatehouses e o láife râb.",
		"Pronto.": "Pronto.",
	} {
		if got := aloud(text, map[string]string{"gatehouse": "guêit ráus", "life hub": "láife râb"}); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestSpeaks(t *testing.T) {
	var said map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&said)
		_, _ = io.WriteString(w, "RIFF")
	}))
	defer server.Close()
	audio, err := NewSpeaker(server.URL, server.Client(), nil).Speak(context.Background(), "Está em 28%.")
	if err != nil || string(audio) != "RIFF" || said["text"] != "Está em 28 por cento." {
		t.Fatalf("got %q %v %v", audio, said, err)
	}
	if _, err := NewSpeaker("", nil, nil).Speak(context.Background(), "Oi"); !errors.Is(err, ErrOff) {
		t.Fatalf("got %v", err)
	}
}
