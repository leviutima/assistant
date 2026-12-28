package speech

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func Simplify(text string, abbreviations map[string]string) string {
	var words []string
	split := func(text string) []string {
		return strings.FieldsFunc(strings.ToLower(text), func(letter rune) bool {
			return !unicode.IsLetter(letter) && !unicode.IsDigit(letter) && !unicode.IsMark(letter) && letter != '{' && letter != '}' && letter != '_'
		})
	}
	for _, word := range split(norm.NFC.String(text)) {
		if long, known := abbreviations[word]; known {
			words = append(words, split(long)...)
		} else {
			words = append(words, word)
		}
	}
	var plain strings.Builder
	for _, letter := range norm.NFD.String(strings.Join(words, " ")) {
		if !unicode.Is(unicode.Mn, letter) {
			plain.WriteRune(letter)
		}
	}
	return plain.String()
}
