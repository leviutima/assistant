package conversation_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"assistant/internal/actions"
	"assistant/internal/conversation"
	"assistant/internal/events"
	"assistant/internal/ids"
	"assistant/internal/notices"
	"assistant/internal/postgres"
	"assistant/internal/postgres/postgrestest"
	"assistant/internal/services"
	"assistant/internal/speech"
)

var home = services.Registration{
	Title:  "Casa",
	Events: []services.EventType{{Type: "sign_in", Title: "Entrada"}, {Type: "sign_in_failed", Title: "Entrada recusada"}},
	Skills: []services.Skill{
		{Name: "day.show", Title: "Ver o dia", Request: "resumo_do_dia", Risk: "read", Phrases: []string{"como está meu dia", "o que tenho para hoje"}},
		{
			Name: "task.create", Title: "Criar tarefa", Request: "criar_tarefa", Risk: "undo",
			Phrases: []string{"cria uma tarefa para {titulo}", "criar tarefa {titulo}", "cria uma tarefa", "anota {titulo}"},
			Parameters: []services.Parameter{
				{Name: "titulo", Title: "o nome da tarefa", Kind: "text", Required: true},
				{Name: "dia", Title: "o dia", Kind: "day"}, {Name: "horario", Title: "o horário", Kind: "time"},
			},
		},
		{
			Name: "task.complete", Title: "Concluir tarefa", Request: "concluir_tarefa", Risk: "undo",
			Phrases:    []string{"já fiz {titulo}", "terminei {titulo}"},
			Parameters: []services.Parameter{{Name: "titulo", Title: "a tarefa", Kind: "text", Required: true}},
		},
		{
			Name: "habit.check", Title: "Marcar hábito", Request: "marcar_habito", Risk: "undo",
			Phrases:    []string{"fiz {habito} hoje", "marca o hábito {habito}"},
			Parameters: []services.Parameter{{Name: "habito", Title: "o hábito", Kind: "text", Required: true}},
		},
		{
			Name: "task.postpone", Title: "Adiar tarefas", Request: "adiar_tarefas", Risk: "undo",
			Phrases:    []string{"joga o que sobrou para {dia}", "adia tudo para {dia}"},
			Parameters: []services.Parameter{{Name: "dia", Title: "o dia", Kind: "day", Required: true}},
		},
		{Name: "computer.off", Title: "Desligar o computador", Request: "desligar_computador", Risk: "confirm", Asks: "confirmar_desligar", Phrases: []string{"desliga o computador"}},
		{Name: "door.open", Title: "Abrir a porta", Request: "abrir_porta", Phrases: []string{"abre a porta"}},
	},
	Answers: map[string][]string{
		"tarefa_criada":      {`Anotei "{titulo}" para {dia}.`, `Pronto: "{titulo}", {dia}.`},
		"tarefa_anotada":     {`Anotei "{titulo}".`},
		"tarefas_adiadas":    {"Passei {quantidade} para {dia}."},
		"dia_livre":          {"Hoje está livre."},
		"nao_encontrada":     {`Não achei "{titulo}".`},
		"habito_marcado":     {`"{habito}" feito.`},
		"varias_parecidas":   {"Qual delas?"},
		"tarefa_concluida":   {`"{titulo}" está feita.`},
		"confirmar_desligar": {"Posso desligar o computador?"},
		"desligando":         {"Certo, desligando."},
		"ligado_desde":       {"Ligado desde {hora}."},
	},
}

type fakeServices struct {
	calls   []string
	last    actions.Call
	undone  []string
	answers map[string]func(actions.Call) (actions.Result, error)
}

func (f *fakeServices) Reaches(service string) bool { return service == "casa" }

func (f *fakeServices) Run(_ context.Context, _, skill string, call actions.Call) (actions.Result, error) {
	f.calls = append(f.calls, skill)
	f.last = call
	if answer, found := f.answers[skill]; found {
		return answer(call)
	}
	return actions.Result{Situation: "dia_livre"}, nil
}

