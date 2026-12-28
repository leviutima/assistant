package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

type ServiceSummary struct {
	Name          string     `json:"name"`
	Title         string     `json:"title"`
	LastSeenAt    time.Time  `json:"lastSeenAt"`
	Events        int        `json:"events"`
	LastEventAt   *time.Time `json:"lastEventAt"`
	MeasuredHours int        `json:"measuredHours"`
	MeasuredSince *time.Time `json:"measuredSince"`
}

type StoredEvent struct {
	Service string          `json:"service"`
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	At      time.Time       `json:"at"`
	Data    json.RawMessage `json:"data"`
}

type EventQuery struct {
	Service string
	Type    string
	Before  *time.Time
	Limit   int
}

type MeasuredHour struct {
	Label   string    `json:"label"`
	Hour    time.Time `json:"hour"`
	Samples int       `json:"samples"`
	Minimum float64   `json:"minimum"`
	Median  float64   `json:"median"`
	Maximum float64   `json:"maximum"`
}

func (h *History) Services(ctx context.Context) ([]ServiceSummary, error) {
	rows, err := h.pool.Query(ctx, `
		SELECT s.name, s.definition->>'title', s.last_seen_at, e.total, e.latest, m.hours, m.since
		FROM services s
		CROSS JOIN LATERAL (SELECT count(*) AS total, max(at) AS latest FROM events WHERE service = s.name) e
		CROSS JOIN LATERAL (
			SELECT count(DISTINCT hour) AS hours, min(hour) AS since FROM measurement_hours WHERE service = s.name
		) m
		ORDER BY s.name`)
	if err != nil {
		return nil, err
	}
	return collect[ServiceSummary](rows)
}

func (h *History) Events(ctx context.Context, query EventQuery) ([]StoredEvent, error) {
	rows, err := h.pool.Query(ctx, `
		SELECT service, id, type, at, data FROM events
		WHERE ($1 = '' OR service = $1) AND ($2 = '' OR type = $2) AND ($3::timestamptz IS NULL OR at < $3)
		ORDER BY at DESC, service, id LIMIT $4`, query.Service, query.Type, query.Before, query.Limit)
	if err != nil {
		return nil, err
	}
	return collect[StoredEvent](rows)
}

func (h *History) Hours(ctx context.Context, service, name string, since time.Time) ([]MeasuredHour, error) {
	rows, err := h.pool.Query(ctx, `
		SELECT label, hour, samples, minimum, median, maximum FROM measurement_hours
		WHERE service = $1 AND name = $2 AND hour >= $3 ORDER BY label, hour`, service, name, since)
	if err != nil {
		return nil, err
	}
	return collect[MeasuredHour](rows)
}

func collect[T any](rows pgx.Rows) ([]T, error) {
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
	if found == nil {
		found = []T{}
	}
	return found, err
}
