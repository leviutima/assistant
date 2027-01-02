package conversation

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"assistant/internal/actions"
	"assistant/internal/ids"
	"assistant/internal/phrases"
	"assistant/internal/speech"
)

type Engine struct {
	store    Store
	services Services
	notices  Notices
	voice    *speech.Voice
	location *time.Location
	now      func() time.Time
	logger   *slog.Logger
	mutex    sync.Mutex
}

func NewEngine(store Store, services Services, notices Notices, voice *speech.Voice, location *time.Location, now func() time.Time, logger *slog.Logger) *Engine {
	return &Engine{store: store, services: services, notices: notices, voice: voice, location: location, now: now, logger: logger}
}

type turn struct {
	*Engine
	know     *knowledge
	now      time.Time
	replyTo  *string
	reason   string
	service  string
	previous []Message
	messages []Message
}

func (e *Engine) Say(ctx context.Context, id, text string) (Reply, error) {
	e.mutex.Lock()
	defer e.mutex.Unlock()
	text = strings.Join(strings.Fields(speech.Normalize(text)), " ")
	t, err := e.begin(ctx)
	if err != nil {
		return Reply{}, err
	}
	saved, err := e.store.AddMessage(ctx, Message{ID: id, At: t.now, Author: Owner, Text: text})
	if errors.Is(err, ErrRepeated) {
		messages, err := e.store.Replies(ctx, id)
		if err != nil {
			return Reply{}, err
		}
		if len(messages) == 1 {
			t.replyTo = &id
			if err := t.say(ctx, "resposta_perdida", nil, Card{}); err != nil {
				return Reply{}, err
			}
			messages = append(messages, t.messages...)
		}
		return e.reply(ctx, messages, t.now)
	}
	if err != nil {
		return Reply{}, err
	}
	t.replyTo = &saved.ID
	t.messages = append(t.messages, saved)
	if err := t.hear(ctx, text); err != nil {
		return Reply{}, err
	}
	return e.reply(ctx, t.messages, t.now)
}

func (e *Engine) Confirm(ctx context.Context, id string) (Reply, error) {
	return e.answer(ctx, func(ctx context.Context, t *turn) error {
		pending, err := e.store.TakePending(ctx, id, t.now)
		if err != nil {
			return err
		}
		if pending == nil || pending.Kind != pendingConfirm {
			return t.say(ctx, "confirmacao_vencida", nil, Card{})
		}
		return t.perform(ctx, pending.Order, true)
	})
}

func (e *Engine) Choose(ctx context.Context, id, option string) (Reply, error) {
	return e.answer(ctx, func(ctx context.Context, t *turn) error {
		pending, err := e.store.TakePending(ctx, id, t.now)
		if err != nil {
			return err
		}
		if pending != nil && pending.Kind == pendingChoose {
			for _, candidate := range pending.Options {
				if candidate.ID == option {
					return t.chosen(ctx, candidate)
				}
			}
		}
		return t.say(ctx, "confirmacao_vencida", nil, Card{})
	})
}

func (e *Engine) Dismiss(ctx context.Context, id string) (Reply, error) {
	return e.answer(ctx, func(ctx context.Context, t *turn) error {
		if _, err := e.store.TakePending(ctx, id, t.now); err != nil {
			return err
		}
		return t.say(ctx, "recusa_aceita", nil, Card{})
	})
}

func (e *Engine) Undo(ctx context.Context, id string) (Reply, error) {
	return e.answer(ctx, func(ctx context.Context, t *turn) error { return t.undo(ctx, id) })
}

func (e *Engine) History(ctx context.Context, before int64, limit int) (Reply, error) {
	messages, err := e.store.Messages(ctx, before, limit)
	if err != nil {
		return Reply{}, err
	}
	return e.reply(ctx, messages, e.now())
}

func (e *Engine) Erase(ctx context.Context) error {
	e.mutex.Lock()
	defer e.mutex.Unlock()
	return e.store.DeleteMessages(ctx)
}

func (e *Engine) Learned(ctx context.Context) ([]LearnedPhrase, error) {
	learned, err := e.store.Learned(ctx)
	if err != nil {
		return nil, err
	}
	levels, err := e.notices.Levels(ctx)
	if err != nil {
		return nil, err
	}
	for _, level := range levels {
		learned = append(learned, LearnedPhrase{ID: level.ID, Phrase: level.Text, Request: requestNormal, LearnedAt: level.AcceptedAt})
	}
	slices.SortStableFunc(learned, func(a, b LearnedPhrase) int { return b.LearnedAt.Compare(a.LearnedAt) })
	return learned, nil
}

