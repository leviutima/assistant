package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assistant/internal/events"
	"assistant/internal/services"
)

type History struct {
	pool *pgxpool.Pool
}

func NewHistory(pool *pgxpool.Pool) *History {
	return &History{pool: pool}
}

func (h *History) Ping(ctx context.Context) error {
	return h.pool.Ping(ctx)
}

func (h *History) Register(ctx context.Context, name string, registration services.Registration, now time.Time) error {
	definition, err := json.Marshal(registration)
	if err != nil {
		return err
	}
	_, err = h.pool.Exec(ctx, `
		INSERT INTO services (name, definition, registered_at, last_seen_at) VALUES ($1, $2, $3, $3)
		ON CONFLICT (name) DO UPDATE
		SET definition = excluded.definition, registered_at = excluded.registered_at, last_seen_at = excluded.last_seen_at`,
		name, definition, now)
	return err
}

func (h *History) Registration(ctx context.Context, name string) (*services.Registration, error) {
	var definition []byte
	err := h.pool.QueryRow(ctx, `SELECT definition FROM services WHERE name = $1`, name).Scan(&definition)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var registration services.Registration
	if err := json.Unmarshal(definition, &registration); err != nil {
		return nil, err
	}
	return &registration, nil
}

func (h *History) SaveEvents(ctx context.Context, service string, batch []events.Event, now time.Time) (int, error) {
	ids, types := make([]string, len(batch)), make([]string, len(batch))
	moments, data := make([]time.Time, len(batch)), make([]string, len(batch))
	for i, event := range batch {
		ids[i], types[i], moments[i], data[i] = event.ID, event.Type, event.At, string(event.Data)
	}
	var added int64
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO events (service, id, type, at, data, received_at)
			SELECT $1, id, type, at, data::jsonb, $6
			FROM unnest($2::text[], $3::text[], $4::timestamptz[], $5::text[]) AS batch (id, type, at, data)
			ORDER BY id
			ON CONFLICT DO NOTHING`, service, ids, types, moments, data, now)
		if err != nil {
			return err
		}
		added = tag.RowsAffected()
		return touch(ctx, tx, service, now)
	})
	return int(added), err
}

func (h *History) SaveMeasurements(ctx context.Context, service string, batch []events.Measurement, now time.Time) (int, error) {
	names, labels := make([]string, len(batch)), make([]string, len(batch))
	moments, values := make([]time.Time, len(batch)), make([]float64, len(batch))
	for i, measurement := range batch {
		names[i], labels[i], moments[i], values[i] = measurement.Name, measurement.Label, measurement.At, *measurement.Value
	}
	var added int64
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		if err := touch(ctx, tx, service, now); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO measurements (service, name, label, at, value)
			SELECT $1, * FROM unnest($2::text[], $3::text[], $4::timestamptz[], $5::float8[])
			ON CONFLICT DO NOTHING`, service, names, labels, moments, values)
		if err != nil {
			return err
		}
		added = tag.RowsAffected()
		if added == 0 {
			return nil
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO measurement_hours (service, name, label, hour, samples, minimum, median, maximum)
			SELECT m.service, m.name, m.label, touched.hour, count(*), min(m.value),
				percentile_cont(0.5) WITHIN GROUP (ORDER BY m.value), max(m.value)
			FROM (
				SELECT DISTINCT name, label, date_trunc('hour', at, 'UTC') AS hour
				FROM unnest($2::text[], $3::text[], $4::timestamptz[]) AS batch (name, label, at)
			) AS touched
			JOIN measurements m ON m.service = $1 AND m.name = touched.name AND m.label = touched.label
				AND m.at >= touched.hour AND m.at < touched.hour + interval '1 hour'
			GROUP BY m.service, m.name, m.label, touched.hour
			ON CONFLICT (service, name, label, hour) DO UPDATE
			SET samples = excluded.samples, minimum = excluded.minimum,
				median = excluded.median, maximum = excluded.maximum
			WHERE excluded.samples >= measurement_hours.samples`, service, names, labels, moments)
		return err
	})
	return int(added), err
}

func touch(ctx context.Context, tx pgx.Tx, service string, now time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE services SET last_seen_at = greatest(last_seen_at, $2) WHERE name = $1`, service, now)
	return err
}

func (h *History) DeleteOld(ctx context.Context, now time.Time) error {
	if _, err := h.pool.Exec(ctx, `DELETE FROM measurements WHERE at < $1`,
		now.Add(-events.MeasurementRetention).Truncate(time.Hour)); err != nil {
		return err
	}
	if _, err := h.pool.Exec(ctx, `DELETE FROM notices WHERE cleared_at < $1`, now.Add(-events.EventRetention)); err != nil {
		return err
	}
	_, err := h.pool.Exec(ctx, `DELETE FROM events WHERE at < $1`, now.Add(-events.EventRetention))
	return err
}
