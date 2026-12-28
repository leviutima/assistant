package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assistant/internal/conversation"
)

type Conversation struct{ pool *pgxpool.Pool }

func NewConversation(pool *pgxpool.Pool) *Conversation { return &Conversation{pool: pool} }

const messageColumns = `id, position, reply_to, at, author, text, situation, reason, card`

func (c *Conversation) Registered(ctx context.Context) ([]conversation.Registered, error) {
	rows, err := c.pool.Query(ctx, `SELECT name, definition FROM services ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return collect[conversation.Registered](rows)
}

func (c *Conversation) AddMessage(ctx context.Context, message conversation.Message) (conversation.Message, error) {
	err := c.pool.QueryRow(ctx, `
		INSERT INTO messages (id, reply_to, at, author, text, situation, reason, card)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (id) DO NOTHING RETURNING position`,
		message.ID, message.ReplyTo, message.At, message.Author, message.Text, message.Situation, message.Reason, message.Card,
	).Scan(&message.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		return message, conversation.ErrRepeated
	}
	return message, err
}

func (c *Conversation) Replies(ctx context.Context, id string) ([]conversation.Message, error) {
	rows, err := c.pool.Query(ctx, `SELECT `+messageColumns+` FROM messages WHERE id = $1 OR reply_to = $1 ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	return collect[conversation.Message](rows)
}

func (c *Conversation) Messages(ctx context.Context, before int64, limit int) ([]conversation.Message, error) {
	rows, err := c.pool.Query(ctx, `
		SELECT * FROM (
			SELECT `+messageColumns+` FROM messages WHERE $1 = 0 OR position < $1 ORDER BY position DESC LIMIT $2
		) latest ORDER BY position`, before, limit)
	if err != nil {
		return nil, err
	}
	return collect[conversation.Message](rows)
}

func (c *Conversation) LastAnswers(ctx context.Context, limit int) ([]conversation.Message, error) {
	rows, err := c.pool.Query(ctx, `SELECT `+messageColumns+` FROM messages WHERE author = 'assistant' ORDER BY position DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return collect[conversation.Message](rows)
}

func (c *Conversation) DeleteMessages(ctx context.Context) error {
	_, err := c.pool.Exec(ctx, `WITH gone AS (DELETE FROM pending) DELETE FROM messages`)
	return err
}

func (c *Conversation) Pending(ctx context.Context, now time.Time) (*conversation.Pending, error) {
	return onePending(c.pool.QueryRow(ctx, `SELECT id, expires_at, content FROM pending WHERE expires_at > $1`, now))
}

func (c *Conversation) SetPending(ctx context.Context, pending conversation.Pending) error {
	_, err := c.pool.Exec(ctx, `
		INSERT INTO pending (id, expires_at, content) VALUES ($1, $2, $3)
		ON CONFLICT (only_one) DO UPDATE SET id = $1, expires_at = $2, content = $3`,
		pending.ID, pending.ExpiresAt, pending)
	return err
}

func (c *Conversation) TakePending(ctx context.Context, id string, now time.Time) (*conversation.Pending, error) {
	return onePending(c.pool.QueryRow(ctx, `
		DELETE FROM pending WHERE id = $1 AND expires_at > $2 RETURNING id, expires_at, content`, id, now))
}

func (c *Conversation) DropPending(ctx context.Context) error {
	_, err := c.pool.Exec(ctx, `DELETE FROM pending`)
	return err
}

func (c *Conversation) Learned(ctx context.Context) ([]conversation.LearnedPhrase, error) {
	rows, err := c.pool.Query(ctx, `SELECT id, phrase, request, learned_at FROM learned_phrases ORDER BY learned_at DESC, id`)
	if err != nil {
		return nil, err
	}
	return collect[conversation.LearnedPhrase](rows)
}

func (c *Conversation) Learn(ctx context.Context, learned conversation.LearnedPhrase) error {
	_, err := c.pool.Exec(ctx, `
		INSERT INTO learned_phrases (id, phrase, request, learned_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (phrase) DO UPDATE SET request = $3, learned_at = $4`,
		learned.ID, learned.Phrase, learned.Request, learned.LearnedAt)
	return err
}

func (c *Conversation) Forget(ctx context.Context, id string) (bool, error) {
	found, err := c.pool.Exec(ctx, `DELETE FROM learned_phrases WHERE id = $1`, id)
	return found.RowsAffected() > 0, err
}

func (c *Conversation) RecordAction(ctx context.Context, action conversation.Action) error {
	_, err := c.pool.Exec(ctx, `
		INSERT INTO actions (id, at, service, skill, values, outcome, can_undo) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		action.ID, action.At, action.Service, action.Skill, action.Values, action.Outcome, action.CanUndo)
	return err
}

func (c *Conversation) Undoable(ctx context.Context, since time.Time) ([]string, error) {
	rows, err := c.pool.Query(ctx, `SELECT id FROM actions WHERE can_undo AND undone_at IS NULL AND at > $1 ORDER BY at DESC, id`, since)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if found == nil {
		found = []string{}
	}
	return found, err
}

func (c *Conversation) Action(ctx context.Context, id string) (*conversation.Action, error) {
	rows, err := c.pool.Query(ctx, `SELECT id, at, service, skill, values, outcome, can_undo, undone_at FROM actions WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	found, err := collect[conversation.Action](rows)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

func (c *Conversation) MarkUndone(ctx context.Context, id string, at time.Time) error {
	_, err := c.pool.Exec(ctx, `UPDATE actions SET undone_at = $2 WHERE id = $1`, id, at)
	return err
}

func (c *Conversation) CountEvents(ctx context.Context, service, kind string, since time.Time) (conversation.EventCount, error) {
	var found conversation.EventCount
	err := c.pool.QueryRow(ctx, `
		SELECT count(*), max(at) FROM events WHERE service = $1 AND type = $2 AND at > $3`, service, kind, since,
	).Scan(&found.Total, &found.Last)
	return found, err
}

func (c *Conversation) EventTotals(ctx context.Context) ([]conversation.EventTotal, error) {
	rows, err := c.pool.Query(ctx, `
		SELECT service, type, count(*), min(at) FROM events GROUP BY service, type ORDER BY service, count(*) DESC, type`)
	if err != nil {
		return nil, err
	}
	return collect[conversation.EventTotal](rows)
}

func onePending(row pgx.Row) (*conversation.Pending, error) {
	var id string
	var expires time.Time
	var pending conversation.Pending
	err := row.Scan(&id, &expires, &pending)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pending.ID, pending.ExpiresAt = id, expires
	return &pending, nil
}
