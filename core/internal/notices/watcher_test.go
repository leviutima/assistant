package notices_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"assistant/internal/actions"
	"assistant/internal/conversation"
	"assistant/internal/events"
	"assistant/internal/ids"
	"assistant/internal/notices"
	"assistant/internal/postgres"
	"assistant/internal/postgres/postgrestest"
	"assistant/internal/services"
	"assistant/internal/speech"
)

type noServices struct{}

func (noServices) Reaches(string) bool { return false }
func (noServices) Run(context.Context, string, string, actions.Call) (actions.Result, error) {
	return actions.Result{}, actions.ErrUnavailable
}
func (noServices) Undo(context.Context, string, string) (actions.Result, error) {
	return actions.Result{}, actions.ErrUnavailable
}

type phone struct {
	received []string
	priority int
	off      bool
}

func (p *phone) Push(_ context.Context, text string, priority int) error {
	if p.off {
		return errors.New("offline")
	}
	p.received, p.priority = append(p.received, text), priority
	return nil
}

type house struct {
	t       *testing.T
	pool    *pgxpool.Pool
	history *postgres.History
	watcher *notices.Watcher
	engine  *conversation.Engine
	phone   *phone
	now     time.Time
	values  map[string]float64
}

func newHouse(t *testing.T) *house {
	pool := postgrestest.Open(t)
	zone, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	h := &house{t: t, pool: pool, history: postgres.NewHistory(pool), phone: &phone{}, now: time.Date(2026, 12, 28, 15, 0, 0, 0, zone)}
	h.values = map[string]float64{
		"battery.charging": 1, "battery.level": 100, "temperature": 50, "memory.used": 26, "disk.used": 14, "backup.age": 1,
		"application.running Casa/web": 1, "application.running Loja/web": 1,
	}
	registration := services.Registration{
		Title:  "Casa",
		Events: []services.EventType{{Type: "sign_in_failed", Title: "Senha errada"}},
	}
	for _, name := range []string{"battery.charging", "battery.level", "temperature", "memory.used", "disk.used", "backup.age", "application.running"} {
		registration.Measurements = append(registration.Measurements, services.MeasurementType{Name: name, Title: name})
	}
	if err := h.history.Register(context.Background(), "casa", registration, h.now); err != nil {
		t.Fatal(err)
	}
	voice, err := speech.NewVoice(speech.Guide{})
	if err != nil {
		t.Fatal(err)
	}
	clock, logger := func() time.Time { return h.now }, slog.New(slog.NewTextHandler(io.Discard, nil))
	h.watcher = notices.New(postgres.NewNotices(pool), h.phone, zone, clock, logger)
	h.engine = conversation.NewEngine(postgres.NewConversation(pool), noServices{}, h.watcher, voice, zone, clock, logger)
	return h
}

func (h *house) pass(minutes int) {
	h.t.Helper()
	for range minutes {
		h.now = h.now.Add(time.Minute)
		var batch []events.Measurement
		for key, value := range h.values {
			name, label, _ := strings.Cut(key, " ")
			batch = append(batch, events.Measurement{Name: name, Label: label, At: h.now, Value: &value})
		}
		if _, err := h.history.SaveMeasurements(context.Background(), "casa", batch, h.now); err != nil {
			h.t.Fatal(err)
		}
		h.watch()
	}
}

func (h *house) skip(duration time.Duration) {
	h.now = h.now.Add(duration)
	h.pass(12)
}

func (h *house) watch() {
	h.t.Helper()
	if err := h.watcher.Watch(context.Background(), h.engine); err != nil {
		h.t.Fatal(err)
	}
}

func (h *house) got(texts ...string) {
	h.t.Helper()
	if strings.Join(h.phone.received, "\n") != strings.Join(texts, "\n") {
		h.t.Fatalf("at %s got %q, want %q", h.now.Format("02 15:04"), h.phone.received, texts)
	}
	h.phone.received = nil
}

func (h *house) say(text string) conversation.Message {
	h.t.Helper()
	reply, err := h.engine.Say(context.Background(), ids.New(), text)
	if err != nil {
		h.t.Fatal(err)
	}
	return reply.Messages[len(reply.Messages)-1]
}

