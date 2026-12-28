package notices

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"assistant/internal/ids"
)

const (
	watchEvery = time.Minute
	passLimit  = 50 * time.Second
	giveUp     = time.Hour
)

type Notice struct {
	ID        string
	Service   string
	Rule      string
	Label     string
	Since     time.Time
	RaisedAt  time.Time
	ClearedAt *time.Time
	Peak      float64
}

type Announcement struct {
	ID        string
	NoticeID  string
	Opening   bool
	Service   string
	Situation string
	Values    map[string]string
	Reason    string
	Priority  int
	DueAt     time.Time
	Text      string
	SaidAt    *time.Time
}

type AcceptedLevel struct {
	ID         string
	Service    string
	Measure    string
	Label      string
	UpTo       float64
	AcceptedAt time.Time
}

type Burst struct {
	Service string
	Total   int
	First   time.Time
}

type Store interface {
	Alone(ctx context.Context, work func(context.Context) error) error
	Samples(ctx context.Context, measures []string, since time.Time) ([]Sample, error)
	MeasuredHours(ctx context.Context, measures []string, since time.Time) ([]Hour, error)
	Bursts(ctx context.Context, event string, since time.Time) ([]Burst, error)

	OpenNotices(ctx context.Context) ([]Notice, error)
	RecentNotices(ctx context.Context, since time.Time, limit int) ([]Notice, error)
	LastSaid(ctx context.Context, service, rule, label string) (time.Time, error)
	Raise(ctx context.Context, notice Notice, announcement Announcement) error
	Worsen(ctx context.Context, id string, peak float64) error
	Clear(ctx context.Context, id string, at time.Time, announcement *Announcement) error

	Due(ctx context.Context, now, since time.Time) ([]Announcement, error)
	Said(ctx context.Context, id, text string, at time.Time) error
	Pushed(ctx context.Context, id string, at time.Time) error

	AcceptedLevels(ctx context.Context) ([]AcceptedLevel, error)
	AcceptLevel(ctx context.Context, level AcceptedLevel) error
	ForgetLevel(ctx context.Context, id string) (bool, error)
}

type Speaker interface {
	Announce(ctx context.Context, announcement Announcement) (string, error)
}

type Pusher interface {
	Push(ctx context.Context, text string, priority int) error
}

type Watcher struct {
	store     Store
	pusher    Pusher
	location  *time.Location
	now       func() time.Time
	logger    *slog.Logger
	learned   []Hour
	learnedAt time.Time
}

func New(store Store, pusher Pusher, location *time.Location, now func() time.Time, logger *slog.Logger) *Watcher {
	return &Watcher{store: store, pusher: pusher, location: location, now: now, logger: logger}
}

