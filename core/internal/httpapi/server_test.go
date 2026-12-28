package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"assistant/internal/actions"
	"assistant/internal/conversation"
	"assistant/internal/delivery"
	"assistant/internal/httpapi"
	"assistant/internal/identity"
	"assistant/internal/identity/identitytest"
	"assistant/internal/notices"
	"assistant/internal/postgres"
	"assistant/internal/postgres/postgrestest"
	"assistant/internal/speech"
	"assistant/internal/voice"
)

const registration = `{"title":"Servidor",
	"events":[{"type":"computer.on","title":"Ligou"},{"type":"computer.off","title":"Desligou"}],
	"measurements":[{"name":"memory.used","title":"Memória","unit":"%"}]}`

type world struct {
	t       *testing.T
	api     *httpapi.Server
	issuer  *identitytest.Issuer
	pool    *pgxpool.Pool
	history *postgres.History
	now     time.Time
	parts   httpapi.Parts
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, issuer: identitytest.NewIssuer(t), pool: postgrestest.Open(t), now: time.Now().UTC().Truncate(time.Hour)}
	w.history = postgres.NewHistory(w.pool)
	access := identity.Access{
		Owners: []identity.Principal{{Issuer: w.issuer.URL, ClientID: "app", Subject: "user-1"}},
		Services: map[string]identity.ServiceClient{
			"life-hub":  {Issuer: w.issuer.URL, ClientID: "life-hub-events"},
			"gatehouse": {Issuer: w.issuer.URL, ClientID: "gatehouse-events"},
		},
	}
	verifier := identity.NewVerifier(access.Issuers(), http.DefaultClient, time.Now)
	wording, err := speech.NewVoice(speech.Guide{})
	if err != nil {
		t.Fatal(err)
	}
	clock, logger := func() time.Time { return w.now }, slog.New(slog.NewTextHandler(io.Discard, nil))
	unreachable := actions.NewClient(nil, actions.Credentials{}, http.DefaultClient, clock)
	engine := conversation.NewEngine(postgres.NewConversation(w.pool), unreachable, notices.New(postgres.NewNotices(w.pool), nil, time.UTC, clock, logger), wording, time.UTC, clock, logger)
	w.parts = httpapi.Parts{
		Access: access, Verifier: verifier, History: w.history, Conversation: engine, Now: clock, Logger: logger,
		Delivery: httpapi.Delivery{Releases: delivery.NewReleases("")},
		Listener: voice.NewListener("", http.DefaultClient), Speaker: voice.NewSpeaker("", http.DefaultClient, nil),
	}
	w.api = httpapi.New(w.parts)
	return w
}

func (w *world) token(client, subject string) string {
	return w.issuer.Sign(w.t, identitytest.Token{Claims: map[string]any{"client_id": client, "sub": subject}})
}

func (w *world) call(token, method, path, body string, want int) []byte {
	w.t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	w.api.ServeHTTP(recorder, request)
	if recorder.Code != want {
		w.t.Fatalf("%s %s: got %d %s, want %d", method, path, recorder.Code, recorder.Body, want)
	}
	return recorder.Body.Bytes()
}

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(body, &value); err != nil {
		t.Fatalf("%v in %s", err, body)
	}
	return value
}

type answer struct {
	Added, Repeated int
	Rejected        []struct {
		Index  int
		Reason string
	}
}

func (w *world) event(id, kind string, at time.Time) string {
	return fmt.Sprintf(`{"id":%q,"type":%q,"at":%q,"data":{"name":"pc"}}`, id, kind, at.Format(time.RFC3339Nano))
}

