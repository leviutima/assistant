package conversation

import (
	"context"
	"errors"
	"time"

	"assistant/internal/actions"
	"assistant/internal/notices"
	"assistant/internal/services"
)

const (
	Owner     = "owner"
	Assistant = "assistant"

	confirmationLife = 2 * time.Minute
	questionLife     = 10 * time.Minute
	undoLife         = 24 * time.Hour
	recentAnswers    = 40
	MaxText          = 500
)

var ErrRepeated = errors.New("the message was already received")

type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Question struct {
	ID        string    `json:"id"`
	Options   []Option  `json:"options"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type Confirmation struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type Card struct {
	Items        []actions.Item `json:"items,omitempty"`
	Question     *Question      `json:"question,omitempty"`
	Confirmation *Confirmation  `json:"confirmation,omitempty"`
	Undo         string         `json:"undo,omitempty"`
	Service      string         `json:"service,omitempty"`
	Notice       bool           `json:"notice,omitempty"`
}

type Message struct {
	ID        string    `json:"id"`
	Position  int64     `json:"position"`
	ReplyTo   *string   `json:"replyTo"`
	At        time.Time `json:"at"`
	Author    string    `json:"author"`
	Text      string    `json:"text"`
	Situation string    `json:"-"`
	Reason    string    `json:"-"`
	Card      Card      `json:"card"`
}

type State struct {
	Pending *string  `json:"pending"`
	Undo    []string `json:"undo"`
}

type Reply struct {
	Messages []Message `json:"messages"`
	State    State     `json:"state"`
}

type Order struct {
	Request string            `json:"request"`
	Service string            `json:"service"`
	Skill   string            `json:"skill"`
	Values  map[string]string `json:"values"`
	Phrase  string            `json:"phrase"`
	Said    string            `json:"said"`
}

type PendingOption struct {
	Option
	Order *Order `json:"order"`
}

type Pending struct {
	ID        string          `json:"-"`
	ExpiresAt time.Time       `json:"-"`
	Kind      string          `json:"kind"`
	Order     Order           `json:"order"`
	Missing   string          `json:"missing"`
	Options   []PendingOption `json:"options"`
}

const (
	pendingConfirm = "confirm"
	pendingChoose  = "choose"
	pendingFill    = "fill"
)

type Registered struct {
	Name       string
	Definition services.Registration
}

type LearnedPhrase struct {
	ID        string    `json:"id"`
	Phrase    string    `json:"phrase"`
	Request   string    `json:"request"`
	LearnedAt time.Time `json:"learnedAt"`
}

type Action struct {
	ID       string
	At       time.Time
	Service  string
	Skill    string
	Values   map[string]string
	Outcome  string
	CanUndo  bool
	UndoneAt *time.Time
}

type EventCount struct {
	Total int
	Last  *time.Time
}

type EventTotal struct {
	Service string
	Type    string
	Total   int
	First   time.Time
}

type Store interface {
	Registered(ctx context.Context) ([]Registered, error)

	AddMessage(ctx context.Context, message Message) (Message, error)
	Replies(ctx context.Context, id string) ([]Message, error)
	Messages(ctx context.Context, before int64, limit int) ([]Message, error)
	LastAnswers(ctx context.Context, limit int) ([]Message, error)
	DeleteMessages(ctx context.Context) error

	Pending(ctx context.Context, now time.Time) (*Pending, error)
	SetPending(ctx context.Context, pending Pending) error
	TakePending(ctx context.Context, id string, now time.Time) (*Pending, error)
	DropPending(ctx context.Context) error

	Learned(ctx context.Context) ([]LearnedPhrase, error)
	Learn(ctx context.Context, phrase LearnedPhrase) error
	Forget(ctx context.Context, id string) (bool, error)

	RecordAction(ctx context.Context, action Action) error
	Undoable(ctx context.Context, since time.Time) ([]string, error)
	Action(ctx context.Context, id string) (*Action, error)
	MarkUndone(ctx context.Context, id string, at time.Time) error

	CountEvents(ctx context.Context, service, kind string, since time.Time) (EventCount, error)
	EventTotals(ctx context.Context) ([]EventTotal, error)
}

type Notices interface {
	Watches() []notices.Told
	Recent(ctx context.Context) ([]notices.Told, error)
	Measured(ctx context.Context, measure string) (notices.Reading, error)
	Accept(ctx context.Context) (notices.Acceptance, error)
	Levels(ctx context.Context) ([]notices.Level, error)
	ForgetLevel(ctx context.Context, id string) (bool, error)
}

type Services interface {
	Reaches(service string) bool
	Run(ctx context.Context, service, skill string, call actions.Call) (actions.Result, error)
	Undo(ctx context.Context, service, requestID string) (actions.Result, error)
}
