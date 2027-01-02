package phrases

import (
	"strings"
	"testing"
)

func garden() *Subjects {
	return NewSubjects([]Example{
		{Request: "saber_portao", Phrase: "o que é o portão"},
		{Request: "saber_portao", Phrase: "como abro o portão pelo controle"},
		{Request: "saber_horta", Phrase: "como planto alface na horta"},
		{Request: "saber_horta", Phrase: "quando rego a horta"},
		{Request: "criar_tarefa", Phrase: "anota {titulo} na lista"},
	}, nil, func(request string) bool { return strings.HasPrefix(request, "saber_") })
}

func TestFindsTheSubjectOfALongSentence(t *testing.T) {
	for text, want := range map[string]Subject{
		"cara, ontem eu fui mexer no portão e perdi o controle":  {Request: "saber_portao", Phrase: "o que é o portão", Sure: true},
		"minha horta tem muita alface":                           {Request: "saber_horta", Phrase: "como planto alface na horta", Sure: true},
		"será que a horta aguenta o sol forte dessa semana toda": {Request: "saber_horta", Phrase: "como planto alface na horta"},
	} {
		found := garden().Find(text)
		if len(found) != 1 || found[0].Request != want.Request || found[0].Phrase != want.Phrase || found[0].Sure != want.Sure {
			t.Errorf("%q: got %+v", text, found)
		}
	}
}

func TestDoesNotGuessASubject(t *testing.T) {
	for _, text := range []string{"", "como faço um bolo", "quando sai o filme", "anota isso na lista", "mano, e aí"} {
		if found := garden().Find(text); len(found) != 0 {
			t.Errorf("%q: got %+v", text, found)
		}
	}
}

func TestIsNotSureBetweenTwoSubjects(t *testing.T) {
	found := garden().Find("o portão da horta")
	if len(found) != 2 || found[0].Sure || found[1].Sure {
		t.Errorf("got %+v", found)
	}
}
