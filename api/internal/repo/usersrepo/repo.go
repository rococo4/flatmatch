// Package usersrepo хранит людей вместе с их жильём и собирает ленту.
package usersrepo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"flatmatch/api/internal/entity"
)

type Repo struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

// userColumns читает человека из u и его жильё из h (LEFT JOIN).
const userColumns = `
	u.id, u.tg_id, u.name, coalesce(u.username, ''), coalesce(u.photo_key, ''),
	coalesce(u.gender, ''), coalesce(u.age, 0), u.mate, coalesce(u.about, ''),
	coalesce(u.smoking, ''), coalesce(u.pets, ''), coalesce(u.cleaning, ''),
	coalesce(u.guests, ''), coalesce(u.expenses, ''),
	u.look_for, u.okrugs, u.price_min, u.price_max,
	u.joined_at IS NOT NULL, u.shown, u.banned,
	h.kind, h.station, h.residents, h.photo_keys, h.area, h.free_from, h.rent, h.bills, h.deposit`

func scanUser(row pgx.Row) (entity.User, error) {
	var (
		u                        entity.User
		kind, station, residents *string
		rent                     *int
		h                        entity.Home
	)
	err := row.Scan(&u.ID, &u.TelegramID, &u.Name, &u.Username, &u.PhotoKey,
		&u.About.Gender, &u.About.Age, &u.About.Mate, &u.About.Text,
		&u.Life.Smoking, &u.Life.Pets, &u.Life.Cleaning, &u.Life.Guests, &u.Life.Expenses,
		&u.Search.LookFor, &u.Search.Okrugs, &u.Search.PriceMin, &u.Search.PriceMax,
		&u.Joined, &u.Shown, &u.Banned,
		&kind, &station, &residents, &h.PhotoKeys, &h.Area, &h.FreeFrom, &rent, &h.Bills, &h.Deposit)
	if err != nil {
		return entity.User{}, err
	}
	if kind != nil {
		h.Kind, h.Station, h.Rent = *kind, *station, *rent
		if residents != nil {
			h.Residents = *residents
		}
		u.Home = &h
	}
	return u, nil
}

// Seen находит или создаёт человека по Telegram и отмечает, что он здесь.
func (r *Repo) Seen(ctx context.Context, tgID int64, name, username string) (entity.User, error) {
	u, err := scanUser(r.db.QueryRow(ctx, `
		WITH u AS (
			INSERT INTO users (tg_id, name, username) VALUES ($1, $2, nullif($3, ''))
			ON CONFLICT (tg_id) DO UPDATE
			SET name = excluded.name, username = excluded.username, seen_at = now()
			RETURNING *
		)
		SELECT `+userColumns+` FROM u LEFT JOIN homes h ON h.user_id = u.id`, tgID, name, username))
	if err != nil {
		return entity.User{}, fmt.Errorf("find or create user tg:%d: %w", tgID, err)
	}
	return u, nil
}

func (r *Repo) ByID(ctx context.Context, id uuid.UUID) (entity.User, error) {
	return r.one(ctx, "u.id = $1", id)
}

func (r *Repo) ByTelegramID(ctx context.Context, tgID int64) (entity.User, error) {
	return r.one(ctx, "u.tg_id = $1", tgID)
}

// ByIDs читает сразу нескольких, забаненных пропускает.
func (r *Repo) ByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]entity.User, error) {
	rows, err := r.db.Query(ctx, "SELECT "+userColumns+`
		FROM users u LEFT JOIN homes h ON h.user_id = u.id WHERE u.id = ANY($1) AND NOT u.banned`, ids)
	if err != nil {
		return nil, fmt.Errorf("read users: %w", err)
	}
	people, err := collect(rows)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]entity.User, len(people))
	for _, u := range people {
		out[u.ID] = u
	}
	return out, nil
}

func (r *Repo) one(ctx context.Context, where string, args ...any) (entity.User, error) {
	u, err := scanUser(r.db.QueryRow(ctx,
		"SELECT "+userColumns+" FROM users u LEFT JOIN homes h ON h.user_id = u.id WHERE "+where, args...))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return entity.User{}, entity.ErrNotFound
	case err != nil:
		return entity.User{}, fmt.Errorf("read user: %w", err)
	}
	return u, nil
}

