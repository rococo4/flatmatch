// Package outboxrepo — очередь сообщений бота.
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

// Add ставит сообщение в очередь. peerID — о ком оно, может быть uuid.Nil.
func (r *Repo) Add(ctx context.Context, userID uuid.UUID, typ entity.EventType, peerID uuid.UUID) error {
	return r.exec(ctx, typ, `INSERT INTO outbox (user_id, type, peer_id)
		VALUES ($1, $2, nullif($3, '00000000-0000-0000-0000-000000000000'::uuid))`, userID, typ, peerID)
}

// AddFirst ставит сообщение, если такого человеку ещё никогда не слали.
func (r *Repo) AddFirst(ctx context.Context, userID uuid.UUID, typ entity.EventType, peerID uuid.UUID) error {
	return r.exec(ctx, typ, `INSERT INTO outbox (user_id, type, peer_id) SELECT $1, $2, $3
		WHERE NOT EXISTS (SELECT 1 FROM outbox WHERE user_id = $1 AND type = $2)`, userID, typ, peerID)
}

// AddReview просит модератора взглянуть на анкету. Несколько правок подряд
// дают одну карточку.
func (r *Repo) AddReview(ctx context.Context, userID uuid.UUID) error {
	return r.exec(ctx, entity.EventReview, `INSERT INTO outbox (user_id, type) SELECT $1, 'review'
		WHERE NOT EXISTS (SELECT 1 FROM outbox WHERE user_id = $1 AND type = 'review' AND done_at IS NULL)`, userID)
}

// AskStale спрашивает «Ещё ищешь?» тех, кто пропал, по разу на каждую пропажу.
func (r *Repo) AskStale(ctx context.Context) error {
	return r.exec(ctx, entity.EventStillSearching, fmt.Sprintf(`
		INSERT INTO outbox (user_id, type) SELECT u.id, 'still_searching' FROM users u
		WHERE u.joined_at IS NOT NULL AND u.shown AND NOT u.banned AND NOT u.push_blocked
		  AND u.seen_at < now() - interval '%d days'
		  AND NOT EXISTS (SELECT 1 FROM outbox o
			WHERE o.user_id = u.id AND o.type = 'still_searching' AND o.created_at > u.seen_at)`,
		entity.AskAfterDays))
}

// Pending отдаёт неотправленное по порядку. Что не ушло за сутки, уже не новость.
func (r *Repo) Pending(ctx context.Context, limit int) ([]entity.Event, error) {
	rows, err := r.db.Query(ctx, `
		SELECT o.id, o.user_id, o.type, coalesce(o.peer_id, '00000000-0000-0000-0000-000000000000')
		FROM outbox o JOIN users u ON u.id = o.user_id
		WHERE o.done_at IS NULL AND o.created_at > now() - interval '1 day'
		  AND NOT u.banned AND (o.type = 'review' OR NOT u.push_blocked)
		ORDER BY o.id LIMIT $1`, limit)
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

func (r *Repo) exec(ctx context.Context, what entity.EventType, sql string, args ...any) error {
	if _, err := r.db.Exec(ctx, sql, args...); err != nil {
		return fmt.Errorf("outbox %s: %w", what, err)
	}
	return nil
}
