package conversation

import "regexp"

const name = "Argos"

var (
	calledFirst   = regexp.MustCompile(`(?i)^\s*(?:(?:ei|ô|hey)\s*,?\s+)?argos(?:\s*[,.!?:;]+\s*|\s+|$)`)
	calledGreeted = regexp.MustCompile(`(?i)^\s*(oi|olá|ola|opa|fala|e aí|e ai|eae|bom dia|boa tarde|boa noite|valeu|obrigado|obrigada)\s*,?\s+argos\b`)
	calledLast    = regexp.MustCompile(`(?i)\s*,\s*argos\s*([.!?]*)\s*$`)
	hasWords      = regexp.MustCompile(`[\pL\pN]`)
)

func withoutName(text string) string {
	rest := calledFirst.ReplaceAllString(text, "")
	rest = calledGreeted.ReplaceAllString(rest, "$1")
	rest = calledLast.ReplaceAllString(rest, "$1")
	if !hasWords.MatchString(rest) && hasWords.MatchString(text) {
		return "oi"
	}
	return rest
}
