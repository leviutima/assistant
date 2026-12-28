package services

import (
	"fmt"
	"regexp"
	"unicode/utf8"
)

const (
	RiskRead    = "read"
	RiskUndo    = "undo"
	RiskConfirm = "confirm"

	KindText = "text"
	KindDay  = "day"
	KindTime = "time"

	maxPhrases = 100
	maxPhrase  = 200
)

var wordName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,59}$`)

type Parameter struct {
	Name     string `json:"name"`
	Title    string `json:"title"`
	Kind     string `json:"kind"`
	Required bool   `json:"required"`
}

type Skill struct {
	Name       string      `json:"name"`
	Title      string      `json:"title"`
	Request    string      `json:"request"`
	Risk       string      `json:"risk"`
	Asks       string      `json:"asks"`
	Phrases    []string    `json:"phrases"`
	Parameters []Parameter `json:"parameters"`
}

func (s Skill) NeedsConfirmation() bool { return s.Risk != RiskRead && s.Risk != RiskUndo }

func (s Skill) Parameter(name string) (Parameter, bool) {
	for _, parameter := range s.Parameters {
		if parameter.Name == name {
			return parameter, true
		}
	}
	return Parameter{}, false
}

func (r Registration) checkSkills() error {
	if len(r.Skills) > maxDefinitions || len(r.Answers) > maxDefinitions {
		return fmt.Errorf("a service can have at most %d skills and answers", maxDefinitions)
	}
	seen, requests := map[string]bool{}, map[string]bool{}
	for _, skill := range r.Skills {
		if err := checkDefinition("skill", skill.Name, skill.Title, seen); err != nil {
			return err
		}
		if !wordName.MatchString(skill.Request) || requests[skill.Request] {
			return fmt.Errorf("the request of %s must be a valid name, used once", skill.Name)
		}
		requests[skill.Request] = true
		if skill.Risk != "" && skill.Risk != RiskRead && skill.Risk != RiskUndo && skill.Risk != RiskConfirm {
			return fmt.Errorf("the risk of %s must be read, undo or confirm", skill.Name)
		}
		if skill.Asks != "" && !wordName.MatchString(skill.Asks) {
			return fmt.Errorf("the question of %s is not a valid name", skill.Name)
		}
		if err := checkPhrases(skill.Name, skill.Phrases); err != nil {
			return err
		}
		names := map[string]bool{}
		for _, parameter := range skill.Parameters {
			known := parameter.Kind == KindText || parameter.Kind == KindDay || parameter.Kind == KindTime
			if !wordName.MatchString(parameter.Name) || names[parameter.Name] || !validTitle(parameter.Title) || !known {
				return fmt.Errorf("the parameter %q of %s is not valid", parameter.Name, skill.Name)
			}
			names[parameter.Name] = true
		}
	}
	for situation, answers := range r.Answers {
		if !wordName.MatchString(situation) {
			return fmt.Errorf("%q is not a valid situation", situation)
		}
		if err := checkPhrases(situation, answers); err != nil {
			return err
		}
	}
	return nil
}

func checkPhrases(name string, phrases []string) error {
	if len(phrases) > maxPhrases {
		return fmt.Errorf("%s has too many phrases", name)
	}
	for _, phrase := range phrases {
		if phrase == "" || utf8.RuneCountInString(phrase) > maxPhrase {
			return fmt.Errorf("the phrases of %s must have 1 to %d characters", name, maxPhrase)
		}
	}
	return nil
}