func TestOnlyTheOwnerReadsAndOnlyServicesWrite(t *testing.T) {
	w := newWorld(t)
	owner, stranger, service := w.token("app", "user-1"), w.token("app", "user-2"), w.token("life-hub-events", "x")

	w.call("", "GET", "/v1/services", "", http.StatusUnauthorized)
	w.call("nonsense", "GET", "/v1/services", "", http.StatusUnauthorized)
	for _, path := range []string{"/v1/services", "/v1/events", "/v1/measurements/hours?service=life-hub&name=memory.used"} {
		w.call(owner, "GET", path, "", http.StatusOK)
		w.call(stranger, "GET", path, "", http.StatusForbidden)
		w.call(service, "GET", path, "", http.StatusForbidden)
	}
	w.call(owner, "PUT", "/v1/services/life-hub", registration, http.StatusForbidden)
	w.call(owner, "POST", "/v1/events", `{"events":[]}`, http.StatusForbidden)
	w.call(owner, "POST", "/v1/measurements", `{"measurements":[]}`, http.StatusForbidden)
	w.call(service, "PUT", "/v1/services/gatehouse", registration, http.StatusForbidden)
}

func TestKeepsEachEventOnce(t *testing.T) {
	w := newWorld(t)
	owner, service := w.token("app", "user-1"), w.token("life-hub-events", "x")
	batch := `{"events":[` + w.event("a", "computer.on", w.now.Add(-2*time.Hour)) + `,` +
		w.event("b", "computer.off", w.now.Add(-time.Hour)) + `,` +
		w.event("b", "computer.off", w.now.Add(-time.Hour)) + `,` + w.event("c", "other", w.now) + `]}`

	w.call(service, "POST", "/v1/events", batch, http.StatusConflict)
	w.call(service, "PUT", "/v1/services/life-hub", registration, http.StatusNoContent)
	first := decode[answer](t, w.call(service, "POST", "/v1/events", batch, http.StatusOK))
	if first.Added != 2 || first.Repeated != 1 || len(first.Rejected) != 1 || first.Rejected[0].Index != 3 {
		t.Errorf("first: %+v", first)
	}
	if again := decode[answer](t, w.call(service, "POST", "/v1/events", batch, http.StatusOK)); again.Added != 0 || again.Repeated != 3 {
		t.Errorf("again: %+v", again)
	}

	found := decode[[]postgres.StoredEvent](t, w.call(owner, "GET", "/v1/events?limit=1", "", http.StatusOK))
	if len(found) != 1 || found[0].ID != "b" {
		t.Fatalf("found %+v", found)
	}
	next := "/v1/events?type=computer.on&before=" + found[0].At.Format(time.RFC3339Nano)
	if found = decode[[]postgres.StoredEvent](t, w.call(owner, "GET", next, "", http.StatusOK)); len(found) != 1 || found[0].ID != "a" {
		t.Errorf("found %+v", found)
	}
}

func TestSummarizesMeasurementsByHour(t *testing.T) {
	w := newWorld(t)
	owner, service := w.token("app", "user-1"), w.token("life-hub-events", "x")
	w.call(service, "PUT", "/v1/services/life-hub", registration, http.StatusNoContent)
	send := func(minute int, value float64) string {
		return fmt.Sprintf(`{"name":"memory.used","label":"","at":%q,"value":%g}`,
			w.now.Add(-2*time.Hour+time.Duration(minute)*time.Minute).Format(time.RFC3339), value)
	}
	w.call(service, "POST", "/v1/measurements", `{"measurements":[`+send(0, 10)+`,`+send(1, 90)+`,`+send(60, 7)+`]}`, http.StatusOK)
	w.call(service, "POST", "/v1/measurements", `{"measurements":[`+send(2, 20)+`,`+send(1, 55)+`]}`, http.StatusOK)

	path := "/v1/measurements/hours?service=life-hub&name=memory.used"
	hours := decode[[]postgres.MeasuredHour](t, w.call(owner, "GET", path, "", http.StatusOK))
	if len(hours) != 2 || hours[0].Samples != 3 || hours[0].Minimum != 10 || hours[0].Median != 20 || hours[0].Maximum != 90 {
		t.Fatalf("hours %+v", hours)
	}

	w.now = w.now.Add(92 * 24 * time.Hour)
	if err := w.history.DeleteOld(context.Background(), w.now); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := w.pool.QueryRow(context.Background(), `SELECT count(*) FROM measurements`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d measurements left, %v", left, err)
	}
	if hours = decode[[]postgres.MeasuredHour](t, w.call(owner, "GET", path+"&days=100", "", http.StatusOK)); len(hours) != 2 {
		t.Errorf("the summary was lost: %+v", hours)
	}
}

