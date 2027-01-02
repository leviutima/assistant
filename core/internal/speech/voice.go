package speech

import (
	_ "embed"
	"maps"
	"slices"
	"strings"
)

//go:embed default.md
var defaultText string

type Voice struct {
	Abbreviations map[string]string
	Sounds        map[string]string
	own           Guide
	standard      Guide
}

func NewVoice(own Guide) (*Voice, error) {
	standard, err := Parse(defaultText)
	if err != nil {
		return nil, err
	}
	voice := &Voice{Abbreviations: maps.Clone(standard.Abbreviations), Sounds: maps.Clone(standard.Sounds), own: own, standard: standard}
	maps.Copy(voice.Abbreviations, own.Abbreviations)
	maps.Copy(voice.Sounds, own.Sounds)
	return voice, nil
}

func (v *Voice) OwnRequests() map[string][]string      { return v.own.Requests }
func (v *Voice) StandardRequests() map[string][]string { return v.standard.Requests }

func (v *Voice) Topic(request string) (string, bool) {
	if !IsTopic(request) || len(v.own.Requests[request]) == 0 {
		return "", false
	}
	return v.own.Requests[request][0], true
}

func (v *Voice) Say(situation string, values map[string]string, previous []string, extra ...string) (string, bool) {
	for _, answers := range [][]string{v.own.Answers[situation], extra, v.standard.Answers[situation]} {
		var ready []string
		for _, answer := range answers {
			if text, complete := fill(answer, values); complete {
				ready = append(ready, text)
			}
		}
		if len(ready) > 0 {
			return leastRecent(ready, previous), true
		}
	}
	return "", false
}

func fill(answer string, values map[string]string) (string, bool) {
	complete := true
	text := placeholder.ReplaceAllStringFunc(answer, func(slot string) string {
		value := values[strings.Trim(slot, "{}")]
		complete = complete && value != ""
		return value
	})
	return text, complete
}

func leastRecent(ready, previous []string) string {
	best, age := ready[0], -1
	for _, text := range ready {
		position := slices.Index(previous, text)
		if position < 0 {
			return text
		}
		if position > age {
			best, age = text, position
		}
	}
	return best
}
