package conversation

import (
	"regexp"
	"slices"

	"assistant/internal/speech"
)

const name = "Argos"

var (
	calledFirst   = regexp.MustCompile(`(?i)^\s*(?:(?:ei|ô|hey)\s*,?\s+)?argos(?:\s*[,.!?:;]+\s*|\s+|$)`)
	calledGreeted = regexp.MustCompile(`(?i)^\s*(oi|olá|ola|opa|fala|e aí|e ai|eae|bom dia|boa tarde|boa noite|valeu|obrigado|obrigada)\s*,?\s+argos\b`)
	calledLast    = regexp.MustCompile(`(?i)\s*,\s*argos\s*([.!?]*)\s*$`)
	endsCalled    = regexp.MustCompile(`(?i)^(.*\S)\s+argos\s*([.!?]*)\s*$`)
	hasWords      = regexp.MustCompile(`[\pL\pN]`)
)

func withoutName(text string, voice *speech.Voice) string {
	rest := calledFirst.ReplaceAllString(text, "")
	rest = calledGreeted.ReplaceAllString(rest, "$1")
	rest = calledLast.ReplaceAllString(rest, "$1")
	if ending := endsCalled.FindStringSubmatch(rest); ending != nil && isCourtesy(ending[1], voice) {
		rest = ending[1] + ending[2]
	}
	if !hasWords.MatchString(rest) && hasWords.MatchString(text) {
		return "oi"
	}
	return rest
}

func isCourtesy(text string, voice *speech.Voice) bool {
	said := speech.Simplify(text, voice.Abbreviations)
	for _, requests := range []map[string][]string{voice.OwnRequests(), voice.StandardRequests()} {
		for _, request := range []string{"saudacao", "elogio"} {
			if slices.ContainsFunc(requests[request], func(phrase string) bool {
				return speech.Simplify(phrase, voice.Abbreviations) == said
			}) {
				return true
			}
		}
	}
	return false
}
