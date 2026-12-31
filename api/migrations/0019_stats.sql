-- +goose Up

CREATE TABLE swipes (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    side       text        NOT NULL CHECK (side IN ('left', 'right')),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX swipes_created ON swipes (created_at);

INSERT INTO swipes (user_id, side, created_at)
SELECT user_id, 'left', created_at FROM passes
UNION ALL
SELECT from_id, 'right', created_at FROM responses;

CREATE TABLE visits (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day     date NOT NULL DEFAULT (now() AT TIME ZONE 'Europe/Moscow')::date,
    PRIMARY KEY (user_id, day)
);

INSERT INTO visits (user_id, day)
SELECT id, (created_at AT TIME ZONE 'Europe/Moscow')::date FROM users
UNION
SELECT id, (seen_at AT TIME ZONE 'Europe/Moscow')::date FROM users;

CREATE SCHEMA stats;

CREATE VIEW stats.people AS
SELECT md5(u.id::text) AS person, u.created_at, u.joined_at, u.seen_at, coalesce(u.source, 'сам') AS source,
       u.gender, u.mate, u.shown, u.banned, h.user_id IS NOT NULL AS has_home,
       num_nonnulls(u.smoking, u.pets, u.cleaning, u.guests, u.expenses) AS life_answers
FROM users u LEFT JOIN homes h ON h.user_id = u.id;

CREATE VIEW stats.swipes AS
SELECT md5(user_id::text) AS person, side, created_at FROM swipes;

CREATE VIEW stats.visits AS
SELECT md5(user_id::text) AS person, day FROM visits;

CREATE VIEW stats.responses AS
SELECT md5(from_id::text) AS from_person, md5(to_id::text) AS to_person, created_at, matched_at, closed_at,
       message IS NOT NULL AS has_message
FROM responses;

CREATE VIEW stats.messages AS
SELECT o.type, o.created_at, o.done_at, NOT u.push_blocked AS reachable
FROM outbox o JOIN users u ON u.id = o.user_id;

-- +goose Down

DROP SCHEMA stats CASCADE;
DROP TABLE visits, swipes;
