package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assistant/internal/notices"
)

const watchLock = 7_301_204_119

type Notices struct{ pool *pgxpool.Pool }

func NewNotices(pool *pgxpool.Pool) *Notices { return &Notices{pool: pool} }

func (n *Notices) Alone(ctx context.Context, work func(context.Context) error) error {
	return pgx.BeginFunc(ctx, n.pool, func(tx pgx.Tx) error {
		var mine bool
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, watchLock).Scan(&mine); err != nil || !mine {
			return err
		}
		return work(ctx)
	})
}

func (n *Notices) Samples(ctx context.Context, measures []string, since time.Time) ([]notices.Sample, error) {
	rows, err := n.pool.Query(ctx, `
		SELECT service, name, label, at, value FROM measurements
		WHERE name = ANY($1) AND at >= $2 ORDER BY service, name, label, at`, measures, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (notices.Sample, error) {
		var sample notices.Sample
		err := row.Scan(&sample.Service, &sample.Name, &sample.Label, &sample.At, &sample.Value)
		return sample, err
	})
}

func (n *Notices) MeasuredHours(ctx context.Context, measures []string, since time.Time) ([]notices.Hour, error) {
	rows, err := n.pool.Query(ctx, `
		SELECT service, name, label, hour, median FROM measurement_hours
		WHERE name = ANY($1) AND hour >= $2 ORDER BY service, name, label, hour`, measures, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (notices.Hour, error) {
		var hour notices.Hour
		err := row.Scan(&hour.Service, &hour.Name, &hour.Label, &hour.Hour, &hour.Median)
		return hour, err
	})
}

func (n *Notices) Bursts(ctx context.Context, event string, since time.Time) ([]notices.Burst, error) {
	rows, err := n.pool.Query(ctx, `SELECT service, count(*), min(at) FROM events WHERE type = $1 AND at > $2 GROUP BY service`, event, since)
	if err != nil {
		return nil, err
	}
	return collect[notices.Burst](rows)
}

const noticeColumns = `n.id, n.service, n.rule, n.label, n.since, n.raised_at, n.cleared_at, n.peak`

func (n *Notices) OpenNotices(ctx context.Context) ([]notices.Notice, error) {
	rows, err := n.pool.Query(ctx, `SELECT `+noticeColumns+` FROM notices n WHERE n.cleared_at IS NULL`)
	if err != nil {
		return nil, err
	}
	return collect[notices.Notice](rows)
}

func (n *Notices) RecentNotices(ctx context.Context, since time.Time, limit int) ([]notices.Notice, error) {
	rows, err := n.pool.Query(ctx, `
		SELECT `+noticeColumns+` FROM notices n
		JOIN announcements a ON a.notice_id = n.id AND a.opening AND a.said_at IS NOT NULL
		WHERE a.said_at > $1 ORDER BY a.said_at DESC, n.id LIMIT $2`, since, limit)
	if err != nil {
		return nil, err
	}
	return collect[notices.Notice](rows)
}

func (n *Notices) LastSaid(ctx context.Context, service, rule, label string) (time.Time, error) {
	var last *time.Time
	err := n.pool.QueryRow(ctx, `
		SELECT max(a.said_at) FROM announcements a JOIN notices n ON n.id = a.notice_id
		WHERE a.opening AND n.service = $1 AND n.rule = $2 AND n.label = $3`, service, rule, label).Scan(&last)
	if err != nil || last == nil {
		return time.Time{}, err
	}
	return *last, nil
}

func (n *Notices) Raise(ctx context.Context, notice notices.Notice, announcement notices.Announcement) error {
	return pgx.BeginFunc(ctx, n.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO notices (id, service, rule, label, since, raised_at, peak) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT DO NOTHING`,
			notice.ID, notice.Service, notice.Rule, notice.Label, notice.Since, notice.RaisedAt, notice.Peak)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return announce(ctx, tx, announcement)
	})
}

func (n *Notices) Worsen(ctx context.Context, id string, peak float64) error {
	_, err := n.pool.Exec(ctx, `UPDATE notices SET peak = $2 WHERE id = $1`, id, peak)
	return err
}

func (n *Notices) Clear(ctx context.Context, id string, at time.Time, announcement *notices.Announcement) error {
	return pgx.BeginFunc(ctx, n.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE notices SET cleared_at = $2 WHERE id = $1 AND cleared_at IS NULL`, id, at)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		unsaid, err := tx.Exec(ctx, `DELETE FROM announcements WHERE notice_id = $1 AND said_at IS NULL`, id)
		if err != nil || unsaid.RowsAffected() > 0 || announcement == nil {
			return err
		}
		return announce(ctx, tx, *announcement)
	})
}

func announce(ctx context.Context, tx pgx.Tx, item notices.Announcement) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO announcements (id, notice_id, opening, service, situation, values, reason, priority, due_at, text)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, '')`,
		item.ID, item.NoticeID, item.Opening, item.Service, item.Situation, item.Values, item.Reason, item.Priority, item.DueAt)
	return err
}

func (n *Notices) Due(ctx context.Context, now, since time.Time) ([]notices.Announcement, error) {
	rows, err := n.pool.Query(ctx, `
		SELECT id, notice_id, opening, service, situation, values, reason, priority, due_at, text, said_at FROM announcements
		WHERE pushed_at IS NULL AND due_at <= $1 AND (said_at IS NULL OR said_at > $2) ORDER BY due_at, id`, now, since)
	if err != nil {
		return nil, err
	}
	return collect[notices.Announcement](rows)
}

func (n *Notices) Said(ctx context.Context, id, text string, at time.Time) error {
	_, err := n.pool.Exec(ctx, `UPDATE announcements SET text = $2, said_at = $3 WHERE id = $1`, id, text, at)
	return err
}

func (n *Notices) Pushed(ctx context.Context, id string, at time.Time) error {
	_, err := n.pool.Exec(ctx, `UPDATE announcements SET pushed_at = $2 WHERE id = $1`, id, at)
	return err
}

func (n *Notices) AcceptedLevels(ctx context.Context) ([]notices.AcceptedLevel, error) {
	rows, err := n.pool.Query(ctx, `
		SELECT id, service, measure, label, up_to, accepted_at FROM accepted_levels ORDER BY accepted_at DESC, id`)
	if err != nil {
		return nil, err
	}
	return collect[notices.AcceptedLevel](rows)
}

func (n *Notices) AcceptLevel(ctx context.Context, level notices.AcceptedLevel) error {
	_, err := n.pool.Exec(ctx, `
		INSERT INTO accepted_levels (id, service, measure, label, up_to, accepted_at) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (service, measure, label) DO UPDATE SET up_to = excluded.up_to, accepted_at = excluded.accepted_at`,
		level.ID, level.Service, level.Measure, level.Label, level.UpTo, level.AcceptedAt)
	return err
}

func (n *Notices) ForgetLevel(ctx context.Context, id string) (bool, error) {
	tag, err := n.pool.Exec(ctx, `DELETE FROM accepted_levels WHERE id = $1`, id)
	return tag.RowsAffected() > 0, err
}
