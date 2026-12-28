package conversation

import "testing"

func TestLeavesTheNameOutOfTheRequest(t *testing.T) {
	for said, expected := range map[string]string{
		"Argos, como está meu dia?":              "como está meu dia?",
		"argos como está meu dia":                "como está meu dia",
		"Ei Argos, desliga o computador":         "desliga o computador",
		"oi argos":                               "oi",
		"Bom dia, Argos! Como está meu dia?":     "Bom dia! Como está meu dia?",
		"como está meu dia, Argos?":              "como está meu dia?",
		"valeu argos":                            "valeu",
		"Argos":                                  "oi",
		"Argos?":                                 "oi",
		"cria uma tarefa para ler sobre o Argos": "cria uma tarefa para ler sobre o Argos",
		"anota argoset":                          "anota argoset",
		"argoset":                                "argoset",
		"?":                                      "?",
	} {
		if rest := withoutName(said); rest != expected {
			t.Errorf("%q: got %q, expected %q", said, rest, expected)
		}
	}
}