func (f *fakeServices) Undo(_ context.Context, _, id string) (actions.Result, error) {
	f.undone = append(f.undone, id)
	return actions.Result{Situation: "desfeito"}, nil
}

type world struct {
	t        *testing.T
	engine   *conversation.Engine
	services *fakeServices
	history  *postgres.History
	pool     *pgxpool.Pool
	now      time.Time
	watcher  *notices.Watcher
}

const topics = `## Entender

### saber_portao
- o que é o portão
- para que serve o portão

## Responder

### saber_portao
- É a entrada da casa.
`

func newWorld(t *testing.T) *world {
	return newWorldThatKnows(t, speech.Guide{})
}

func newWorldThatKnows(t *testing.T, guide speech.Guide) *world {
	pool := postgrestest.Open(t)
	w := &world{t: t, services: &fakeServices{}, history: postgres.NewHistory(pool), pool: pool, now: time.Date(2026, 12, 28, 18, 0, 0, 0, time.UTC)}
	w.services.answers = map[string]func(actions.Call) (actions.Result, error){
		"task.create": func(call actions.Call) (actions.Result, error) {
			situation := "tarefa_criada"
			if call.Values["dia"] == "" {
				situation = "tarefa_anotada"
			}
			return actions.Result{Situation: situation, Values: call.Values, Undo: true}, nil
		},
		"task.postpone": func(call actions.Call) (actions.Result, error) {
			return actions.Result{Situation: "tarefas_adiadas", Values: map[string]string{"quantidade": "3 tarefas", "dia": call.Values["dia"]}, Undo: true}, nil
		},
		"habit.check": func(call actions.Call) (actions.Result, error) {
			return actions.Result{Situation: "habito_marcado", Values: call.Values}, nil
		},
		"computer.off": func(actions.Call) (actions.Result, error) { return actions.Result{Situation: "desligando"}, nil },
	}
	if err := home.Check(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"casa", "gatehouse"} {
		if err := w.history.Register(context.Background(), name, home, w.now); err != nil {
			t.Fatal(err)
		}
	}
	voice, err := speech.NewVoice(guide)
	if err != nil {
		t.Fatal(err)
	}
	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	clock, logger := func() time.Time { return w.now }, slog.New(slog.NewTextHandler(io.Discard, nil))
	w.watcher = notices.New(postgres.NewNotices(pool), nil, location, clock, logger)
	w.engine = conversation.NewEngine(postgres.NewConversation(pool), w.services, w.watcher, voice, location, clock, logger)
	return w
}

func (w *world) say(text string) conversation.Reply {
	w.t.Helper()
	w.now = w.now.Add(time.Second)
	reply, err := w.engine.Say(context.Background(), ids.New(), text)
	return w.checked(reply, err)
}

func (w *world) checked(reply conversation.Reply, err error) conversation.Reply {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
	return reply
}

func last(reply conversation.Reply) conversation.Message {
	return reply.Messages[len(reply.Messages)-1]
}

func (w *world) expect(reply conversation.Reply, text string) {
	w.t.Helper()
	if got := last(reply).Text; got != text {
		w.t.Fatalf("got %q, want %q", got, text)
	}
}

func (w *world) called(names ...string) {
	w.t.Helper()
	if got := strings.Join(w.services.calls, " "); got != strings.Join(names, " ") {
		w.t.Fatalf("called %q, want %q", got, names)
	}
}

func TestReadsTheDayAndTheTimeInsideTheTitle(t *testing.T) {
	w := newWorld(t)
	reply := w.say("cria uma tarefa pra comprar pão amanhã às 9h")
	w.expect(reply, `Anotei "Comprar pão" para amanhã.`)
	if values := w.services.last.Values; values["dia"] != "2026-12-29" || values["horario"] != "09:00" {
		t.Fatalf("got %v", values)
	}
	if w.services.last.Today != "2026-12-28" || w.services.last.TimeZone != "America/Sao_Paulo" {
		t.Fatalf("got %+v", w.services.last)
	}
	w.expect(w.say("anota ligar para a Ana"), `Anotei "Ligar para a Ana".`)
}

