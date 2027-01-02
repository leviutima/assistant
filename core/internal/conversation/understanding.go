package conversation

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"assistant/internal/phrases"
	"assistant/internal/services"
	"assistant/internal/speech"
	"assistant/internal/when"
)

const (
	partCertain   = 0.9
	maxParts      = 4
	maxGuesses    = 2
	safeCertain   = 0.56
	safeAdvantage = 0.12
)

var ordinals = map[string]int{
	"primeiro": 1, "primeira": 1, "segundo": 2, "segunda": 2, "terceiro": 3, "terceira": 3, "quarto": 4, "quarta": 4,
	"um": 1, "uma": 1, "dois": 2, "duas": 2, "tres": 3, "quatro": 4,
	"a": 1, "b": 2, "c": 3, "d": 4, "1": 1, "2": 2, "3": 3, "4": 4,
}

type known struct {
	service string
	title   string
	skill   services.Skill
}

type knowledge struct {
	skills  map[string]known
	order   []string
	answers map[string][]string
	titles  map[string]string
	events  map[string]string
	voice   *speech.Voice
	matcher *phrases.Matcher
	topics  *phrases.Subjects
}

func (e *Engine) learnFrom(ctx context.Context, now time.Time) (*knowledge, error) {
	registered, err := e.store.Registered(ctx)
	if err != nil {
		return nil, err
	}
	learned, err := e.store.Learned(ctx)
	if err != nil {
		return nil, err
	}
	know := &knowledge{skills: map[string]known{}, answers: map[string][]string{}, titles: map[string]string{}, events: map[string]string{}, voice: e.voice}
	for _, service := range registered {
		know.titles[service.Name] = service.Definition.Title
		for _, event := range service.Definition.Events {
			know.events[service.Name+" "+event.Type] = event.Title
		}
		for situation, answers := range service.Definition.Answers {
			know.answers[situation] = append(know.answers[situation], answers...)
		}
		if !e.services.Reaches(service.Name) {
			continue
		}
		for _, skill := range service.Definition.Skills {
			if _, taken := know.skills[skill.Request]; !taken && !builtin[skill.Request] {
				know.skills[skill.Request] = known{service: service.Name, title: service.Definition.Title, skill: skill}
				know.order = append(know.order, skill.Request)
			}
		}
	}
	know.study(learned, now)
	return know, nil
}

func (k *knowledge) study(learned []LearnedPhrase, now time.Time) {
	examples := k.examples(learned)
	k.matcher = phrases.New(examples, k.voice.Abbreviations, func(request, slot, text string) bool {
		return k.accepts(request, slot, text, now)
	})
	k.topics = phrases.NewSubjects(examples, k.voice.Abbreviations, k.isTopic)
}

func (k *knowledge) isTopic(request string) bool {
	_, topic := k.voice.Topic(request)
	return topic
}

func (k *knowledge) examples(learned []LearnedPhrase) []phrases.Example {
	var examples []phrases.Example
	add := func(request, phrase string) {
		if _, skill := k.skills[request]; skill || k.talks(request) {
			examples = append(examples, phrases.Example{Request: request, Phrase: phrase})
		}
	}
	addAll := func(requests map[string][]string) {
		names := make([]string, 0, len(requests))
		for name := range requests {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			for _, phrase := range requests[name] {
				add(name, phrase)
			}
		}
	}
	for _, item := range learned {
		add(item.Request, item.Phrase)
	}
	addAll(k.voice.OwnRequests())
	for _, request := range k.order {
		for _, phrase := range k.skills[request].skill.Phrases {
			add(request, phrase)
		}
	}
	addAll(k.voice.StandardRequests())
	return examples
}

func (k *knowledge) talks(request string) bool {
	return k.isTopic(request) || builtin[request]
}

func (k *knowledge) clear(matches []phrases.Match) bool {
	if len(matches) > 0 && matches[0].Guess {
		return false
	}
	if phrases.Clear(matches) {
		return true
	}
	if len(matches) == 0 || !k.onlyTells(matches[0].Request) || matches[0].Score < safeCertain || matches[0].Swapped {
		return false
	}
	return len(matches) == 1 || matches[0].Score-matches[1].Score >= safeAdvantage
}

func (k *knowledge) onlyTells(request string) bool {
	if found, isSkill := k.skills[request]; isSkill {
		return found.skill.Risk == services.RiskRead
	}
	return k.talks(request) && !changes[request]
}

func (k *knowledge) accepts(request, slot, text string, now time.Time) bool {
	if request == requestChoose {
		return ordinals[speech.Fold(text)] > 0
	}
	if parameter, found := k.skills[request].skill.Parameter(slot); found {
		switch parameter.Kind {
		case services.KindDay:
			_, valid := when.ParseDay(text, now)
			return valid
		case services.KindTime:
			found := when.Extract(text, now)
			return found.Time != "" && found.Rest == ""
		}
	}
	return true
}

