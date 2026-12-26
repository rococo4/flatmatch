// Package pairsrepo хранит то, что происходит между двумя людьми: отклики,
// мэтчи и пропуски в ленте.
package pairsrepo

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"flatmatch/api/internal/entity"
)

type Repo struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

const (
	columns = `from_id, to_id, coalesce(message, ''), created_at, matched_at IS NOT NULL`
	between = `(from_id, to_id) IN (($1, $2), ($2, $1))`
)

func scan(row pgx.CollectableRow) (entity.Response, error) {
	var r entity.Response
	err := row.Scan(&r.FromID, &r.ToID, &r.Message, &r.CreatedAt, &r.Matched)
	return r, err
}

func (r *Repo) Pass(ctx context.Context, userID, targetID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `INSERT INTO passes (user_id, target_id) VALUES ($1, $2)
		ON CONFLICT (user_id, target_id) DO UPDATE SET created_at = now()`, userID, targetID)
	if err != nil {
		return fmt.Errorf("pass %s: %w", targetID, err)
	}
	return nil
}

// ClearPasses возвращает в ленту всех, кого человек пролистал.
func (r *Repo) ClearPasses(ctx context.Context, userID uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM passes WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("clear passes: %w", err)
	}
	return nil
}

// Respond создаёт отклик. Если второй уже откликнулся сам, это мэтч.
// changed ложно, когда отклик уже был и ничего не поменялось.
func (r *Repo) Respond(ctx context.Context, from, to uuid.UUID, message string) (state entity.State, changed bool, err error) {
	// Отказ недельной давности уступает место новому отклику.
	_, err = r.db.Exec(ctx, `DELETE FROM responses
		WHERE `+between+` AND matched_at IS NULL AND closed_at < now() - interval '7 days'`, from, to)
	if err != nil {
		return entity.StateNone, false, fmt.Errorf("forget an old refusal: %w", err)
	}

	var matched bool
	err = r.db.QueryRow(ctx, `
		INSERT INTO responses AS r (from_id, to_id, message) VALUES ($1, $2, nullif($3, ''))
		ON CONFLICT (least(from_id, to_id), greatest(from_id, to_id)) DO UPDATE
		SET matched_at = CASE WHEN r.from_id = $2 THEN coalesce(r.matched_at, now()) ELSE r.matched_at END
		WHERE r.closed_at IS NULL
		RETURNING matched_at IS NOT NULL, xmax = 0 OR coalesce(matched_at = now(), false)`,
		from, to, message).Scan(&matched, &changed)
	switch {
	case errors.Is(err, pgx.ErrNoRows): // отказ или удалённый мэтч
		return entity.StateNone, false, entity.ErrNotFound
	case err != nil:
		return entity.StateNone, false, fmt.Errorf("respond to %s: %w", to, err)
	case matched:
		return entity.StateMatch, changed, nil
	default:
		return entity.StateWaiting, changed, nil
	}
}

// Accept превращает отклик from → me в мэтч; false — такого отклика нет.
func (r *Repo) Accept(ctx context.Context, me, from uuid.UUID) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE responses SET matched_at = now()
		WHERE from_id = $2 AND to_id = $1 AND matched_at IS NULL AND closed_at IS NULL`, me, from)
	if err != nil {
		return false, fmt.Errorf("accept %s: %w", from, err)
	}
	return tag.RowsAffected() > 0, nil
}

// Close отказывает на отклик peer → me или удаляет мэтч. Строка остаётся: после
// отказа двое не видят друг друга неделю, после удалённого мэтча — никогда.
func (r *Repo) Close(ctx context.Context, me, peer uuid.UUID) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE responses SET closed_at = now()
		WHERE `+between+` AND closed_at IS NULL AND (to_id = $1 OR matched_at IS NOT NULL)`, me, peer)
	if err != nil {
		return false, fmt.Errorf("close the pair with %s: %w", peer, err)
	}
	return tag.RowsAffected() > 0, nil
}

// Withdraw забирает свой отклик без ответа. Человек вернётся в ленту через
// неделю, как после пропуска.
func (r *Repo) Withdraw(ctx context.Context, me, peer uuid.UUID) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		WITH gone AS (
			DELETE FROM responses WHERE from_id = $1 AND to_id = $2 AND matched_at IS NULL AND closed_at IS NULL
			RETURNING from_id, to_id
		)
		INSERT INTO passes (user_id, target_id) SELECT from_id, to_id FROM gone
		ON CONFLICT (user_id, target_id) DO UPDATE SET created_at = now()`, me, peer)
	if err != nil {
		return false, fmt.Errorf("withdraw the response to %s: %w", peer, err)
	}
	return tag.RowsAffected() > 0, nil
}

// Between возвращает живой отклик между двумя или ErrNotFound.
func (r *Repo) Between(ctx context.Context, a, b uuid.UUID) (entity.Response, error) {
	rows, err := r.db.Query(ctx, `SELECT `+columns+` FROM responses WHERE `+between+` AND closed_at IS NULL`, a, b)
	if err != nil {
		return entity.Response{}, fmt.Errorf("read the pair: %w", err)
	}
	resp, err := pgx.CollectExactlyOneRow(rows, scan)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return entity.Response{}, entity.ErrNotFound
	case err != nil:
		return entity.Response{}, fmt.Errorf("read the pair: %w", err)
	}
	return resp, nil
}

// List возвращает живые отклики и мэтчи человека, свежие сверху.
func (r *Repo) List(ctx context.Context, me uuid.UUID) ([]entity.Response, error) {
	rows, err := r.db.Query(ctx, `SELECT `+columns+` FROM responses
		WHERE $1 IN (from_id, to_id) AND closed_at IS NULL
		ORDER BY coalesce(matched_at, created_at) DESC`, me)
	if err != nil {
		return nil, fmt.Errorf("list responses: %w", err)
	}
	list, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, fmt.Errorf("list responses: %w", err)
	}
	return list, nil
}