func TestUndoesTheLastAction(t *testing.T) {
	w := newWorld(t)
	reply := w.say("anota comprar pão")
	undo := last(reply).Card.Undo
	if undo == "" || len(reply.State.Undo) != 1 {
		t.Fatalf("got %+v", reply)
	}
	if text := last(w.say("desfaz isso")).Text; !strings.Contains(text, "Voltou") && !strings.Contains(text, "voltou") {
		t.Fatalf("got %q", text)
	}
	if len(w.services.undone) != 1 || w.services.undone[0] != undo {
		t.Fatalf("got %v", w.services.undone)
	}
	w.expect(w.say("desfaz"), "Não tem nada para desfazer.")
	w.expect(w.checked(w.engine.Undo(context.Background(), undo)), "Não tem nada para desfazer.")
}

func TestARiskyActionNeedsTheTouch(t *testing.T) {
	w := newWorld(t)
	reply := w.say("desliga o computador")
	w.expect(reply, "Posso desligar o computador?")
	confirmation := last(reply).Card.Confirmation
	if last(reply).Card.Service != "casa" {
		t.Fatalf("got %+v", last(reply).Card)
	}
	for _, text := range []string{"sim", "pode", "confirmar"} {
		w.say(text)
	}
	w.called()
	w.expect(w.checked(w.engine.Confirm(context.Background(), confirmation.ID)), "Certo, desligando.")
	w.expect(w.checked(w.engine.Confirm(context.Background(), confirmation.ID)), "Esse pedido venceu. Se ainda quiser, me pede de novo.")
	w.called("computer.off")
}

func TestARiskyActionExpiresAndCanBeRefused(t *testing.T) {
	w := newWorld(t)
	confirmation := last(w.say("desliga o computador")).Card.Confirmation
	w.now = w.now.Add(2*time.Minute + time.Second)
	w.expect(w.checked(w.engine.Confirm(context.Background(), confirmation.ID)), "Esse pedido venceu. Se ainda quiser, me pede de novo.")

	confirmation = last(w.say("desliga o computador")).Card.Confirmation
	w.say("não")
	w.checked(w.engine.Confirm(context.Background(), confirmation.ID))

	first := last(w.say("desliga o computador")).Card.Confirmation
	w.say("como está meu dia")
	w.checked(w.engine.Confirm(context.Background(), first.ID))
	w.called("day.show")
}

func TestAnActionWithoutADeclaredRiskNeedsTheTouch(t *testing.T) {
	w := newWorld(t)
	w.expect(w.say("abre a porta"), "Confirma: abrir a porta?")
	w.called()
}

func TestTheServiceCanAskForConfirmation(t *testing.T) {
	w := newWorld(t)
	w.services.answers["task.postpone"] = func(call actions.Call) (actions.Result, error) {
		if !call.Confirmed {
			return actions.Result{Situation: "confirmar_varias", Confirm: true, Values: map[string]string{"quantidade": "8 tarefas"}}, nil
		}
		return actions.Result{Situation: "tarefas_adiadas", Values: map[string]string{"quantidade": "8 tarefas", "dia": call.Values["dia"]}, Undo: true}, nil
	}
	reply := w.say("adia tudo para sexta")
	w.expect(reply, "Isso muda 8 tarefas de uma vez. Confirma?")
	w.expect(w.checked(w.engine.Confirm(context.Background(), last(reply).Card.Confirmation.ID)), "Passei 8 tarefas para sexta-feira.")
}

func TestLearnsThePhraseThatWasExplained(t *testing.T) {
	w := newWorld(t)
	reply := w.say("joga tudo pra amanhã")
	question := last(reply).Card.Question
	if question == nil || question.Options[0].Label != "Adiar tarefas: amanhã" {
		t.Fatalf("got %+v", last(reply))
	}
	reply = w.checked(w.engine.Choose(context.Background(), question.ID, question.Options[0].ID))
	w.expect(reply, "Passei 3 tarefas para amanhã.")
	if !strings.HasPrefix(reply.Messages[0].Text, "Aprendi.") {
		t.Fatalf("got %q", reply.Messages[0].Text)
	}
	w.expect(w.say("joga tudo pra sexta"), "Passei 3 tarefas para sexta-feira.")
	w.say("esquece isso")
	if last(w.say("joga tudo pra sexta")).Card.Question == nil {
		t.Fatal("the phrase was not forgotten")
	}
}

