package notices

import (
	"context"
	"strings"
	"time"

	"assistant/internal/ids"
)

const (
	recentDays  = 7 * 24 * time.Hour
	recentLimit = 10
)

type Told struct {
	Title  string
	Detail string
	Over   bool
}

type Level struct {
	ID         string
	Text       string
	AcceptedAt time.Time
}

type Acceptance struct {
	Found   bool
	Refused bool
	Values  map[string]string
}

type Reading struct {
	Service string
	Value   float64
	Text    string
	Known   bool
}

func (w *Watcher) Measured(ctx context.Context, measure string) (Reading, error) {
	samples, err := w.store.Samples(ctx, []string{measure}, w.now().Add(-freshness))
	if err != nil || len(samples) == 0 {
		return Reading{}, err
	}
	latest := samples[len(samples)-1]
	return Reading{Service: latest.Service, Value: latest.Value, Text: written(measure, latest.Value), Known: true}, nil
}

func (w *Watcher) Watches() []Told {
	var found []Told
	for _, rule := range append(append([]Rule{}, rules...), signInRule()) {
		found = append(found, Told{Title: rule.Title, Detail: rule.Watches})
	}
	return append(found, Told{Title: "Fora do costume", Detail: "Medida bem acima do normal do horário, depois de 14 dias aprendendo"})
}

func (w *Watcher) Recent(ctx context.Context) ([]Told, error) {
	now := w.now().In(w.location)
	notices, err := w.store.RecentNotices(ctx, now.Add(-recentDays), recentLimit)
	if err != nil {
		return nil, err
	}
	var found []Told
	for _, notice := range notices {
		rule := ruleNamed(notice.Rule)
		told := Told{Title: rule.Title, Detail: notice.Since.In(w.location).Format("02/01 15:04"), Over: notice.ClearedAt != nil}
		if notice.Label != "" {
			told.Title = nameOf(notice.Label)
		}
		if notice.ClearedAt == nil {
			told.Detail = "desde " + told.Detail
		}
		found = append(found, told)
	}
	return found, nil
}

func (w *Watcher) Accept(ctx context.Context) (Acceptance, error) {
	now := w.now()
	notices, err := w.store.RecentNotices(ctx, now.Add(-24*time.Hour), 1)
	if err != nil || len(notices) == 0 {
		return Acceptance{}, err
	}
	notice := notices[0]
	rule := ruleNamed(notice.Rule)
	if !rule.CanAccept {
		return Acceptance{Found: true, Refused: true}, nil
	}
	if err := w.store.AcceptLevel(ctx, AcceptedLevel{
		ID: ids.New(), Service: notice.Service, Measure: rule.Measure, Label: notice.Label, UpTo: notice.Peak, AcceptedAt: now,
	}); err != nil {
		return Acceptance{}, err
	}
	if notice.ClearedAt == nil {
		if err := w.store.Clear(ctx, notice.ID, now, nil); err != nil {
			return Acceptance{}, err
		}
	}
	values := map[string]string{"medida": strings.ToLower(rule.Title), "valor": written(rule.Measure, notice.Peak)}
	if notice.Label != "" {
		values = map[string]string{"aplicacao": nameOf(notice.Label)}
	}
	return Acceptance{Found: true, Values: values}, nil
}

func (w *Watcher) Levels(ctx context.Context) ([]Level, error) {
	accepted, err := w.store.AcceptedLevels(ctx)
	if err != nil {
		return nil, err
	}
	var found []Level
	for _, item := range accepted {
		text := titleOf(item.Measure) + " em " + written(item.Measure, item.UpTo) + " é normal"
		if item.Label != "" {
			text = nameOf(item.Label) + " parado é normal"
		}
		found = append(found, Level{ID: item.ID, Text: text, AcceptedAt: item.AcceptedAt})
	}
	return found, nil
}

func (w *Watcher) ForgetLevel(ctx context.Context, id string) (bool, error) {
	return w.store.ForgetLevel(ctx, id)
}

func titleOf(measure string) string {
	for _, rule := range rules {
		if rule.Measure == measure {
			return rule.Title
		}
	}
	return habits[measure].title
}