func (e *Engine) Forget(ctx context.Context, id string) (bool, error) {
	if found, err := e.store.Forget(ctx, id); found || err != nil {
		return found, err
	}
	return e.notices.ForgetLevel(ctx, id)
}

func (e *Engine) answer(ctx context.Context, work func(context.Context, *turn) error) (Reply, error) {
	e.mutex.Lock()
	defer e.mutex.Unlock()
	t, err := e.begin(ctx)
	if err != nil {
		return Reply{}, err
	}
	if err := work(ctx, t); err != nil {
		return Reply{}, err
	}
	return e.reply(ctx, t.messages, t.now)
}

func (e *Engine) begin(ctx context.Context) (*turn, error) {
	now := e.now().In(e.location)
	know, err := e.learnFrom(ctx, now)
	if err != nil {
		return nil, err
	}
	previous, err := e.store.LastAnswers(ctx, recentAnswers)
	if err != nil {
		return nil, err
	}
	return &turn{Engine: e, know: know, now: now, previous: previous}, nil
}

func (e *Engine) reply(ctx context.Context, messages []Message, now time.Time) (Reply, error) {
	undo, err := e.store.Undoable(ctx, now.Add(-undoLife))
	if err != nil {
		return Reply{}, err
	}
	pending, err := e.store.Pending(ctx, now)
	if err != nil {
		return Reply{}, err
	}
	reply := Reply{Messages: messages, State: State{Undo: undo}}
	if pending != nil {
		reply.State.Pending = &pending.ID
	}
	return reply, nil
}

func (t *turn) wording(situation string, values map[string]string) string {
	previous := make([]string, len(t.previous))
	for index, message := range t.previous {
		previous[index] = message.Text
	}
	text, found := t.voice.Say(situation, t.readable(values), previous, t.know.answers[situation]...)
	if !found {
		t.logger.Warn("no answer for this situation", "situation", situation)
		return "Recebi uma resposta que ainda não sei explicar."
	}
	return text
}

func (t *turn) say(ctx context.Context, situation string, values map[string]string, card Card) error {
	card.Service = t.service
	message, err := t.store.AddMessage(ctx, Message{
		ID: ids.New(), ReplyTo: t.replyTo, At: t.now, Author: Assistant, Text: t.wording(situation, values), Situation: situation, Reason: t.reason, Card: card,
	})
	if err != nil {
		return err
	}
	t.messages = append(t.messages, message)
	t.previous = append([]Message{message}, t.previous...)
	return nil
}

func (t *turn) hear(ctx context.Context, text string) error {
	pending, err := t.store.Pending(ctx, t.now)
	if err != nil {
		return err
	}
	text = withoutName(text, t.voice)
	parts := t.know.understand(text)
	if pending != nil {
		handled, err := t.followUp(ctx, *pending, parts, text)
		if handled || err != nil {
			return err
		}
	}
	if pending == nil && greetsWithAQuestion(parts, text) {
		return t.say(ctx, "saudacao", nil, Card{})
	}
	for index, matches := range parts {
		if index > 0 {
			waiting, err := t.store.Pending(ctx, t.now)
			if err != nil || waiting != nil {
				return err
			}
		}
		if err := t.follow(ctx, matches, text); err != nil {
			return err
		}
	}
	return nil
}

func (t *turn) followUp(ctx context.Context, pending Pending, parts [][]phrases.Match, text string) (bool, error) {
	matches := parts[0]
	clear := phrases.Clear(matches) && !matches[0].Guess
	request := ""
	if clear {
		request = matches[0].Request
	}
	if request == requestRefuse || request == requestStop {
		if err := t.store.DropPending(ctx); err != nil {
			return true, err
		}
		return true, t.say(ctx, "recusa_aceita", nil, Card{})
	}
	switch pending.Kind {
	case pendingConfirm:
		if request == requestApprove {
			return true, t.say(ctx, "toque_para_confirmar", nil, Card{Confirmation: t.confirmation(pending)})
		}
	case pendingChoose:
		if option := pickOption(pending, matches, text); option != nil {
			if err := t.store.DropPending(ctx); err != nil {
				return true, err
			}
			return true, t.chosen(ctx, *option)
		}
	case pendingFill:
		if clear && matches[0].Score >= partCertain {
			return false, nil
		}
		skill := t.know.skills[pending.Order.Request].skill
		if parameter, declared := skill.Parameter(pending.Missing); declared {
			order := pending.Order
			t.know.fill(&order, skill, parameter.Name, text, t.now)
			if order.Values[parameter.Name] != "" {
				if err := t.store.DropPending(ctx); err != nil {
					return true, err
				}
				return true, t.carryOut(ctx, order)
			}
		}
	}
	return false, nil
}

