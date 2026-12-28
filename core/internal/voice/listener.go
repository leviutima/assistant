package voice

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	LongestAudio  = 30 * time.Second
	framesPerSec  = 50
	spareFrames   = 64
	fewestFrames  = 320
	allFrames     = 1500
	surelySilence = 0.8
	longestAnswer = 1 << 20
)

var (
	ErrOff     = errors.New("the voice is not available")
	ErrNothing = errors.New("no words in the audio")
	ErrTooLong = errors.New("the audio is too long")
	ErrFormat  = errors.New("the audio cannot be read")
	noise      = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)|\*[^*]*\*|♪`)
)

type Listener struct {
	address string
	client  *http.Client
	turn    chan struct{}
}

func NewListener(address string, client *http.Client) *Listener {
	return &Listener{address: address, client: client, turn: make(chan struct{}, 1)}
}

func (l *Listener) Hear(ctx context.Context, audio []byte, names []string) (string, error) {
	if l.address == "" {
		return "", ErrOff
	}
	length, known := duration(audio)
	if !known {
		return "", ErrFormat
	}
	if length > LongestAudio {
		return "", ErrTooLong
	}
	if err := take(ctx, l.turn); err != nil {
		return "", err
	}
	defer func() { <-l.turn }()

	body, kind, err := form(audio, map[string]string{
		"language": "pt", "response_format": "verbose_json", "no_language_probabilities": "true",
		"temperature": "0", "temperature_inc": "0",
		"audio_ctx": strconv.Itoa(frames(length)), "prompt": hint(names),
	})
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, l.address+"/inference", body)
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", kind)
	content, err := exchange(l.client, request, longestAnswer)
	if err != nil {
		return "", err
	}
	var answer struct {
		Text     string `json:"text"`
		Segments []struct {
			Silence float64 `json:"no_speech_prob"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(content, &answer); err != nil {
		return "", fmt.Errorf("%w: unexpected answer", ErrOff)
	}
	if len(answer.Segments) > 0 && answer.Segments[0].Silence > surelySilence {
		return "", ErrNothing
	}
	text := strings.Join(strings.Fields(noise.ReplaceAllString(answer.Text, " ")), " ")
	if !strings.ContainsFunc(text, unicode.IsLetter) && !strings.ContainsFunc(text, unicode.IsDigit) {
		return "", ErrNothing
	}
	return text, nil
}

func hint(names []string) string {
	return "Nomes: " + strings.Join(append([]string{"Argos"}, names...), ", ") + ". Ordens: cria, conclui, reinicia, lembra, mostra."
}

func frames(length time.Duration) int {
	return min(allFrames, max(fewestFrames, int(math.Ceil(length.Seconds()*framesPerSec))+spareFrames))
}

func duration(audio []byte) (time.Duration, bool) {
	start := bytes.Index(audio, []byte("mvhd"))
	if start < 0 {
		return 0, false
	}
	header := audio[start+4:]
	if len(header) < 32 {
		return 0, false
	}
	scale, length := uint64(binary.BigEndian.Uint32(header[12:])), uint64(binary.BigEndian.Uint32(header[16:]))
	if header[0] == 1 {
		scale, length = uint64(binary.BigEndian.Uint32(header[20:])), binary.BigEndian.Uint64(header[24:])
	}
	if scale == 0 || length == 0 {
		return 0, false
	}
	seconds := float64(length) / float64(scale)
	if seconds > 24*3600 {
		return 24 * time.Hour, true
	}
	return time.Duration(seconds * float64(time.Second)), true
}

func form(audio []byte, fields map[string]string) (io.Reader, string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "audio.m4a")
	if err != nil {
		return nil, "", err
	}
	if _, err := file.Write(audio); err != nil {
		return nil, "", err
	}
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			return nil, "", err
		}
	}
	return &body, writer.FormDataContentType(), writer.Close()
}

func take(ctx context.Context, turn chan struct{}) error {
	select {
	case turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ErrOff
	}
}

func exchange(client *http.Client, request *http.Request, limit int64) ([]byte, error) {
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: no answer", ErrOff)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || response.StatusCode != http.StatusOK || int64(len(content)) > limit {
		return nil, fmt.Errorf("%w: status %d", ErrOff, response.StatusCode)
	}
	return content, nil
}