func TestAnswersAQuestionWithWords(t *testing.T) {
	w := newWorld(t)
	w.services.answers["task.complete"] = func(call actions.Call) (actions.Result, error) {
		if call.Values["id"] == "" {
			return actions.Result{Situation: "varias_parecidas", Choices: []actions.Choice{
				{Label: "Pagar a luz", Values: map[string]string{"id": "1", "titulo": "Pagar a luz"}},
				{Label: "Pagar a água", Values: map[string]string{"id": "2", "titulo": "Pagar a água"}},
			}}, nil
		}
		return actions.Result{Situation: "tarefa_concluida", Values: call.Values, Undo: true}, nil
	}
	for text, title := range map[string]string{"a segunda": "Pagar a água", "a luz": "Pagar a luz", "opção 1": "Pagar a luz"} {
		w.expect(w.say("já fiz pagar"), "Qual delas?")
		w.expect(w.say(text), `"`+title+`" está feita.`)
	}
}

func TestAsksForWhatIsMissing(t *testing.T) {
	w := newWorld(t)
	w.expect(w.say("cria uma tarefa"), "Qual é o nome da tarefa?")
	w.expect(w.say("levar o carro na oficina sexta"), `Anotei "Levar o carro na oficina" para sexta-feira.`)
	w.say("cria uma tarefa")
	w.expect(w.say("como está meu dia"), "Hoje está livre.")
}

func TestTriesTheOtherMeaningWhenNothingWasFound(t *testing.T) {
	w := newWorld(t)
	w.services.answers["task.complete"] = func(call actions.Call) (actions.Result, error) {
		return actions.Result{Situation: "nao_encontrada", NotFound: true, Values: call.Values}, nil
	}
	w.expect(w.say("terminei o relatório"), `Não achei "O relatório".`)
}

func TestDoesTwoThingsInOnePhrase(t *testing.T) {
	w := newWorld(t)
	reply := w.say("joga o que sobrou para amanhã e desliga o computador")
	w.called("task.postpone")
	w.expect(reply, "Posso desligar o computador?")
	w.expect(w.say("anota comprar pão e leite"), `Anotei "Comprar pão e leite".`)
}

func TestTellsWhenTheServiceIsAway(t *testing.T) {
	w := newWorld(t)
	failure := actions.ErrUnavailable
	w.services.answers["task.create"] = func(actions.Call) (actions.Result, error) { return actions.Result{}, failure }
	w.expect(w.say("anota comprar pão"), "O Casa não respondeu, então não consegui fazer isso.")
	failure = actions.ErrUncertain
	reply := w.say("anota comprar pão")
	w.expect(reply, "Pedi, mas não recebi a resposta do Casa. Confira antes de pedir de novo.")
	if len(reply.State.Undo) != 0 {
		t.Fatal("an action that failed cannot be undone")
	}
}

func TestAdmitsWhatItDoesNotKnow(t *testing.T) {
	w := newWorld(t)
	for _, text := range []string{"qual a capital da França", "quem ganhou o jogo ontem"} {
		if situation := last(w.say(text)).Text; strings.Contains(situation, "Pronto") {
			t.Fatalf("got %q", situation)
		}
	}
	w.say("como está meu dia")
	w.services.calls = nil
	w.say("xyz abc")
	if items := last(w.say("xyz abc")).Card.Items; len(items) == 0 {
		t.Fatal("the second time it should show what it can do")
	}
	w.called()
}

