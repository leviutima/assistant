package speech

import (
	"strings"
	"testing"
)

const example = `# Fala

Um texto livre é ignorado.

## Regras
- Responder em uma frase.

## Abreviações
- vc: você
- mt: muito

## Entender

### aprovar
- pode
- pode seguir

### adiar_tarefas
- joga {itens} para amanhã

## Responder

### tarefas_adiadas
- Pronto, passei {quantidade} para amanhã.
- Feito, {quantidade} ficaram para amanhã.
`

func TestReadsAGuide(t *testing.T) {
	guide, err := Parse(strings.ReplaceAll(example, "\n", "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if guide.Phrases() != 3 || guide.Variations() != 2 || len(guide.Rules) != 1 || guide.Abbreviations["vc"] != "você" {
		t.Errorf("got %+v", guide)
	}
}

func TestPointsAtWhatIsWrong(t *testing.T) {
	cases := map[string][2]string{
		"is in adiar_tarefas and in aprovar": {"- joga {itens} para amanhã", "- PODE!"},
		"does not have the same slots":       {"Feito, {quantidade}", "Feito, {total}"},
		"is outside a group":                 {"### aprovar\n", ""},
		"has no phrases":                     {"- pode\n- pode seguir\n", ""},
		"not a valid slot":                   {"{itens}", "{Os Itens}"},
		"not a valid name":                   {"### aprovar", "### Aprovar tudo"},
		"appears twice":                      {"### adiar_tarefas", "### aprovar"},
		"short: long":                        {"- mt: muito", "- vc: vocês"},
		"are required":                       {"## Responder", "## Outra"},
	}
	for want, change := range cases {
		if _, err := Parse(strings.Replace(example, change[0], change[1], 1)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want an error with %q", err, want)
		}
	}
}

func TestSimplifiesAPhrase(t *testing.T) {
	abbreviations := map[string]string{"vc": "você", "mt": "muito"}
	for text, want := range map[string]string{
		"VC tá MT rápido, né?!":  "voce ta muito rapido ne",
		"  joga   pra  amanhã ":  "joga pra amanha",
		"adia {itens} às 18:30h": "adia {itens} as 18 30h",
		"...":                    "",
	} {
		if got := Simplify(text, abbreviations); got != want {
			t.Errorf("%q became %q, want %q", text, got, want)
		}
	}
}
