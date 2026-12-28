package events

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"assistant/internal/services"
)

var (
	now          = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	registration = services.Registration{
		Title:        "Servidor",
		Events:       []services.EventType{{Type: "computer.on", Title: "Ligou"}},
		Measurements: []services.MeasurementType{{Name: "memory.used", Title: "Memória", Unit: "%"}},
	}
)

func number(value float64) *float64 { return &value }

func TestSeparatesTheEventsItCannotKeep(t *testing.T) {
	event := func(change func(*Event)) Event {
		event := Event{ID: "e1", Type: "computer.on", At: now, Data: json.RawMessage(`{"name":"pc"}`)}
		change(&event)
		return event
	}
	accepted, rejected := CheckEvents([]Event{
		event(func(*Event) {}),
		event(func(e *Event) { e.Type = "computer.off" }),
		event(func(e *Event) { e.ID = "with space" }),
		event(func(e *Event) { e.Data = json.RawMessage(`[1]`) }),
		event(func(e *Event) { e.Data = json.RawMessage(`{"a":"` + strings.Repeat("x", 9000) + `"}`) }),
		event(func(e *Event) { e.At = now.Add(6 * time.Minute) }),
		event(func(e *Event) { e.At = now.Add(-3 * 365 * 24 * time.Hour) }),
		event(func(e *Event) { e.At = time.Time{} }),
		event(func(e *Event) { e.Data = nil }),
		event(func(e *Event) { e.At = now.Add(time.Minute) }),
	}, registration, now)

	if len(accepted) != 3 || string(accepted[1].Data) != "{}" {
		t.Errorf("accepted %+v", accepted)
	}
	want := []Rejection{
		{1, ReasonUnknown}, {2, ReasonInvalid}, {3, ReasonInvalid}, {4, ReasonInvalid},
		{5, ReasonFuture}, {6, ReasonOld}, {7, ReasonInvalid},
	}
	if len(rejected) != len(want) {
		t.Fatalf("rejected %+v", rejected)
	}
	for index := range want {
		if rejected[index] != want[index] {
			t.Errorf("got %+v, want %+v", rejected[index], want[index])
		}
	}
}

func TestSeparatesTheMeasurementsItCannotKeep(t *testing.T) {
	accepted, rejected := CheckMeasurements([]Measurement{
		{Name: "memory.used", At: now, Value: number(0)},
		{Name: "disk.used", At: now, Value: number(1)},
		{Name: "memory.used", At: now},
		{Name: "memory.used", At: now, Value: number(math.Inf(1))},
		{Name: "memory.used", At: now, Value: number(1), Label: strings.Repeat("x", 101)},
		{Name: "memory.used", At: now.Add(-91 * 24 * time.Hour), Value: number(1)},
	}, registration, now)
	if len(accepted) != 1 || len(rejected) != 5 {
		t.Fatalf("accepted %d, rejected %+v", len(accepted), rejected)
	}
	if rejected[0].Reason != ReasonUnknown || rejected[4].Reason != ReasonOld {
		t.Errorf("rejected %+v", rejected)
	}
}
