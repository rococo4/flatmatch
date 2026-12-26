-- +goose Up

DELETE FROM outbox WHERE type NOT IN ('response', 'matched', 'review');

ALTER TABLE outbox
    DROP CONSTRAINT outbox_type_check,
    ADD CONSTRAINT outbox_type_check CHECK (type IN ('response', 'matched', 'review'));

DROP INDEX outbox_user;

-- +goose Down

CREATE INDEX outbox_user ON outbox (user_id, type, created_at);

ALTER TABLE outbox
    DROP CONSTRAINT outbox_type_check,
    ADD CONSTRAINT outbox_type_check CHECK (type IN ('first_response', 'response', 'matched', 'home_added',
                                                     'new_person', 'still_searching', 'review'));
