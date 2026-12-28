package speech

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type Token struct {
	Word  string
	Start int
	End   int
}

func Simplify(text string, abbreviations map[string]string) string {
	tokens := Tokens(Normalize(text), abbreviations)
	words := make([]string, len(tokens))
	for index, token := range tokens {
		words[index] = token.Word
	}
	return strings.Join(words, " ")
}

func Normalize(text string) string { return norm.NFC.String(text) }

func Tokens(text string, abbreviations map[string]string) []Token {
	var tokens []Token
	add := func(start, end int) {
		word := strings.ToLower(text[start:end])
		long, known := abbreviations[word]
		if !known {
			tokens = append(tokens, Token{Word: Fold(word), Start: start, End: end})
			return
		}
		for _, part := range strings.FieldsFunc(long, separates) {
			tokens = append(tokens, Token{Word: Fold(part), Start: start, End: end})
		}
	}
	start := -1
	for index, letter := range text {
		switch {
		case separates(letter) && start >= 0:
			add(start, index)
			start = -1
		case !separates(letter) && start < 0:
			start = index
		}
	}
	if start >= 0 {
		add(start, len(text))
	}
	return tokens
}

func Fold(text string) string {
	var plain strings.Builder
	for _, letter := range norm.NFD.String(strings.ToLower(text)) {
		if !unicode.Is(unicode.Mn, letter) {
			plain.WriteRune(letter)
		}
	}
	return plain.String()
}

func separates(letter rune) bool {
	return !unicode.IsLetter(letter) && !unicode.IsDigit(letter) && !unicode.IsMark(letter) &&
		letter != '{' && letter != '}' && letter != '_'
}