func TestTheSameMessageIsHandledOnce(t *testing.T) {
	w := newWorld(t)
	id := ids.New()
	first := w.checked(w.engine.Say(context.Background(), id, "anota comprar pão"))
	second := w.checked(w.engine.Say(context.Background(), id, "anota comprar pão"))
	w.called("task.create")
	if len(second.Messages) != 2 || last(first).ID != last(second).ID {
		t.Fatalf("got %+v", second)
	}
}

func TestExplainsAndRemembers(t *testing.T) {
	w := newWorld(t)
	w.say("como tá meu dia")
	w.expect(w.say("por quê"), `Porque você disse "como tá meu dia", e para mim isso é "ver o dia".`)
	w.expect(w.say("onde paramos?"), `A última coisa que você pediu foi "como tá meu dia".`)
}

func TestShowsMomentsInTheTimeOfTheOwner(t *testing.T) {
	w := newWorld(t)
	w.services.answers["day.show"] = func(actions.Call) (actions.Result, error) {
		return actions.Result{Situation: "ligado_desde", Values: map[string]string{"hora": "2026-12-28T12:30:00Z"}}, nil
	}
	w.expect(w.say("como está meu dia"), "Ligado desde 09:30.")
}

func TestErasesTheConversation(t *testing.T) {
	w := newWorld(t)
	w.say("oi")
	if reply := w.checked(w.engine.History(context.Background(), 0, 50)); len(reply.Messages) != 2 {
		t.Fatalf("got %+v", reply)
	}
	if err := w.engine.Erase(context.Background()); err != nil {
		t.Fatal(err)
	}
	if reply := w.checked(w.engine.History(context.Background(), 0, 50)); len(reply.Messages) != 0 {
		t.Fatalf("got %+v", reply)
	}
}

func TestSaysSoWhenTheAnswerWasLost(t *testing.T) {
	w := newWorld(t)
	id := ids.New()
	store := postgres.NewConversation(w.pool)
	if _, err := store.AddMessage(context.Background(), conversation.Message{ID: id, At: w.now, Author: conversation.Owner, Text: "anota comprar pão"}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		reply := w.checked(w.engine.Say(context.Background(), id, "anota comprar pão"))
		if len(reply.Messages) != 2 || !strings.Contains(last(reply).Text, "Confira antes") {
			t.Fatalf("got %+v", reply)
		}
	}
	w.called()
}

func TestAnswersToItsName(t *testing.T) {
	w := newWorld(t)
	w.say("Argos, como está meu dia?")
	w.called("day.show")
	if said := last(w.say("qual é o seu nome?")).Text; !strings.Contains(said, "Argos") {
		t.Fatalf("got %q", said)
	}
	if reply := w.say("Argos"); last(reply).Situation != "saudacao" {
		t.Fatalf("got %+v", last(reply))
	}
}

func TestGreetsBack(t *testing.T) {
	w := newWorld(t)
	for _, text := range []string{"EAI", "eaí", "e ai", "iae", "eai argos", "EAI ARGOS!", "salve", "oie", "hey", "eai blz?", "eai mano", "e aí, tudo bem?", "tudo bem?", "blz?", "beleza?"} {
		if reply := last(w.say(text)); reply.Situation != "saudacao" {
			t.Errorf("%q: got %q", text, reply.Situation)
		}
	}
	w.called()
}

func TestTellsWhatItKnowsAboutTheOwner(t *testing.T) {
	w := newWorld(t)
	if reply := last(w.say("o que você sabe sobre mim?")); reply.Situation != "nada_de_voce" {
		t.Fatalf("got %+v", reply)
	}
	empty := json.RawMessage("{}")
	batch := []events.Event{
		{ID: ids.New(), Type: "sign_in", At: w.now.AddDate(0, 0, -10), Data: empty}, {ID: ids.New(), Type: "sign_in", At: w.now, Data: empty},
		{ID: ids.New(), Type: "sign_in_failed", At: w.now, Data: empty},
	}
	if _, err := w.history.SaveEvents(context.Background(), "gatehouse", batch, w.now); err != nil {
		t.Fatal(err)
	}
	reply := last(w.say("o que vc sabe de mim"))
	if reply.Situation != "o_que_sei_de_voce" || !strings.Contains(reply.Text, "desde 18 de dezembro") {
		t.Fatalf("got %+v", reply)
	}
	if len(reply.Card.Items) != 1 || reply.Card.Items[0].Detail != "Entrada: 2, Entrada recusada: 1" {
		t.Fatalf("got %+v", reply.Card.Items)
	}
}