// SaveAbout сохраняет «О тебе»; первое сохранение открывает карточку другим.
func (r *Repo) SaveAbout(ctx context.Context, id uuid.UUID, a entity.About) error {
	return r.update(ctx, id, `gender = $2, age = $3, mate = $4, about = $5, joined_at = coalesce(joined_at, now())`,
		a.Gender, a.Age, a.Mate, a.Text)
}

func (r *Repo) SavePhoto(ctx context.Context, id uuid.UUID, key string) error {
	return r.update(ctx, id, `photo_key = $2`, key)
}

func (r *Repo) SaveLife(ctx context.Context, id uuid.UUID, l entity.Life) error {
	return r.update(ctx, id, `smoking = nullif($2, ''), pets = nullif($3, ''), cleaning = nullif($4, ''),
		guests = nullif($5, ''), expenses = nullif($6, '')`,
		l.Smoking, l.Pets, l.Cleaning, l.Guests, l.Expenses)
}

func (r *Repo) SaveSearch(ctx context.Context, id uuid.UUID, s entity.Search) error {
	return r.update(ctx, id, `look_for = $2, okrugs = $3, price_min = $4, price_max = $5`,
		s.LookFor, notNil(s.Okrugs), s.PriceMin, s.PriceMax)
}

func (r *Repo) SaveShown(ctx context.Context, id uuid.UUID, shown bool) error {
	return r.update(ctx, id, `shown = $2, seen_at = now()`, shown)
}

func (r *Repo) SaveBanned(ctx context.Context, id uuid.UUID, banned bool) error {
	return r.update(ctx, id, `banned = $2`, banned)
}

func (r *Repo) SavePushBlocked(ctx context.Context, id uuid.UUID, blocked bool) error {
	return r.update(ctx, id, `push_blocked = $2`, blocked)
}

// SaveSource запоминает, откуда человек пришёл. Побеждает первый источник.
func (r *Repo) SaveSource(ctx context.Context, id uuid.UUID, source string) error {
	return r.update(ctx, id, `source = coalesce(source, $2)`, source)
}

