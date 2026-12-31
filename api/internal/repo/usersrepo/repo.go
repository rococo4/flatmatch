package usersrepo

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"flatmatch/api/internal/entity"
)

const userColumns = `
	u.id, u.tg_id, u.name, coalesce(u.username, ''), coalesce(u.photo_key, ''),
	coalesce(u.gender, ''), coalesce(u.age, 0), u.mate, coalesce(u.about, ''),
	coalesce(u.smoking, ''), coalesce(u.pets, ''), coalesce(u.cleaning, ''),
	coalesce(u.guests, ''), coalesce(u.expenses, ''),
	u.okrugs, u.price_min, u.price_max,
	u.look_for, u.filter_okrugs, u.filter_price_min, u.filter_price_max,
	u.joined_at IS NOT NULL, u.shown, u.banned,
	h.kind, h.station, h.residents, h.photo_keys, h.area, h.free_from, h.rent, h.bills, h.deposit`

const cost = `h.rent + coalesce(h.bills, 0)`

const unpaired = `NOT EXISTS (SELECT 1 FROM responses r WHERE (r.from_id, r.to_id) IN (($1, u.id), (u.id, $1))
	AND NOT (r.matched_at IS NULL AND coalesce(r.closed_at < now() - interval '7 days', false)))`

type Repo struct{ db *pgxpool.Pool }

var (
	listed = listedAs("u")
	suits  = suitsTo("$1", "$2", "$3")
)