func (k *knowledge) orderFor(match phrases.Match, said string, now time.Time) Order {
	order := Order{Request: match.Request, Values: map[string]string{}, Said: said}
	found, isSkill := k.skills[match.Request]
	if !isSkill {
		order.Values = match.Slots
		if k.isTopic(match.Request) {
			order.Phrase = said
		}
		return order
	}
	order.Service, order.Skill = found.service, found.skill.Name
	for slot, text := range match.Slots {
		k.fill(&order, found.skill, slot, text, now)
	}
	order.Phrase = generalize(said, match, found.skill)
	return order
}

func (k *knowledge) fill(order *Order, skill services.Skill, slot, text string, now time.Time) {
	parameter, declared := skill.Parameter(slot)
	if !declared {
		return
	}
	switch parameter.Kind {
	case services.KindDay:
		if day, valid := when.ParseDay(text, now); valid {
			order.Values[slot] = day.String()
		}
	case services.KindTime:
		if found := when.Extract(text, now); found.Time != "" {
			order.Values[slot] = found.Time
		}
	default:
		order.Values[slot] = k.takeWhen(order, skill, text, now)
	}
}

func (k *knowledge) takeWhen(order *Order, skill services.Skill, text string, now time.Time) string {
	var day, clock string
	for _, parameter := range skill.Parameters {
		if order.Values[parameter.Name] != "" {
			continue
		}
		switch parameter.Kind {
		case services.KindDay:
			day = parameter.Name
		case services.KindTime:
			clock = parameter.Name
		}
	}
	if day == "" && clock == "" {
		return capital(text)
	}
	found := when.Extract(text, now)
	if found.Rest == "" {
		return capital(text)
	}
	if day != "" && found.Day != nil {
		order.Values[day] = found.Day.String()
	}
	if clock != "" && found.Time != "" {
		order.Values[clock] = found.Time
	}
	return capital(found.Rest)
}

func generalize(said string, match phrases.Match, skill services.Skill) string {
	phrase := said
	for slot, text := range match.Slots {
		if parameter, declared := skill.Parameter(slot); !declared || parameter.Kind == services.KindText && !strings.Contains(phrase, text) {
			return ""
		}
		phrase = strings.Replace(phrase, text, "{"+slot+"}", 1)
	}
	literal := strings.ContainsFunc(slotPattern.ReplaceAllString(phrase, ""), unicode.IsLetter)
	if !literal {
		return ""
	}
	return phrase
}

func (k *knowledge) understand(text string) [][]phrases.Match {
	whole := slices.DeleteFunc(k.matcher.Find(text), func(match phrases.Match) bool {
		return match.Swapped && k.isTopic(match.Request)
	})
	for _, separator := range []string{" e depois ", " depois ", " e ", ", "} {
		pieces := strings.Split(text, separator)
		if len(pieces) < 2 || len(pieces) > maxParts {
			continue
		}
		var parts [][]phrases.Match
		requests := map[string]bool{}
		for _, piece := range pieces {
			found := k.matcher.Find(piece)
			if !phrases.Clear(found) || found[0].Score < partCertain || requests[found[0].Request] {
				break
			}
			if _, skill := k.skills[found[0].Request]; !skill {
				break
			}
			requests[found[0].Request] = true
			parts = append(parts, found)
		}
		if len(parts) == len(pieces) {
			return parts
		}
	}
	return [][]phrases.Match{k.addTopics(text, whole)}
}

func (k *knowledge) addTopics(text string, matches []phrases.Match) []phrases.Match {
	if k.clear(matches) {
		return matches
	}
	var guesses []phrases.Match
	for _, subject := range k.topics.Find(text) {
		guess := phrases.Match{Request: subject.Request, Phrase: subject.Phrase, Score: phrases.Certain, Guess: !subject.Sure}
		if subject.Sure {
			return []phrases.Match{guess}
		}
		guesses = append(guesses, guess)
	}
	if len(guesses) > maxGuesses {
		guesses = guesses[:maxGuesses]
	}
	for _, match := range matches {
		if !slices.ContainsFunc(guesses, func(guess phrases.Match) bool { return guess.Request == match.Request }) {
			guesses = append(guesses, match)
		}
	}
	return guesses
}

func (k *knowledge) label(match phrases.Match) (string, bool) {
	found, isSkill := k.skills[match.Request]
	if !isSkill {
		if question, topic := k.voice.Topic(match.Request); topic {
			return capital(question), true
		}
		title, listed := builtinTitles[match.Request]
		return title, listed
	}
	for _, parameter := range found.skill.Parameters {
		if text := match.Slots[parameter.Name]; text != "" {
			return found.skill.Title + ": " + text, true
		}
	}
	return found.skill.Title, true
}

func capital(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:]
}

func lower(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToLower(first)) + text[size:]
}
