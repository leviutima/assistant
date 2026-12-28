package events

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"time"
	"unicode/utf8"

	"assistant/internal/services"
)

const (
	MaxBatch             = 500
	EventRetention       = 2 * 365 * 24 * time.Hour
	MeasurementRetention = 90 * 24 * time.Hour
	clockTolerance       = 5 * time.Minute
	maxDataBytes         = 8 << 10
	maxLabel             = 100
)

type Reason string

const (
	ReasonUnknown Reason = "unknown"
	ReasonInvalid Reason = "invalid"
	ReasonFuture  Reason = "in_the_future"
	ReasonOld     Reason = "too_old"
)

type Event struct {
	ID   string          `json:"id"`
	Type string          `json:"type"`
	At   time.Time       `json:"at"`
	Data json.RawMessage `json:"data"`
}

type Measurement struct {
	Name  string    `json:"name"`
	Label string    `json:"label"`
	At    time.Time `json:"at"`
	Value *float64  `json:"value"`
}

type Rejection struct {
	Index  int    `json:"index"`
	Reason Reason `json:"reason"`
}

var eventID = regexp.MustCompile(`^[\w:.-]{1,200}$`)

func CheckEvents(events []Event, registration services.Registration, now time.Time) ([]Event, []Rejection) {
	accepted, rejected := []Event{}, []Rejection{}
	for index, event := range events {
		reason := checkMoment(event.At, now, EventRetention)
		if len(bytes.TrimSpace(event.Data)) == 0 || bytes.Equal(bytes.TrimSpace(event.Data), []byte("null")) {
			event.Data = json.RawMessage("{}")
		}
		switch {
		case !registration.HasEvent(event.Type):
			reason = ReasonUnknown
		case !eventID.MatchString(event.ID), !isObject(event.Data), bytes.Contains(event.Data, []byte(`\u0000`)):
			reason = ReasonInvalid
		}
		if reason != "" {
			rejected = append(rejected, Rejection{Index: index, Reason: reason})
			continue
		}
		accepted = append(accepted, event)
	}
	return accepted, rejected
}

func CheckMeasurements(measurements []Measurement, registration services.Registration, now time.Time) ([]Measurement, []Rejection) {
	accepted, rejected := []Measurement{}, []Rejection{}
	for index, measurement := range measurements {
		reason := checkMoment(measurement.At, now, MeasurementRetention)
		switch {
		case !registration.HasMeasurement(measurement.Name):
			reason = ReasonUnknown
		case measurement.Value == nil, math.IsInf(*measurement.Value, 0), math.IsNaN(*measurement.Value),
			utf8.RuneCountInString(measurement.Label) > maxLabel, bytes.ContainsRune([]byte(measurement.Label), 0):
			reason = ReasonInvalid
		}
		if reason != "" {
			rejected = append(rejected, Rejection{Index: index, Reason: reason})
			continue
		}
		accepted = append(accepted, measurement)
	}
	return accepted, rejected
}

func checkMoment(at, now time.Time, retention time.Duration) Reason {
	switch {
	case at.IsZero():
		return ReasonInvalid
	case at.After(now.Add(clockTolerance)):
		return ReasonFuture
	case at.Before(now.Add(-retention)):
		return ReasonOld
	}
	return ""
}

func isObject(data json.RawMessage) bool {
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) <= maxDataBytes && json.Valid(trimmed) && trimmed[0] == '{'
}
