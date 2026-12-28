package conversation

import (
	"context"
	"fmt"
	"strings"
	"time"

	"assistant/internal/actions"
	"assistant/internal/phrases"
	"assistant/internal/when"
)

const eventsShown = 3

func greetsWithAQuestion(parts [][]phrases.Match, text string) bool {
	return len(parts) == 1 && phrases.Clear(parts[0]) && parts[0][0].Request == requestApprove &&
		strings.HasSuffix(strings.TrimSpace(text), "?")
}

func (t *turn) aboutTheOwner(ctx context.Context) error {
	totals, err := t.store.EventTotals(ctx)
	if err != nil {
		return err
	}
	learned, err := t.store.Learned(ctx)
	if err != nil {
		return err
	}
	var items []actions.Item
	var since time.Time
	details := map[string][]string{}
	var order []string
	for _, total := range totals {
		if since.IsZero() || total.First.Before(since) {
			since = total.First
		}
		if details[total.Service] == nil {
			order = append(order, total.Service)
		}
		if title := t.know.events[total.Service+" "+total.Type]; title != "" && len(details[total.Service]) < eventsShown {
			details[total.Service] = append(details[total.Service], fmt.Sprintf("%s: %d", title, total.Total))
		}
	}
	for _, service := range order {
		items = append(items, actions.Item{Title: t.know.titles[service], Detail: strings.Join(details[service], ", ")})
	}
	if len(learned) > 0 {
		items = append(items, actions.Item{Title: "Seu jeito de falar", Detail: fmt.Sprintf("frases que você me ensinou: %d", len(learned))})
	}
	if since.IsZero() {
		return t.say(ctx, "nada_de_voce", nil, Card{Items: items})
	}
	return t.say(ctx, "o_que_sei_de_voce", map[string]string{"desde": when.DayOf(since.In(t.now.Location())).String()}, Card{Items: items})
}
