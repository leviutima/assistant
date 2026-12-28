package when

import (
	"testing"
	"time"
)

var now = time.Date(2026, 12, 28, 15, 0, 0, 0, time.FixedZone("BRT", -3*3600))

func TestExtract(t *testing.T) {
	cases := []struct{ text, rest, day, time string }{
		{"comprar pão amanhã", "comprar pão", "2026-12-29", ""},
		{"Reunião com a Ana amanhã às 15h30", "Reunião com a Ana", "2026-12-29", "15:30"},
		{"dentista sexta às 3 da tarde", "dentista", "2027-01-01", "15:00"},
		{"pagar a conta dia 5", "pagar a conta", "2027-01-05", ""},
		{"viagem 20/02", "viagem", "2027-02-20", ""},
		{"ligar para a mãe depois de amanhã", "ligar para a mãe", "2026-12-30", ""},
		{"academia na segunda", "academia", "2027-01-04", ""},
		{"imposto 30 de abril", "imposto", "2027-04-30", ""},
		{"revisão em 2 semanas", "revisão", "2027-01-11", ""},
		{"almoço meio-dia", "almoço", "", "12:00"},
		{"tirar a segunda via do documento", "tirar a segunda via do documento", "", ""},
		{"comprar 2 pães", "comprar 2 pães", "", ""},
		{"trocar as 3 lâmpadas", "trocar as 3 lâmpadas", "", ""},
		{"planejar a semana que vem", "planejar", "2027-01-04", ""},
		{"entregar 31/02", "entregar 31/02", "", ""},
	}
	for _, test := range cases {
		found := Extract(test.text, now)
		day := ""
		if found.Day != nil {
			day = found.Day.String()
		}
		if found.Rest != test.rest || day != test.day || found.Time != test.time {
			t.Errorf("%q: got %q %q %q", test.text, found.Rest, day, found.Time)
		}
	}
}

func TestParseDay(t *testing.T) {
	for text, expected := range map[string]string{
		"amanhã": "2026-12-29", "a sexta": "2027-01-01", "sexta-feira que vem": "2027-01-01", "tudo": "", "amanhã cedo": "", "pra sábado": "2027-01-02",
	} {
		day, known := ParseDay(text, now)
		if known != (expected != "") || known && day.String() != expected {
			t.Errorf("%q: got %v %v", text, day, known)
		}
	}
}

func TestDescribe(t *testing.T) {
	today := DayOf(now)
	for iso, expected := range map[string]string{
		"2026-12-28": "hoje", "2026-12-29": "amanhã", "2026-12-27": "ontem", "2027-01-01": "sexta-feira",
		"2026-12-10": "10 de dezembro", "2027-01-20": "20 de janeiro de 2027",
	} {
		day, _ := ParseISO(iso)
		if text := day.Describe(today); text != expected {
			t.Errorf("%s: got %q", iso, text)
		}
	}
	if text := Moment(now.Add(-20*time.Hour), now); text != "ontem às 19:00" {
		t.Errorf("got %q", text)
	}
	if text := Hour(now.Add(-time.Hour).UTC(), now); text != "14:00" {
		t.Errorf("got %q", text)
	}
	if text := Hour(now.Add(-20*time.Hour), now); text != "19:00 de ontem" {
		t.Errorf("got %q", text)
	}
}
