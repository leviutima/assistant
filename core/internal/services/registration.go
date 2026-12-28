package services

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	maxTitle       = 100
	maxDefinitions = 200
)

var definitionName = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,59}$`)

type EventType struct {
	Type  string `json:"type"`
	Title string `json:"title"`
}

type MeasurementType struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Unit  string `json:"unit"`
}

type Registration struct {
	Title        string              `json:"title"`
	Events       []EventType         `json:"events"`
	Measurements []MeasurementType   `json:"measurements"`
	Skills       []Skill             `json:"skills"`
	Answers      map[string][]string `json:"answers"`
}

func (r Registration) Check() error {
	if !validTitle(r.Title) {
		return fmt.Errorf("title must have 1 to %d characters", maxTitle)
	}
	if len(r.Events) > maxDefinitions || len(r.Measurements) > maxDefinitions {
		return fmt.Errorf("a service can have at most %d events and measurements", maxDefinitions)
	}
	seen := map[string]bool{}
	for _, event := range r.Events {
		if err := checkDefinition("event", event.Type, event.Title, seen); err != nil {
			return err
		}
	}
	seen = map[string]bool{}
	for _, measurement := range r.Measurements {
		if err := checkDefinition("measurement", measurement.Name, measurement.Title, seen); err != nil {
			return err
		}
		if utf8.RuneCountInString(measurement.Unit) > 20 {
			return fmt.Errorf("the unit of %s is too long", measurement.Name)
		}
	}
	return r.checkSkills()
}

func checkDefinition(kind, name, title string, seen map[string]bool) error {
	switch {
	case !definitionName.MatchString(name):
		return fmt.Errorf("%q is not a valid %s name", name, kind)
	case seen[name]:
		return fmt.Errorf("the %s %s is repeated", kind, name)
	case !validTitle(title):
		return fmt.Errorf("the title of %s must have 1 to %d characters", name, maxTitle)
	}
	seen[name] = true
	return nil
}

func validTitle(title string) bool {
	return strings.TrimSpace(title) != "" && utf8.RuneCountInString(title) <= maxTitle
}

func (r Registration) HasEvent(name string) bool {
	for _, event := range r.Events {
		if event.Type == name {
			return true
		}
	}
	return false
}

func (r Registration) HasMeasurement(name string) bool {
	for _, measurement := range r.Measurements {
		if measurement.Name == name {
			return true
		}
	}
	return false
}
