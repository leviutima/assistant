package conversation

import (
	"context"
	"errors"

	"assistant/internal/actions"
	"assistant/internal/notices"
)

func (e *Engine) Announce(ctx context.Context, announcement notices.Announcement) (string, error) {
	e.mutex.Lock()
	defer e.mutex.Unlock()
	t, err := e.begin(ctx)
	if err != nil {
		return "", err
	}
	text := t.wording(announcement.Situation, announcement.Values)
	_, err = e.store.AddMessage(ctx, Message{
		ID: announcement.ID, At: t.now, Author: Assistant, Text: text, Situation: announcement.Situation,
		Reason: announcement.Reason, Card: Card{Service: announcement.Service},
	})
	if err != nil && !errors.Is(err, ErrRepeated) {
		return "", err
	}
	return text, nil
}

func (t *turn) recentNotices(ctx context.Context) error {
	found, err := t.notices.Recent(ctx)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return t.say(ctx, "nenhum_aviso", nil, Card{})
	}
	return t.say(ctx, "avisos_recentes", nil, Card{Items: told(found)})
}

func (t *turn) acceptNotice(ctx context.Context) error {
	accepted, err := t.notices.Accept(ctx)
	if err != nil {
		return err
	}
	switch {
	case !accepted.Found:
		return t.say(ctx, "nenhum_aviso", nil, Card{})
	case accepted.Refused:
		return t.say(ctx, "aviso_mantido", nil, Card{})
	case accepted.Values["aplicacao"] != "":
		return t.say(ctx, "aplicacao_ignorada", accepted.Values, Card{})
	}
	return t.say(ctx, "normal_aceito", accepted.Values, Card{})
}

func told(found []notices.Told) []actions.Item {
	items := make([]actions.Item, len(found))
	for index, item := range found {
		items[index] = actions.Item{Title: item.Title, Detail: item.Detail, Done: item.Over}
	}
	return items
}