func TestReceivesTheSameHourFromTwoSendersAtOnce(t *testing.T) {
	w := newWorld(t)
	service := w.token("life-hub-events", "x")
	w.call(service, "PUT", "/v1/services/life-hub", registration, http.StatusNoContent)
	var group sync.WaitGroup
	for sender := range 8 {
		group.Go(func() {
			var items []string
			for second := range 100 {
				at := w.now.Add(-time.Hour + time.Duration(sender*100+second)*time.Second)
				items = append(items, fmt.Sprintf(`{"name":"memory.used","at":%q,"value":1}`, at.Format(time.RFC3339)))
			}
			request := httptest.NewRequest("POST", "/v1/measurements", strings.NewReader(`{"measurements":[`+strings.Join(items, ",")+`]}`))
			request.Header.Set("Authorization", "Bearer "+service)
			recorder := httptest.NewRecorder()
			w.api.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Errorf("got %d %s", recorder.Code, recorder.Body)
			}
		})
	}
	group.Wait()
	var samples int
	if err := w.pool.QueryRow(context.Background(), `SELECT samples FROM measurement_hours`).Scan(&samples); err != nil || samples != 800 {
		t.Errorf("%d samples, %v", samples, err)
	}
}

func TestShowsWhatEachServiceSent(t *testing.T) {
	w := newWorld(t)
	owner, service := w.token("app", "user-1"), w.token("life-hub-events", "x")
	w.call(service, "PUT", "/v1/services/life-hub", registration, http.StatusNoContent)
	w.call(service, "PUT", "/v1/services/life-hub", registration, http.StatusNoContent)
	w.now = w.now.Add(time.Minute)
	w.call(service, "POST", "/v1/events", `{"events":[`+w.event("a", "computer.on", w.now)+`]}`, http.StatusOK)

	found := decode[[]postgres.ServiceSummary](t, w.call(owner, "GET", "/v1/services", "", http.StatusOK))
	if len(found) != 1 || found[0].Title != "Servidor" || found[0].Events != 1 || !found[0].LastSeenAt.Equal(w.now) || found[0].MeasuredSince != nil {
		t.Errorf("found %+v", found)
	}
}

func TestRefusesBrokenRequests(t *testing.T) {
	w := newWorld(t)
	owner, service := w.token("app", "user-1"), w.token("life-hub-events", "x")
	w.call(service, "PUT", "/v1/services/life-hub", registration, http.StatusNoContent)
	many := `{"events":[` + strings.Repeat(w.event("a", "computer.on", w.now)+`,`, 500) + w.event("a", "computer.on", w.now) + `]}`

	w.call(service, "PUT", "/v1/services/life-hub", `{"title":""}`, http.StatusBadRequest)
	w.call(service, "PUT", "/v1/services/life-hub", `{"title":"x","address":"http://x"}`, http.StatusBadRequest)
	for _, body := range []string{``, `[]`, `{"events":[]}`, `{"events":[{"at":"yesterday"}]}`, many} {
		w.call(service, "POST", "/v1/events", body, http.StatusBadRequest)
	}
	w.call(service, "POST", "/v1/events", `{"events":"`+string(bytes.Repeat([]byte("x"), 6<<20))+`"}`, http.StatusRequestEntityTooLarge)
	for _, path := range []string{"/v1/events?limit=0", "/v1/events?before=now", "/v1/measurements/hours", "/v1/measurements/hours?service=a&name=b&days=9999"} {
		w.call(owner, "GET", path, "", http.StatusBadRequest)
	}
}

func TestSaysWhenItIsNotReady(t *testing.T) {
	w := newWorld(t)
	w.call("", "GET", "/health/ready", "", http.StatusOK)
	w.api.Drain()
	w.call("", "GET", "/health/ready", "", http.StatusServiceUnavailable)
	w.call("", "GET", "/health/live", "", http.StatusOK)

	w.issuer.Down.Store(true)
	w.call(w.token("app", "user-1"), "GET", "/v1/services", "", http.StatusServiceUnavailable)
}