func (r *Repo) update(ctx context.Context, id uuid.UUID, set string, args ...any) error {
	tag, err := r.db.Exec(ctx, "UPDATE users SET "+set+" WHERE id = $1", append([]any{id}, args...)...)
	if err != nil {
		return fmt.Errorf("update user %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return entity.ErrNotFound
	}
	return nil
}

// SaveHome создаёт или заменяет жильё; added — раньше его не было.
func (r *Repo) SaveHome(ctx context.Context, id uuid.UUID, h entity.Home) (added bool, err error) {
	err = r.db.QueryRow(ctx, `
		INSERT INTO homes (user_id, kind, station, residents, photo_keys, area, free_from, rent, bills, deposit)
		VALUES ($1, $2, $3, nullif($4, ''), $5, $6, $7, $8, $9, $10)
		ON CONFLICT (user_id) DO UPDATE SET
			kind = excluded.kind, station = excluded.station, residents = excluded.residents,
			photo_keys = excluded.photo_keys, area = excluded.area, free_from = excluded.free_from,
			rent = excluded.rent, bills = excluded.bills, deposit = excluded.deposit
		RETURNING xmax = 0`,
		id, h.Kind, h.Station, h.Residents, notNil(h.PhotoKeys), h.Area, h.FreeFrom, h.Rent, h.Bills, h.Deposit).Scan(&added)
	if err != nil {
		return false, fmt.Errorf("save home of %s: %w", id, err)
	}
	return added, nil
}

func (r *Repo) DeleteHome(ctx context.Context, id uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM homes WHERE user_id = $1`, id); err != nil {
		return fmt.Errorf("delete home of %s: %w", id, err)
	}
	return nil
}

// listed — карточка участвует в поиске.
var listed = fmt.Sprintf(`u.joined_at IS NOT NULL AND u.shown AND NOT u.banned
	AND u.seen_at > now() - interval '%d days'`, entity.HideAfterDays)

// suits — двое подходят друг другу по полу соседа. $2 — пол, $3 — кого ищет.
const suits = `u.id <> $1 AND u.mate IN ('any', $2) AND $3 IN ('any', u.gender)`

// unpaired — между ними нет ни отклика, ни свежего отказа, ни удалённого мэтча.
const unpaired = `NOT EXISTS (SELECT 1 FROM responses r WHERE (r.from_id, r.to_id) IN (($1, u.id), (u.id, $1))
	AND NOT (r.matched_at IS NULL AND coalesce(r.closed_at < now() - interval '7 days', false)))`

// Listed говорит, может ли viewer видеть карточку id вне зависимости от фильтров.
func (r *Repo) Listed(ctx context.Context, viewer entity.User, id uuid.UUID) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users u WHERE "+
		strings.Join([]string{listed, suits, unpaired, "u.id = $4"}, " AND ")+")",
		viewer.ID, viewer.About.Gender, viewer.About.Mate, id).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("check whether %s is listed: %w", id, err)
	}
	return ok, nil
}

// Feed возвращает людей под фильтры смотрящего. Сначала те, кому подходит он сам:
// у одного есть жильё, второй ищет, и совпали округ с ценой.
func (r *Repo) Feed(ctx context.Context, v entity.User, q entity.FeedQuery) ([]entity.User, error) {
	var myCost *int
	if v.Home != nil {
		cost := v.Home.Cost()
		myCost = &cost
	}

	where := []string{listed, suits, unpaired,
		`($13 OR NOT EXISTS (SELECT 1 FROM passes p WHERE p.user_id = $1 AND p.target_id = u.id
			AND p.created_at > now() - interval '7 days'))`,
		`($4 = 'all' OR ($4 = 'home') = (h.user_id IS NOT NULL))`,
		`($5::text[] = '{}' OR CASE WHEN h.user_id IS NULL
			THEN u.okrugs = '{}' OR u.okrugs && $5 ELSE h.station = ANY($6::text[]) END)`,
		`($7::int IS NULL OR coalesce(h.rent + coalesce(h.bills, 0), u.price_max, $7) >= $7)`,
		`($8::int IS NULL OR coalesce(h.rent + coalesce(h.bills, 0), u.price_min, 0) <= $8)`,
		`greatest(u.joined_at, h.created_at) > $11`,
	}
	const rank = `CASE
		WHEN h.user_id IS NOT NULL THEN CASE WHEN $9::int IS NULL THEN 2 ELSE 0 END
		WHEN $9::int IS NULL THEN 1
		WHEN (u.okrugs = '{}' OR u.okrugs && $10::text[])
			AND $9 BETWEEN coalesce(u.price_min, 0) AND coalesce(u.price_max, $9) THEN 2
		ELSE 1 END`

	rows, err := r.db.Query(ctx, "SELECT "+userColumns+`
		FROM users u LEFT JOIN homes h ON h.user_id = u.id
		WHERE `+strings.Join(where, "\n AND ")+`
		ORDER BY `+rank+` DESC, greatest(u.joined_at, h.created_at) DESC, u.id
		LIMIT $12`,
		v.ID, v.About.Gender, v.About.Mate,
		v.Search.LookFor, notNil(v.Search.Okrugs), notNil(q.Stations), v.Search.PriceMin, v.Search.PriceMax,
		myCost, notNil(q.Okrugs), q.Since, q.Limit, q.Skipped)
	if err != nil {
		return nil, fmt.Errorf("read the feed: %w", err)
	}
	return collect(rows)
}

// Away возвращает тех, кому пора показать нового человека: в приложении не были
// сутки и за эти сутки бот никого не предлагал. Вместе с временем захода.
func (r *Repo) Away(ctx context.Context) (map[uuid.UUID]time.Time, error) {
	rows, err := r.db.Query(ctx, `
		SELECT u.id, u.seen_at FROM users u
		WHERE `+listed+` AND NOT u.push_blocked AND u.seen_at < now() - interval '1 day'
		  AND NOT EXISTS (SELECT 1 FROM outbox o WHERE o.user_id = u.id AND o.type = 'new_person'
			AND o.created_at > now() - interval '1 day')`)
	if err != nil {
		return nil, fmt.Errorf("find who has been away: %w", err)
	}
	away := map[uuid.UUID]time.Time{}
	var (
		id   uuid.UUID
		seen time.Time
	)
	if _, err := pgx.ForEachRow(rows, []any{&id, &seen}, func() error { away[id] = seen; return nil }); err != nil {
		return nil, fmt.Errorf("find who has been away: %w", err)
	}
	return away, nil
}

func collect(rows pgx.Rows) ([]entity.User, error) {
	people, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (entity.User, error) { return scanUser(row) })
	if err != nil {
		return nil, fmt.Errorf("read users: %w", err)
	}
	return people, nil
}

func notNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
