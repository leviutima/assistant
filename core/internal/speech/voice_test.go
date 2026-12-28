package speech

import "testing"

func voice(t *testing.T, own Guide) *Voice {
	t.Helper()
	created, err := NewVoice(own)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func TestPrefersTheOwnAnswersThenTheOnesOfTheService(t *testing.T) {
	own := voice(t, Guide{Answers: map[string][]string{"desfeito": {"Voltei tudo."}, "tarefa": {"Anotei para {dia}."}}})
	if text, _ := own.Say("desfeito", nil, nil, "Do serviço."); text != "Voltei tudo." {
		t.Errorf("got %q", text)
	}
	if text, _ := own.Say("tarefa", map[string]string{"dia": ""}, nil, "Anotei."); text != "Anotei." {
		t.Errorf("an answer without its value was used: %q", text)
	}
	if text, found := voice(t, Guide{}).Say("nada_para_desfazer", nil, nil); !found || text == "" {
		t.Error("the standard answer is missing")
	}
	if _, found := own.Say("desconhecida", nil, nil); found {
		t.Error("an unknown situation has no answer")
	}
}

func TestDoesNotRepeatTheLastAnswer(t *testing.T) {
	own := voice(t, Guide{Answers: map[string][]string{"oi": {"A", "B", "C"}}})
	for _, example := range []struct {
		previous []string
		want     string
	}{{nil, "A"}, {[]string{"A"}, "B"}, {[]string{"B", "A"}, "C"}, {[]string{"C", "B", "A"}, "A"}} {
		if text, _ := own.Say("oi", nil, example.previous); text != example.want {
			t.Errorf("after %v: got %q, want %q", example.previous, text, example.want)
		}
	}
}
