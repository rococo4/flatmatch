package outboxrepo

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"flatmatch/api/internal/entity"
)

type Repo struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

func (r *Repo) Add(ctx context.Context, userID uuid.UUID, typ entity.EventType, peerID uuid.UUID) error {
	return r.exec(ctx, typ, `INSERT INTO outbox (user_id, type, peer_id) SELECT $1, $2, $3
		WHERE $2 <> 'response' OR NOT EXISTS (SELECT 1 FROM outbox WHERE user_id = $1 AND type = $2 AND peer_id = $3
			AND created_at > now() - interval '7 days'
			AND (done_at IS NOT NULL OR created_at > now() - interval '1 day'))`, userID, typ, peerID)
}

func (r *Repo) AddReview(ctx context.Context, userID uuid.UUID) error {
	return r.exec(ctx, entity.EventReview, `INSERT INTO outbox (user_id, type) VALUES ($1, 'review')
		ON CONFLICT (user_id) WHERE type = 'review' AND done_at IS NULL DO UPDATE SET id = DEFAULT`, userID)
}

func (r *Repo) Pending(ctx context.Context, limit int) ([]entity.Event, error) {
	rows, err := r.db.Query(ctx, `
		SELECT o.id, o.user_id, o.type, coalesce(o.peer_id, '00000000-0000-0000-0000-000000000000')
		FROM outbox o JOIN users u ON u.id = o.user_id
		WHERE o.done_at IS NULL AND NOT u.banned
		  AND (o.type = 'review' OR NOT u.push_blocked AND o.created_at > now() - interval '1 day')
		ORDER BY o.type = 'review', o.id LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("read the outbox: %w", err)
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (entity.Event, error) {
		var e entity.Event
		err := row.Scan(&e.ID, &e.UserID, &e.Type, &e.PeerID)
		return e, err
	})
	if err != nil {
		return nil, fmt.Errorf("read the outbox: %w", err)
	}
	return events, nil
}

func (r *Repo) Done(ctx context.Context, id int64) error {
	return r.exec(ctx, "done", `UPDATE outbox SET done_at = now() WHERE id = $1`, id)
}

func (r *Repo) Drop(ctx context.Context, id int64) error {
	return r.exec(ctx, "drop", `DELETE FROM outbox WHERE id = $1`, id)
}

func (r *Repo) exec(ctx context.Context, what entity.EventType, sql string, args ...any) error {
	if _, err := r.db.Exec(ctx, sql, args...); err != nil {
		return fmt.Errorf("outbox %s: %w", what, err)
	}
	return nil
}
