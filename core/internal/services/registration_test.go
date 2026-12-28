package services

import (
	"strings"
	"testing"
)

func valid() Registration {
	return Registration{
		Title:        "Servidor",
		Events:       []EventType{{Type: "computer.on", Title: "Computador ligou"}},
		Measurements: []MeasurementType{{Name: "memory.used", Title: "Memória", Unit: "%"}},
	}
}

func TestAcceptsACompleteRegistration(t *testing.T) {
	registration := valid()
	if err := registration.Check(); err != nil {
		t.Fatal(err)
	}
	if !registration.HasEvent("computer.on") || registration.HasEvent("memory.used") {
		t.Error("events are mixed up")
	}
	if !registration.HasMeasurement("memory.used") || registration.HasMeasurement("computer.on") {
		t.Error("measurements are mixed up")
	}
}

func TestRefusesABrokenRegistration(t *testing.T) {
	cases := map[string]func(*Registration){
		"title must have":  func(r *Registration) { r.Title = "  " },
		"not a valid":      func(r *Registration) { r.Events[0].Type = "Computer On" },
		"is repeated":      func(r *Registration) { r.Events = append(r.Events, r.Events[0]) },
		"the title of":     func(r *Registration) { r.Measurements[0].Title = strings.Repeat("á", 101) },
		"unit of":          func(r *Registration) { r.Measurements[0].Unit = strings.Repeat("x", 21) },
		"can have at most": func(r *Registration) { r.Events = make([]EventType, 201) },
	}
	for want, change := range cases {
		registration := valid()
		change(&registration)
		if err := registration.Check(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want an error with %q", err, want)
		}
	}
}
