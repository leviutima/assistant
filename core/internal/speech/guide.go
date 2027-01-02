package speech

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type Guide struct {
	Rules         []string
	Abbreviations map[string]string
	Requests      map[string][]string
	Answers       map[string][]string
	Sounds        map[string]string
}

const (
	sectionRules         = "Regras"
	sectionAbbreviations = "Abreviações"
	sectionRequests      = "Entender"
	sectionAnswers       = "Responder"
	sectionSounds        = "Pronúncias"

	topicPrefix = "saber_"
)

var (
	groupName   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,59}$`)
	placeholder = regexp.MustCompile(`\{[^{}]*\}`)
	validSlot   = regexp.MustCompile(`^\{[a-z][a-z0-9_]*\}$`)
)

func Parse(text string) (Guide, error) {
	guide := Guide{Abbreviations: map[string]string{}, Requests: map[string][]string{}, Answers: map[string][]string{}, Sounds: map[string]string{}}
	var problems []error
	var section, group string
	for number, line := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		fail := func(format string, values ...any) {
			problems = append(problems, fmt.Errorf("line %d: %s", number+1, fmt.Sprintf(format, values...)))
		}
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "### "):
			group = strings.TrimSpace(line[4:])
			groups := guide.groups(section)
			if groups == nil {
				group = ""
				continue
			}
			if _, repeated := groups[group]; repeated {
				fail("%s appears twice", group)
			}
			if !groupName.MatchString(group) {
				fail("%q is not a valid name", group)
			}
			groups[group] = nil
		case strings.HasPrefix(line, "## "):
			section, group = strings.TrimSpace(line[3:]), ""
		case strings.HasPrefix(line, "- "):
			item := strings.TrimSpace(line[2:])
			switch section {
			case sectionRules:
				guide.Rules = append(guide.Rules, item)
			case sectionAbbreviations:
				short, long, found := strings.Cut(item, ":")
				short, long = strings.ToLower(strings.TrimSpace(short)), strings.TrimSpace(long)
				if _, repeated := guide.Abbreviations[short]; !found || short == "" || long == "" || repeated {
					fail("an abbreviation must be written once, as short: long")
					continue
				}
				guide.Abbreviations[short] = long
			case sectionSounds:
				word, sound, found := strings.Cut(item, ":")
				word, sound = strings.ToLower(strings.TrimSpace(word)), strings.TrimSpace(sound)
				if _, repeated := guide.Sounds[word]; !found || word == "" || sound == "" || repeated {
					fail("a pronunciation must be written once, as word: sound")
					continue
				}
				guide.Sounds[word] = sound
			case sectionRequests, sectionAnswers:
				if group == "" {
					fail("%q is outside a group", item)
					continue
				}
				for _, slot := range placeholder.FindAllString(item, -1) {
					if !validSlot.MatchString(slot) {
						fail("%s is not a valid slot", slot)
					}
				}
				groups := guide.groups(section)
				groups[group] = append(groups[group], item)
			}
		}
	}
	problems = append(problems, guide.check()...)
	return guide, errors.Join(problems...)
}

func (g Guide) groups(section string) map[string][]string {
	switch section {
	case sectionRequests:
		return g.Requests
	case sectionAnswers:
		return g.Answers
	}
	return nil
}

func (g Guide) check() []error {
	var problems []error
	if len(g.Requests) == 0 || len(g.Answers) == 0 {
		problems = append(problems, fmt.Errorf("the sections %s and %s are required", sectionRequests, sectionAnswers))
	}
	owners := map[string]string{}
	for _, name := range sortedNames(g.Requests) {
		if len(g.Requests[name]) == 0 {
			problems = append(problems, fmt.Errorf("%s has no phrases", name))
		}
		for _, phrase := range g.Requests[name] {
			key := Simplify(phrase, g.Abbreviations)
			if owner, taken := owners[key]; taken {
				problems = append(problems, fmt.Errorf("%q is in %s and in %s", phrase, owner, name))
			}
			owners[key] = name
		}
	}
	for _, name := range sortedNames(g.Answers) {
		answers := g.Answers[name]
		if len(answers) == 0 {
			problems = append(problems, fmt.Errorf("%s has no answers", name))
			continue
		}
		for _, answer := range answers[1:] {
			if !slices.Equal(slots(answer), slots(answers[0])) {
				problems = append(problems, fmt.Errorf("%s: %q does not have the same slots as the first answer", name, answer))
			}
		}
	}
	return append(problems, g.checkTopics()...)
}

func (g Guide) checkTopics() []error {
	var problems []error
	for _, name := range sortedNames(g.Requests) {
		if IsTopic(name) && len(g.Answers[name]) == 0 {
			problems = append(problems, fmt.Errorf("%s needs an answer with the same name", name))
		}
	}
	for _, name := range sortedNames(g.Answers) {
		if !IsTopic(name) {
			continue
		}
		if len(g.Requests[name]) == 0 {
			problems = append(problems, fmt.Errorf("%s needs a question with the same name", name))
		}
		if slices.ContainsFunc(append(slices.Clone(g.Requests[name]), g.Answers[name]...), placeholder.MatchString) {
			problems = append(problems, fmt.Errorf("%s cannot have slots", name))
		}
	}
	return problems
}

func IsTopic(request string) bool { return strings.HasPrefix(request, topicPrefix) }

func (g Guide) Phrases() int    { return total(g.Requests) }
func (g Guide) Variations() int { return total(g.Answers) }

func total(groups map[string][]string) int {
	sum := 0
	for _, items := range groups {
		sum += len(items)
	}
	return sum
}

func slots(answer string) []string {
	found := placeholder.FindAllString(answer, -1)
	slices.Sort(found)
	return slices.Compact(found)
}

func sortedNames(groups map[string][]string) []string {
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
