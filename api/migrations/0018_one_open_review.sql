-- +goose Up

DELETE FROM outbox a USING outbox b
WHERE a.type = 'review' AND a.done_at IS NULL AND b.type = 'review' AND b.done_at IS NULL
  AND a.user_id = b.user_id AND a.id < b.id;

CREATE UNIQUE INDEX outbox_open_review ON outbox (user_id) WHERE type = 'review' AND done_at IS NULL;

-- +goose Down

DROP INDEX outbox_open_review;