func (w *Watcher) Run(ctx context.Context, speaker Speaker) {
	ticker := time.NewTicker(watchEvery)
	defer ticker.Stop()
	for {
		pass, cancel := context.WithTimeout(ctx, passLimit)
		if err := w.Watch(pass, speaker); err != nil && ctx.Err() == nil {
			w.logger.Error("could not check the notices", "error", err)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Watcher) Watch(ctx context.Context, speaker Speaker) error {
	return w.store.Alone(ctx, func(ctx context.Context) error {
		now := w.now().In(w.location)
		if err := w.check(ctx, now); err != nil {
			return err
		}
		return w.deliver(ctx, speaker, now)
	})
}

type pass struct {
	*Watcher
	now      time.Time
	series   map[Series][]Sample
	open     map[Series]Notice
	accepted map[Series]float64
	checked  map[Series]bool
}

func (w *Watcher) check(ctx context.Context, now time.Time) error {
	samples, err := w.store.Samples(ctx, watched(), now.Add(-window))
	if err != nil {
		return err
	}
	notices, err := w.store.OpenNotices(ctx)
	if err != nil {
		return err
	}
	levels, err := w.store.AcceptedLevels(ctx)
	if err != nil {
		return err
	}
	if err := w.learn(ctx, now); err != nil {
		return err
	}
	p := &pass{Watcher: w, now: now, series: group(samples), open: map[Series]Notice{}, accepted: map[Series]float64{}, checked: map[Series]bool{}}
	for _, notice := range notices {
		p.open[Series{notice.Service, notice.Rule, notice.Label}] = notice
	}
	for _, level := range levels {
		p.accepted[Series{level.Service, level.Measure, level.Label}] = level.UpTo
	}
	for _, rule := range rules {
		if err := p.apply(ctx, rule); err != nil {
			return err
		}
	}
	if err := p.applyHabits(ctx); err != nil {
		return err
	}
	if err := p.applySignIns(ctx); err != nil {
		return err
	}
	return p.closeGone(ctx)
}

func (w *Watcher) learn(ctx context.Context, now time.Time) error {
	if now.Truncate(time.Hour).Equal(w.learnedAt) {
		return nil
	}
	hours, err := w.store.MeasuredHours(ctx, slices.Sorted(maps.Keys(habits)), now.Add(-memory))
	if err != nil {
		return err
	}
	w.learned, w.learnedAt = hours, now.Truncate(time.Hour)
	return nil
}

func (p *pass) apply(ctx context.Context, rule Rule) error {
	for series, samples := range p.series {
		if series.Name != rule.Measure {
			continue
		}
		if err := p.applyTo(ctx, rule, series, samples, nil); err != nil {
			return err
		}
	}
	return nil
}

func (p *pass) applyHabits(ctx context.Context) error {
	hours := map[Series][]Hour{}
	for _, hour := range p.learned {
		hours[hour.Series] = append(hours[hour.Series], hour)
	}
	for series, samples := range p.series {
		if _, watched := habits[series.Name]; !watched {
			continue
		}
		normal, known := normalAt(hours[series], p.now)
		if !known || p.fixedIsOpen(series) {
			continue
		}
		extra := map[string]string{"normal": written(series.Name, normal.Value)}
		if err := p.applyTo(ctx, habitRule(series.Name, normal), series, samples, extra); err != nil {
			return err
		}
	}
	return nil
}

func (p *pass) fixedIsOpen(series Series) bool {
	for _, rule := range rules {
		if rule.Measure == series.Name {
			if _, open := p.open[Series{series.Service, rule.Name, series.Label}]; open {
				return true
			}
		}
	}
	return false
}

func (p *pass) applyTo(ctx context.Context, rule Rule, series Series, samples []Sample, extra map[string]string) error {
	key := Series{series.Service, rule.Name, series.Label}
	if level, found := p.accepted[series]; found {
		var active bool
		if rule, active = rule.accepting(level); !active {
			return nil
		}
	}
	found := judge(rule, samples, p.now)
	notice, isOpen := p.open[key]
	p.checked[key] = true
	switch {
	case found.verdict == broken && isOpen:
		if rule.worse(found.value, notice.Peak) {
			return p.store.Worsen(ctx, notice.ID, found.value)
		}
	case found.verdict == broken:
		if rule.Unplugged && !p.unplugged(series.Service) {
			return nil
		}
		values := p.values(rule, series, found)
		maps.Copy(values, extra)
		return p.raise(ctx, rule, key, found, values)
	case found.verdict == healthy && isOpen:
		return p.clear(ctx, rule, notice, p.values(rule, series, found), found.since)
	}
	return nil
}

func (p *pass) values(rule Rule, series Series, found finding) map[string]string {
	values := map[string]string{
		"medida": rule.Title, "valor": written(series.Name, found.value), "desde": found.since.Format(time.RFC3339),
	}
	if series.Label != "" {
		values["aplicacao"] = nameOf(series.Label)
	}
	if level, known := p.latest(series.Service, batteryLevel); known {
		values["bateria"] = written(batteryLevel, level)
	}
	return values
}

func (p *pass) latest(service, measure string) (float64, bool) {
	samples := p.series[Series{Service: service, Name: measure}]
	if len(samples) == 0 {
		return 0, false
	}
	return samples[len(samples)-1].Value, true
}

func (p *pass) unplugged(service string) bool {
	level, known := p.latest(service, charging)
	return known && level < 1
}

func (p *pass) applySignIns(ctx context.Context) error {
	bursts, err := p.store.Bursts(ctx, signIns, p.now.Add(-signInWindow))
	if err != nil {
		return err
	}
	rule := signInRule()
	for _, burst := range bursts {
		key := Series{Service: burst.Service, Name: signIns}
		if burst.Total < signInLimit {
			continue
		}
		p.checked[key] = true
		if notice, open := p.open[key]; open {
			if float64(burst.Total) > notice.Peak {
				if err := p.store.Worsen(ctx, notice.ID, float64(burst.Total)); err != nil {
					return err
				}
			}
			continue
		}
		found := finding{verdict: broken, since: burst.First, value: float64(burst.Total)}
		if err := p.raise(ctx, rule, key, found, map[string]string{"quantidade": strconv.Itoa(burst.Total)}); err != nil {
			return err
		}
	}
	return nil
}

func (p *pass) raise(ctx context.Context, rule Rule, key Series, found finding, values map[string]string) error {
	lastSaid, err := p.store.LastSaid(ctx, key.Service, key.Name, key.Label)
	if err != nil {
		return err
	}
	priority := priorityNormal
	if rule.Urgent {
		priority = priorityUrgent
	}
	situation := rule.Raised
	if rule.Measure == charging && values["bateria"] != "" {
		situation = "aviso_tomada_bateria"
	}
	notice := Notice{
		ID: ids.New(), Service: key.Service, Rule: key.Name, Label: key.Label, Since: found.since, RaisedAt: p.now, Peak: found.value,
	}
	p.open[key] = notice
	return p.store.Raise(ctx, notice, Announcement{
		ID: ids.New(), NoticeID: notice.ID, Opening: true, Service: key.Service, Situation: situation, Values: values,
		Reason: rule.Why, Priority: priority, DueAt: dueAt(p.now, lastSaid, rule.Urgent),
	})
}

func (p *pass) clear(ctx context.Context, rule Rule, notice Notice, values map[string]string, at time.Time) error {
	values["tempo"] = lasted(at.Sub(notice.Since))
	priority := priorityNormal
	if quiet(p.now) {
		priority = priorityQuiet
	}
	return p.store.Clear(ctx, notice.ID, p.now, &Announcement{
		ID: ids.New(), NoticeID: notice.ID, Service: notice.Service, Situation: rule.Cleared, Values: values,
		Reason: "eu tinha avisado antes e a situação passou", Priority: priority, DueAt: dueAt(p.now, time.Time{}, rule.Urgent),
	})
}

func (p *pass) closeGone(ctx context.Context) error {
	for key, notice := range p.open {
		if p.checked[key] || (notice.Rule != signIns && !p.reporting(notice.Service)) {
			continue
		}
		if strings.HasPrefix(notice.Rule, unusual) && p.present(notice) && !p.fixedIsOpen(Series{notice.Service, ruleNamed(notice.Rule).Measure, notice.Label}) {
			continue
		}
		if err := p.store.Clear(ctx, notice.ID, p.now, nil); err != nil {
			return err
		}
	}
	return nil
}

func (p *pass) present(notice Notice) bool {
	return len(p.series[Series{notice.Service, ruleNamed(notice.Rule).Measure, notice.Label}]) > 0
}

func (p *pass) reporting(service string) bool {
	for series, samples := range p.series {
		if series.Service == service && p.now.Sub(samples[len(samples)-1].At) <= freshness {
			return true
		}
	}
	return false
}

func (w *Watcher) deliver(ctx context.Context, speaker Speaker, now time.Time) error {
	due, err := w.store.Due(ctx, now, now.Add(-giveUp))
	if err != nil {
		return err
	}
	for _, announcement := range due {
		if announcement.SaidAt == nil {
			text, err := speaker.Announce(ctx, announcement)
			if err != nil {
				return err
			}
			if err := w.store.Said(ctx, announcement.ID, text, now); err != nil {
				return err
			}
			announcement.Text = text
		}
		if w.pusher != nil {
			if err := w.pusher.Push(ctx, announcement.Text, announcement.Priority); err != nil {
				w.logger.Warn("could not send the notification, it will be tried again", "error", err)
				continue
			}
		}
		if err := w.store.Pushed(ctx, announcement.ID, now); err != nil {
			return err
		}
	}
	return nil
}

func watched() []string {
	names := map[string]bool{}
	for _, rule := range rules {
		names[rule.Measure] = true
	}
	for measure := range habits {
		names[measure] = true
	}
	return slices.Sorted(maps.Keys(names))
}
