package phrases

import (
	"os"
	"strings"
	"testing"
	"time"

	"assistant/internal/when"
)

const enoughRight = 0.9

var abbreviations = map[string]string{
	"pra": "para", "tá": "está", "ta": "está", "to": "estou", "hj": "hoje", "vc": "você", "oq": "o que", "pc": "computador",
}

func lines(t *testing.T, name string) []Example {
	t.Helper()
	text, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var found []Example
	for line := range strings.Lines(string(text)) {
		request, phrase, _ := strings.Cut(strings.TrimSpace(line), "|")
		found = append(found, Example{Request: request, Phrase: phrase})
	}
	return found
}

func matcher(t *testing.T) *Matcher {
	now := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	return New(lines(t, "examples.txt"), abbreviations, func(_, slot, text string) bool {
		_, day := when.ParseDay(text, now)
		return slot != "dia" || day
	})
}

func TestUnderstandsPhrasesItHasNotSeen(t *testing.T) {
	known := matcher(t)
	said := lines(t, "said.txt")
	right := 0
	for _, phrase := range said {
		found := known.Find(phrase.Phrase)
		switch {
		case !Clear(found):
			if phrase.Request == "nada" {
				right++
			} else {
				t.Logf("asks about %q: %v", phrase.Phrase, found)
			}
		case found[0].Request == phrase.Request:
			right++
		default:
			t.Errorf("%q was taken as %s (%.2f), not %s", phrase.Phrase, found[0].Request, found[0].Score, phrase.Request)
		}
	}
	if share := float64(right) / float64(len(said)); share < enoughRight {
		t.Errorf("understood only %.0f%% of the phrases", share*100)
	}
}

func TestKeepsTheTextOfTheSlots(t *testing.T) {
	found := matcher(t).Find("Deixa a Reunião com o João pra depois de amanhã")
	if !Clear(found) || found[0].Slots["titulo"] != "a Reunião com o João" || found[0].Slots["dia"] != "depois de amanhã" {
		t.Fatalf("got %+v", found)
	}
}

func TestNoticesWhenTheMainWordWasSwapped(t *testing.T) {
	known := New([]Example{{Request: "portao", Phrase: "para que serve o portão"}, {Request: "dia", Phrase: "como está meu dia"}}, nil, nil)
	for text, swapped := range map[string]bool{"para que serve o limão": true, "para que serve esse portão": false, "serve o portão": false} {
		found := known.Find(text)
		if len(found) == 0 || found[0].Request != "portao" || found[0].Swapped != swapped {
			t.Errorf("%q: got %+v", text, found)
		}
	}
}

func TestIgnoresEmptyAndVeryLongTexts(t *testing.T) {
	known := matcher(t)
	for _, text := range []string{"", "?!", strings.Repeat("liga o computador ", 40)} {
		if found := known.Find(text); len(found) != 0 {
			t.Errorf("%q: got %v", text, found)
		}
	}
}
