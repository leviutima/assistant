package conversation

import (
	"testing"

	"assistant/internal/speech"
)

func TestLeavesTheNameOutOfTheRequest(t *testing.T) {
	voice, err := speech.NewVoice(speech.Guide{})
	if err != nil {
		t.Fatal(err)
	}
	for said, expected := range map[string]string{
		"Argos, como está meu dia?":              "como está meu dia?",
		"argos como está meu dia":                "como está meu dia",
		"Ei Argos, desliga o computador":         "desliga o computador",
		"oi argos":                               "oi",
		"Bom dia, Argos! Como está meu dia?":     "Bom dia! Como está meu dia?",
		"como está meu dia, Argos?":              "como está meu dia?",
		"valeu argos":                            "valeu",
		"EAI ARGOS":                              "EAI",
		"salve argos!":                           "salve!",
		"como está o argos":                      "como está o argos",
		"reinicia o argos?":                      "reinicia o argos?",
		"Argos":                                  "oi",
		"Argos?":                                 "oi",
		"cria uma tarefa para ler sobre o Argos": "cria uma tarefa para ler sobre o Argos",
		"anota argoset":                          "anota argoset",
		"argoset":                                "argoset",
		"?":                                      "?",
	} {
		if rest := withoutName(said, voice); rest != expected {
			t.Errorf("%q: got %q, expected %q", said, rest, expected)
		}
	}
}