func TestTalksAboutTheNotices(t *testing.T) {
	w := newWorld(t)
	for text, situation := range map[string]string{
		"teve algum aviso?": "nenhum_aviso", "isso é normal": "nenhum_aviso",
		"sobre o que você me avisa?": "avisos_que_dou", "me avisa quando chover": "ainda_nao_aviso",
	} {
		reply := last(w.say(text))
		if reply.Situation != situation {
			t.Errorf("%q: got %q", text, reply.Situation)
		}
		if situation != "nenhum_aviso" && len(reply.Card.Items) < 9 {
			t.Errorf("%q: got %d items", text, len(reply.Card.Items))
		}
	}
}

func TestAnswersAboutTheTopicsOfTheOwner(t *testing.T) {
	guide, err := speech.Parse(topics)
	if err != nil {
		t.Fatal(err)
	}
	w := newWorldThatKnows(t, guide)
	for _, text := range []string{"o que é o portão?", "pra que serve o portão", "me explica o que é o portão"} {
		w.expect(w.say(text), "É a entrada da casa.")
	}
	for _, text := range []string{"o que é fotossíntese?", "para que serve o limão"} {
		reply := last(w.say(text))
		if reply.Situation == "saber_portao" {
			t.Errorf("%q was answered with %q", text, reply.Text)
		}
		if question := reply.Card.Question; question != nil && strings.Contains(question.Options[0].Label, "portão") {
			t.Errorf("%q offered %q", text, question.Options[0].Label)
		}
	}
	w.called()
}

func TestAsksAboutTheTopicAndLearnsTheAnswer(t *testing.T) {
	guide, err := speech.Parse(topics)
	if err != nil {
		t.Fatal(err)
	}
	w := newWorldThatKnows(t, guide)
	said := "ontem a chuva forte derrubou metade do portão"
	question := last(w.say(said)).Card.Question
	if question == nil || question.Options[0].Label != "O que é o portão" {
		t.Fatalf("got %+v", question)
	}
	w.expect(w.checked(w.engine.Choose(context.Background(), question.ID, question.Options[0].ID)), "É a entrada da casa.")
	w.expect(w.say(said), "É a entrada da casa.")
	w.called()
}

func TestOnlyTellsWithoutBeingSure(t *testing.T) {
	w := newWorld(t)
	w.say("me fala como está meu dia mano, na moral")
	w.called("day.show")
	if reply := last(w.say("desliga logo esse computador velho")); reply.Card.Confirmation != nil {
		t.Errorf("a risky action needs a clear phrase, got %q", reply.Text)
	}
	if reply := last(w.say("quem é o presidente")); reply.Situation == "quem_eu_sou" {
		t.Errorf("got %q", reply.Text)
	}
}

func TestTellsTheTimeAndTheDay(t *testing.T) {
	w := newWorld(t)
	w.expect(w.say("que horas são?"), "No meu relógio, 15:00.")
	w.expect(w.say("que dia é hoje?"), "Hoje é segunda-feira, 28 de dezembro de 2026.")
}

func TestSaysWhatItCannotDoYet(t *testing.T) {
	w := newWorld(t)
	for text, situation := range map[string]string{
		"Reinicia o Gatehouse.": "ainda_nao_sei", "reinicia o life hub pra mim": "ainda_nao_sei", "quando o servidor foi ligado?": "ainda_nao_sei",
		"apaga a tarefa da oficina": "ainda_nao_sei", "até amanhã": "despedida",
	} {
		if got := last(w.say(text)).Situation; got != situation {
			t.Errorf("%q: got %q", text, got)
		}
	}
}