func TestTellsThatThePowerWentAwayAndCameBack(t *testing.T) {
	h := newHouse(t)
	h.pass(10)
	h.got()
	h.values["battery.charging"], h.values["battery.level"] = 0, 80
	h.pass(5)
	h.got()
	h.pass(20)
	h.got("O servidor está fora da tomada desde hoje às 15:11. A bateria está em 80%.")
	if h.phone.priority != 4 {
		t.Fatalf("got priority %d", h.phone.priority)
	}
	h.values["battery.level"] = 20
	h.pass(10)
	h.got("A bateria do servidor está em 20% e ele continua fora da tomada.")
	h.values["battery.charging"], h.values["battery.level"] = 1, 40
	h.pass(12)
	if len(h.phone.received) != 2 || !strings.Contains(strings.Join(h.phone.received, " "), "O servidor voltou para a tomada, depois de 35 minutos.") {
		t.Fatalf("got %q", h.phone.received)
	}
}

func TestALowBatteryWhileChargingIsFine(t *testing.T) {
	h := newHouse(t)
	h.values["battery.level"] = 10
	h.pass(15)
	h.got()
}

func TestNamesTheApplicationThatStopped(t *testing.T) {
	h := newHouse(t)
	h.values["application.running Loja/web"] = 0
	h.pass(8)
	h.got("Loja (web) está fora do ar desde hoje às 15:01.")
	h.values["application.running Loja/web"] = 1
	h.pass(8)
	h.got("Loja (web) voltou, depois de 8 minutos fora do ar.")
}

func TestARemovedApplicationIsForgottenQuietly(t *testing.T) {
	h := newHouse(t)
	h.values["application.running Loja/web"] = 0
	h.pass(8)
	h.phone.received = nil
	delete(h.values, "application.running Loja/web")
	h.pass(40)
	h.got()
	if item := h.say("quais foram os últimos avisos").Card.Items; len(item) != 1 || !item[0].Done {
		t.Fatalf("got %+v", item)
	}
}

func TestDoesNotRepeatInSixHours(t *testing.T) {
	h := newHouse(t)
	for range 3 {
		h.values["memory.used"] = 95
		h.pass(12)
		h.values["memory.used"] = 26
		h.pass(12)
	}
	h.got("Memória do servidor em 95%, desde hoje às 15:01.", "Memória do servidor voltou ao normal: 26%.")
	h.values["memory.used"] = 96
	h.pass(12)
	h.got()
	h.skip(6 * time.Hour)
	if len(h.phone.received) != 1 || !strings.Contains(h.phone.received[0], "96%") {
		t.Fatalf("a problem that stays must be said later, got %q", h.phone.received)
	}
}

func TestWaitsForTheMorning(t *testing.T) {
	h := newHouse(t)
	h.now = h.now.Add(9 * time.Hour)
	h.values["disk.used"] = 93
	h.pass(12)
	h.got()
	h.now = time.Date(2026, 12, 29, 6, 40, 0, 0, h.now.Location())
	h.pass(19)
	h.got()
	h.pass(1)
	h.got("Disco do servidor em 93%, desde hoje às 00:01.")
}

func TestANightProblemThatPassedIsNotTold(t *testing.T) {
	h := newHouse(t)
	h.now = h.now.Add(9 * time.Hour)
	h.values["memory.used"] = 93
	h.pass(12)
	h.values["memory.used"] = 26
	h.pass(10)
	h.now = time.Date(2026, 12, 29, 7, 1, 0, 0, h.now.Location())
	h.pass(5)
	h.got()
}

func TestLearnsThatALevelIsNormal(t *testing.T) {
	h := newHouse(t)
	h.values["memory.used"] = 93
	h.pass(12)
	h.phone.received = nil
	if reason := h.say("por que você me avisou?").Text; !strings.Contains(reason, "passou de 90%") {
		t.Fatalf("got %q", reason)
	}
	if answer := h.say("isso é normal").Text; answer != "Certo, memória em 93% é normal. Só aviso se passar disso." {
		t.Fatalf("got %q", answer)
	}
	h.skip(7 * time.Hour)
	h.got()
	h.values["memory.used"] = 98
	h.pass(12)
	h.got("Memória do servidor em 98%, desde hoje às 22:25.")
	learned, err := h.engine.Learned(context.Background())
	if err != nil || len(learned) != 1 || learned[0].Phrase != "Memória em 93% é normal" {
		t.Fatalf("got %+v %v", learned, err)
	}
	if found, err := h.engine.Forget(context.Background(), learned[0].ID); err != nil || !found {
		t.Fatal(found, err)
	}
}

func TestIgnoresAnApplicationOnRequest(t *testing.T) {
	h := newHouse(t)
	h.values["application.running Loja/web"] = 0
	h.pass(8)
	if answer := h.say("não me avisa mais disso").Situation; answer != "aplicacao_ignorada" {
		t.Fatalf("got %q", answer)
	}
	h.phone.received = nil
	h.values["application.running Casa/web"] = 0
	h.skip(7 * time.Hour)
	if len(h.phone.received) != 1 || !strings.HasPrefix(h.phone.received[0], "Casa (web)") {
		t.Fatalf("got %q", h.phone.received)
	}
}