func New(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

func (r *Repo) Seen(ctx context.Context, tgID int64, name, username string) (entity.User, error) {
	u, err := scanUser(r.db.QueryRow(ctx, `
		WITH old AS (SELECT name FROM users WHERE tg_id = $1), u AS (
			INSERT INTO users (tg_id, name, username) VALUES ($1, $2, nullif($3, ''))
			ON CONFLICT (tg_id) DO UPDATE
			SET name = excluded.name, username = excluded.username, seen_at = now(), push_blocked = false
			RETURNING *
		), visited AS (
			INSERT INTO visits (user_id) SELECT id FROM u ON CONFLICT DO NOTHING
		), renamed AS (
			INSERT INTO outbox (user_id, type) SELECT u.id, 'review' FROM u, old
			WHERE old.name <> u.name AND u.joined_at IS NOT NULL
			ON CONFLICT (user_id) WHERE type = 'review' AND done_at IS NULL DO UPDATE SET id = DEFAULT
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

func (r *Repo) SaveWish(ctx context.Context, id uuid.UUID, w entity.Wish) error {
	return r.update(ctx, id, `okrugs = $2, price_min = $3, price_max = $4`, notNil(w.Okrugs), w.PriceMin, w.PriceMax)
}

func (r *Repo) SaveFilters(ctx context.Context, id uuid.UUID, f entity.Filters) error {
	return r.update(ctx, id, `look_for = $2, filter_okrugs = $3, filter_price_min = $4, filter_price_max = $5`,
		f.LookFor, notNil(f.Okrugs), f.PriceMin, f.PriceMax)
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

func (r *Repo) SaveSource(ctx context.Context, id uuid.UUID, source string) error {
	return r.update(ctx, id, `source = CASE WHEN joined_at IS NULL THEN coalesce(source, $2) ELSE source END`, source)
}

func (r *Repo) SaveHome(ctx context.Context, id uuid.UUID, h entity.Home) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO homes (user_id, kind, station, residents, photo_keys, area, free_from, rent, bills, deposit)
		VALUES ($1, $2, $3, nullif($4, ''), $5, $6, $7, $8, $9, $10)
		ON CONFLICT (user_id) DO UPDATE SET
			kind = excluded.kind, station = excluded.station, residents = excluded.residents,
			photo_keys = excluded.photo_keys, area = excluded.area, free_from = excluded.free_from,
			rent = excluded.rent, bills = excluded.bills, deposit = excluded.deposit`,
		id, h.Kind, h.Station, h.Residents, notNil(h.PhotoKeys), h.Area, h.FreeFrom, h.Rent, h.Bills, h.Deposit)
	if err != nil {
		return fmt.Errorf("save home of %s: %w", id, err)
	}
	return nil
}

func (r *Repo) DeleteHome(ctx context.Context, id uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM homes WHERE user_id = $1`, id); err != nil {
		return fmt.Errorf("delete home of %s: %w", id, err)
	}
	return nil
}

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

func (r *Repo) Feed(ctx context.Context, v entity.User, q entity.FeedQuery) ([]entity.User, error) {
	var myCost *int
	if v.Home != nil {
		cost := v.Home.Cost()
		myCost = &cost
	}

	where := []string{listed, suits, unpaired,
		`($12 OR NOT EXISTS (SELECT 1 FROM passes p WHERE p.user_id = $1 AND p.target_id = u.id
			AND p.created_at > now() - interval '7 days'))`,
		`($4 = 'all' OR ($4 = 'home') = (h.user_id IS NOT NULL))`,
		`($5::text[] = '{}' OR CASE WHEN h.user_id IS NULL
			THEN u.okrugs = '{}' OR u.okrugs && $5 ELSE h.station = ANY($6::text[]) END)`,
		`($7::int IS NULL OR coalesce(` + cost + `, u.price_max, $7) >= $7)`,
		`($8::int IS NULL OR coalesce(` + cost + `, u.price_min, 0) <= $8)`,
	}
	const rank = `CASE
		WHEN $9::int IS NULL THEN CASE
			WHEN ($13::text[] = '{}' OR h.station = ANY($14::text[]))
				AND ` + cost + ` BETWEEN coalesce($15::int, 0) AND coalesce($16::int, ` + cost + `) THEN 2
			ELSE 1 END
		WHEN h.user_id IS NOT NULL THEN 0
		WHEN (u.okrugs = '{}' OR u.okrugs && $10::text[])
			AND $9 BETWEEN coalesce(u.price_min, 0) AND coalesce(u.price_max, $9) THEN 2
		ELSE 1 END`

	rows, err := r.db.Query(ctx, "SELECT "+userColumns+`
		FROM users u LEFT JOIN homes h ON h.user_id = u.id
		WHERE `+strings.Join(where, "\n AND ")+`
		ORDER BY `+rank+` DESC, greatest(u.joined_at, h.created_at) DESC, u.id
		LIMIT $11`,
		v.ID, v.About.Gender, v.About.Mate,
		v.Filters.LookFor, notNil(v.Filters.Okrugs), notNil(q.FilterStations), v.Filters.PriceMin, v.Filters.PriceMax,
		myCost, notNil(q.HomeOkrugs), q.Limit, q.Skipped,
		notNil(v.Wish.Okrugs), notNil(q.WishStations), v.Wish.PriceMin, v.Wish.PriceMax)
	if err != nil {
		return nil, fmt.Errorf("read the feed: %w", err)
	}
	return collect(rows)
}

func (r *Repo) Crowd(ctx context.Context) (visible int, choice float64, err error) {
	err = r.db.QueryRow(ctx, `
		SELECT count(*), coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY fits), 0) FROM (
			SELECT (SELECT count(*) FROM users u WHERE `+listed+` AND `+suitsTo("v.id", "v.gender", "v.mate")+`) AS fits
			FROM users v WHERE `+listedAs("v")+`
		) AS crowd`).Scan(&visible, &choice)
	if err != nil {
		return 0, 0, fmt.Errorf("count visible people: %w", err)
	}
	return visible, choice, nil
}

func listedAs(user string) string {
	return fmt.Sprintf(`%[1]s.joined_at IS NOT NULL AND %[1]s.shown AND NOT %[1]s.banned
		AND %[1]s.seen_at > now() - interval '%[2]d days'`, user, entity.HideAfterDays)
}

func suitsTo(id, gender, mate string) string {
	return fmt.Sprintf(`u.id <> %s AND u.mate IN ('any', %s) AND %s IN ('any', u.gender)`, id, gender, mate)
}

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
		&u.Wish.Okrugs, &u.Wish.PriceMin, &u.Wish.PriceMax,
		&u.Filters.LookFor, &u.Filters.Okrugs, &u.Filters.PriceMin, &u.Filters.PriceMax,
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