func pickOption(pending Pending, matches []phrases.Match, text string) *PendingOption {
	if phrases.Clear(matches) && matches[0].Request == requestChoose {
		position := ordinals[speech.Fold(matches[0].Slots["opcao"])]
		if position >= 1 && position <= len(pending.Options) {
			return &pending.Options[position-1]
		}
	}
	said := speech.Simplify(text, nil)
	var found *PendingOption
	for index, option := range pending.Options {
		label := speech.Simplify(option.Label, nil)
		if label == said {
			return &pending.Options[index]
		}
		if len(said) >= 4 && strings.Contains(" "+label+" ", " "+said+" ") {
			if found != nil {
				return nil
			}
			found = &pending.Options[index]
		}
	}
	return found
}

func (t *turn) follow(ctx context.Context, matches []phrases.Match, text string) error {
	if !t.know.clear(matches) {
		return t.askMeaning(ctx, matches, text)
	}
	if err := t.store.DropPending(ctx); err != nil {
		return err
	}
	if t.know.talks(matches[0].Request) {
		return t.converse(ctx, matches[0])
	}
	order := t.know.orderFor(matches[0], text, t.now)
	if len(matches) > 1 && len(matches[1].Slots) > 0 && !t.know.talks(matches[1].Request) {
		other := t.know.orderFor(matches[1], text, t.now)
		return t.carryOut(ctx, order, other)
	}
	return t.carryOut(ctx, order)
}

func (t *turn) askMeaning(ctx context.Context, matches []phrases.Match, text string) error {
	pending := Pending{ID: ids.New(), Kind: pendingChoose, ExpiresAt: t.now.Add(questionLife)}
	for _, match := range matches {
		label, listed := t.know.label(match)
		if listed && len(pending.Options) < 3 {
			order := t.know.orderFor(match, text, t.now)
			pending.Options = append(pending.Options, PendingOption{Option: Option{ID: ids.New(), Label: label}, Order: &order})
		}
	}
	if len(pending.Options) > 0 {
		pending.Options = append(pending.Options, PendingOption{Option: Option{ID: ids.New(), Label: "Nenhuma dessas"}})
		return t.ask(ctx, pending, "nao_entendi_pedido", nil)
	}
	if len(t.previous) > 0 && t.previous[0].Situation == "nao_entendi_nada" {
		return t.say(ctx, "nao_entendi_de_novo", nil, Card{Items: t.know.abilities()})
	}
	return t.say(ctx, "nao_entendi_nada", nil, Card{})
}

func (t *turn) ask(ctx context.Context, pending Pending, situation string, values map[string]string) error {
	if err := t.store.SetPending(ctx, pending); err != nil {
		return err
	}
	question := &Question{ID: pending.ID, ExpiresAt: pending.ExpiresAt}
	for _, option := range pending.Options {
		question.Options = append(question.Options, option.Option)
	}
	return t.say(ctx, situation, values, Card{Question: question})
}

func (t *turn) chosen(ctx context.Context, option PendingOption) error {
	if option.Order == nil {
		return t.say(ctx, "nao_entendi_nada", nil, Card{})
	}
	order := *option.Order
	if order.Phrase != "" {
		learned := LearnedPhrase{ID: ids.New(), Phrase: speech.Simplify(order.Phrase, t.voice.Abbreviations), Request: order.Request, LearnedAt: t.now}
		if err := t.store.Learn(ctx, learned); err != nil {
			return err
		}
		if err := t.say(ctx, "aprendi_frase", map[string]string{"frase": order.Said}, Card{}); err != nil {
			return err
		}
	}
	if t.know.talks(order.Request) {
		return t.converse(ctx, phrases.Match{Request: order.Request, Slots: order.Values})
	}
	return t.carryOut(ctx, order)
}

func (t *turn) carryOut(ctx context.Context, order Order, others ...Order) error {
	found, reachable := t.know.skills[order.Request]
	if !reachable {
		return t.say(ctx, "fora_do_assunto", nil, Card{})
	}
	for _, parameter := range found.skill.Parameters {
		if parameter.Required && order.Values[parameter.Name] == "" {
			pending := Pending{ID: ids.New(), Kind: pendingFill, Order: order, Missing: parameter.Name, ExpiresAt: t.now.Add(questionLife)}
			if err := t.store.SetPending(ctx, pending); err != nil {
				return err
			}
			return t.say(ctx, "falta_informacao", map[string]string{"campo": parameter.Title}, Card{})
		}
	}
	if found.skill.NeedsConfirmation() {
		return t.askConfirmation(ctx, order, nil)
	}
	return t.perform(ctx, order, false, others...)
}

