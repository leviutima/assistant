package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata"

	"assistant/internal/actions"
	"assistant/internal/config"
	"assistant/internal/conversation"
	"assistant/internal/delivery"
	"assistant/internal/httpapi"
	"assistant/internal/identity"
	"assistant/internal/notices"
	"assistant/internal/postgres"
	"assistant/internal/speech"
	spoken "assistant/internal/voice"
)

const (
	cleanEvery     = time.Hour
	serviceTimeout = 5 * time.Second

	notificationTimeout = 10 * time.Second
	hearingTimeout      = 30 * time.Second
	speakingTimeout     = 20 * time.Second
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	command := "serve"
	if len(arguments) > 0 {
		command = arguments[0]
	}
	switch {
	case command == "serve" && len(arguments) <= 1:
		return serve(ctx)
	case command == "health" && len(arguments) == 1:
		return health(ctx)
	case command == "speech" && len(arguments) == 2:
		return checkSpeech(arguments[1])
	}
	return errors.New("usage: assistant [serve | health | speech <file>]")
}

func serve(ctx context.Context) error {
	settings, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	pool, err := postgres.Open(ctx, settings.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := postgres.Migrate(ctx, pool); err != nil {
		return err
	}
	history := postgres.NewHistory(pool)
	verifier := identity.NewVerifier(settings.Access.Issuers(), &http.Client{Timeout: 5 * time.Second}, time.Now)
	voice, err := loadVoice(settings.SpeechFile)
	if err != nil {
		return err
	}
	client := actions.NewClient(settings.Addresses, settings.Client, &http.Client{Timeout: serviceTimeout}, time.Now)
	watcher := notices.New(postgres.NewNotices(pool), pusher(settings, logger), settings.Location, time.Now, logger)
	engine := conversation.NewEngine(postgres.NewConversation(pool), client, watcher, voice, settings.Location, time.Now, logger)
	update, err := delivery.ReadUpdate(settings.Places)
	if err != nil {
		logger.Error("the app update cannot be offered", "error", err)
	}
	api := httpapi.New(httpapi.Parts{
		Access: settings.Access, Verifier: verifier, History: history, Conversation: engine,
		Delivery: httpapi.Delivery{Update: update, Releases: delivery.NewReleases(settings.Places.App)},
		Listener: spoken.NewListener(settings.ListenerAddress, &http.Client{Timeout: hearingTimeout}),
		Speaker:  spoken.NewSpeaker(settings.SpeakerAddress, &http.Client{Timeout: speakingTimeout}, voice.Sounds),
		Now:      time.Now, Logger: logger,
	})
	server := &http.Server{
		Addr:              ":" + strconv.Itoa(settings.Port),
		Handler:           api,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      10 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}

	go clean(ctx, history, logger)
	go watcher.Run(ctx, engine)
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	logger.Info("listening", "port", settings.Port)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	api.Drain()
	time.Sleep(settings.ShutdownDrain)
	limit, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return server.Shutdown(limit)
}

func pusher(settings config.Config, logger *slog.Logger) notices.Pusher {
	if settings.NotificationTopic == "" {
		logger.Warn("no notification topic: the notices stay only in the conversation")
		return nil
	}
	return notices.NewNtfy(settings.NotificationAddress, settings.NotificationTopic, &http.Client{Timeout: notificationTimeout})
}

func clean(ctx context.Context, history *postgres.History, logger *slog.Logger) {
	ticker := time.NewTicker(cleanEvery)
	defer ticker.Stop()
	for {
		if err := history.DeleteOld(ctx, time.Now()); err != nil && ctx.Err() == nil {
			logger.Error("could not delete old history", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func health(ctx context.Context) error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "9200"
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/health/live", nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", response.StatusCode)
	}
	return nil
}

func loadVoice(path string) (*speech.Voice, error) {
	if path == "" {
		return speech.NewVoice(speech.Guide{})
	}
	guide, err := readSpeech(path)
	if err != nil {
		return nil, fmt.Errorf("ASSISTANT_SPEECH_FILE: %w", err)
	}
	return speech.NewVoice(guide)
}

func readSpeech(path string) (speech.Guide, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return speech.Guide{}, err
	}
	return speech.Parse(string(text))
}

func checkSpeech(path string) error {
	guide, err := readSpeech(path)
	if err != nil {
		return err
	}
	fmt.Printf("%d abbreviations, %d requests with %d phrases, %d situations with %d answers, %d rules\n",
		len(guide.Abbreviations), len(guide.Requests), guide.Phrases(), len(guide.Answers), guide.Variations(), len(guide.Rules))
	return nil
}