func TestKeepsTheGraveNotices(t *testing.T) {
	h := newHouse(t)
	if answer := h.say("isso é normal").Situation; answer != "nenhum_aviso" {
		t.Fatalf("got %q", answer)
	}
	h.values["battery.charging"] = 0
	h.pass(8)
	if answer := h.say("isso é normal").Situation; answer != "aviso_mantido" {
		t.Fatalf("got %q", answer)
	}
}

func TestTellsAboutWrongPasswords(t *testing.T) {
	h := newHouse(t)
	fail := func(times int) {
		var batch []events.Event
		for range times {
			batch = append(batch, events.Event{ID: ids.New(), Type: "sign_in_failed", At: h.now, Data: json.RawMessage("{}")})
		}
		if _, err := h.history.SaveEvents(context.Background(), "casa", batch, h.now); err != nil {
			t.Fatal(err)
		}
	}
	fail(4)
	h.pass(2)
	h.got()
	fail(2)
	h.pass(70)
	h.got("Erraram a senha 6 vezes na última hora. Foi você?")
}

func TestTriesTheNotificationAgainWithoutRepeatingTheMessage(t *testing.T) {
	h := newHouse(t)
	h.phone.off = true
	h.values["battery.charging"] = 0
	h.pass(10)
	h.phone.off = false
	h.pass(3)
	h.got("O servidor está fora da tomada desde hoje às 15:01. A bateria está em 100%.")
	reply, err := h.engine.History(context.Background(), 0, 50)
	if err != nil || len(reply.Messages) != 1 || !reply.Messages[0].Card.Notice {
		t.Fatalf("got %d messages, %v", len(reply.Messages), err)
	}
}

func TestTwoVersionsAtOnceSayItOnce(t *testing.T) {
	h := newHouse(t)
	zone := h.now.Location()
	other := notices.New(postgres.NewNotices(h.pool), h.phone, zone, func() time.Time { return h.now }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.values["temperature"] = 91
	h.pass(10)
	h.now = h.now.Add(time.Minute)
	value := 91.0
	if _, err := h.history.SaveMeasurements(context.Background(), "casa", []events.Measurement{{Name: "temperature", At: h.now, Value: &value}}, h.now); err != nil {
		t.Fatal(err)
	}
	failures := make(chan error, 2)
	for _, watcher := range []*notices.Watcher{h.watcher, other} {
		go func() { failures <- watcher.Watch(context.Background(), h.engine) }()
	}
	for range 2 {
		if err := <-failures; err != nil {
			t.Fatal(err)
		}
	}
	h.watch()
	h.got("Temperatura do servidor em 91 °C, desde hoje às 15:01.")
}

func TestLearnsTheHabitOfTheHouse(t *testing.T) {
	h := newHouse(t)
	if _, err := h.pool.Exec(context.Background(), `
		INSERT INTO measurement_hours (service, name, label, hour, samples, minimum, median, maximum)
		SELECT 'casa', 'memory.used', '', hour, 60, 24, 26, 28
		FROM generate_series($1::timestamptz - interval '20 days', $1::timestamptz - interval '1 hour', interval '1 hour') hour`, h.now); err != nil {
		t.Fatal(err)
	}
	h.pass(3)
	h.values["memory.used"] = 60
	h.pass(12)
	h.got("Memória do servidor em 60%. Nesse horário costuma ficar em 26%.")
	h.values["memory.used"] = 26
	h.pass(8)
	h.got("Memória do servidor voltou ao normal: 26%.")
}

func TestAnswersWithTheLatestMeasure(t *testing.T) {
	h := newHouse(t)
	if answer := h.say("o servidor está quente?").Situation; answer != "sem_medida" {
		t.Fatalf("got %q", answer)
	}
	h.pass(2)
	if answer := h.say("O servidor está quente?").Text; answer != "O servidor está com 50 °C." {
		t.Fatalf("got %q", answer)
	}
	if answer := h.say("Como está a bateria do servidor?").Text; answer != "A bateria do servidor está em 100%, e ele está na tomada." {
		t.Fatalf("got %q", answer)
	}
	h.values["battery.charging"], h.values["battery.level"] = 0, 70
	h.pass(1)
	if answer := h.say("o servidor está na tomada?").Text; answer != "A bateria do servidor está em 70%, e ele está fora da tomada." {
		t.Fatalf("got %q", answer)
	}
}