func (t *turn) askConfirmation(ctx context.Context, order Order, result *actions.Result) error {
	pending := Pending{ID: ids.New(), Kind: pendingConfirm, Order: order, ExpiresAt: t.now.Add(confirmationLife)}
	if err := t.store.SetPending(ctx, pending); err != nil {
		return err
	}
	card := Card{Confirmation: t.confirmation(pending)}
	skill := t.know.skills[order.Request].skill
	t.service = order.Service
	if result != nil {
		card.Items = result.Items
		return t.say(ctx, result.Situation, result.Values, card)
	}
	if skill.Asks != "" {
		return t.say(ctx, skill.Asks, order.Values, card)
	}
	return t.say(ctx, "confirmar_acao", map[string]string{"acao": lower(skill.Title)}, card)
}

func (t *turn) confirmation(pending Pending) *Confirmation {
	return &Confirmation{ID: pending.ID, Title: t.know.skills[pending.Order.Request].skill.Title, ExpiresAt: pending.ExpiresAt}
}

func (t *turn) perform(ctx context.Context, order Order, confirmed bool, others ...Order) error {
	found, reachable := t.know.skills[order.Request]
	if !reachable || found.service != order.Service || found.skill.Name != order.Skill {
		return t.say(ctx, "servico_fora", map[string]string{"servico": t.know.titles[order.Service]}, Card{})
	}
	t.service = found.service
	t.reason = `você disse "` + order.Said + `", e para mim isso é "` + lower(found.skill.Title) + `"`
	call := actions.Call{
		RequestID: ids.New(), Values: order.Values, Confirmed: confirmed,
		Today: t.now.Format(time.DateOnly), TimeZone: t.location.String(),
	}
	result, err := t.services.Run(ctx, found.service, found.skill.Name, call)
	if err != nil {
		return t.failed(ctx, found, order, call, err)
	}
	if result.NotFound && len(others) > 0 && !t.know.skills[others[0].Request].skill.NeedsConfirmation() {
		return t.perform(ctx, others[0], false, others[1:]...)
	}
	if result.Confirm {
		if confirmed {
			return t.failed(ctx, found, order, call, actions.ErrRefused)
		}
		return t.askConfirmation(ctx, order, &result)
	}
	if len(result.Choices) > 0 {
		pending := Pending{ID: ids.New(), Kind: pendingChoose, ExpiresAt: t.now.Add(questionLife)}
		for _, choice := range result.Choices {
			next := order
			next.Phrase = ""
			next.Values = map[string]string{}
			for name, value := range order.Values {
				next.Values[name] = value
			}
			for name, value := range choice.Values {
				next.Values[name] = value
			}
			pending.Options = append(pending.Options, PendingOption{Option: Option{ID: ids.New(), Label: choice.Label}, Order: &next})
		}
		return t.ask(ctx, pending, result.Situation, result.Values)
	}
	card := Card{Items: result.Items}
	if result.Undo {
		card.Undo = call.RequestID
	}
	if found.skill.Risk != "read" {
		if err := t.record(ctx, found, order, call, result.Situation, result.Undo); err != nil {
			return err
		}
	}
	return t.say(ctx, result.Situation, result.Values, card)
}

func (t *turn) failed(ctx context.Context, found known, order Order, call actions.Call, cause error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	t.logger.Warn("the service did not do it", "service", found.service, "skill", found.skill.Name, "error", cause)
	situation := "servico_fora"
	if errors.Is(cause, actions.ErrUncertain) && found.skill.Risk != "read" {
		situation = "sem_certeza"
	}
	if found.skill.Risk != "read" {
		if err := t.record(ctx, found, order, call, situation, false); err != nil {
			return err
		}
	}
	return t.say(ctx, situation, map[string]string{"servico": found.title}, Card{})
}

func (t *turn) record(ctx context.Context, found known, order Order, call actions.Call, outcome string, undo bool) error {
	return t.store.RecordAction(ctx, Action{
		ID: call.RequestID, At: t.now, Service: found.service, Skill: found.skill.Name, Values: order.Values, Outcome: outcome, CanUndo: undo,
	})
}

func (t *turn) undo(ctx context.Context, id string) error {
	action, err := t.store.Action(ctx, id)
	if err != nil {
		return err
	}
	if action == nil || !action.CanUndo || action.UndoneAt != nil || t.now.Sub(action.At) > undoLife {
		return t.say(ctx, "nada_para_desfazer", nil, Card{})
	}
	result, err := t.services.Undo(ctx, action.Service, id)
	if err != nil {
		t.logger.Warn("could not undo", "service", action.Service, "skill", action.Skill, "error", err)
		return t.say(ctx, "servico_fora", map[string]string{"servico": t.know.titles[action.Service]}, Card{})
	}
	if err := t.store.MarkUndone(ctx, id, t.now); err != nil {
		return err
	}
	return t.say(ctx, result.Situation, result.Values, Card{})
}
