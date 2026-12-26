-- +goose Up

ALTER TABLE users
    ADD COLUMN filter_okrugs text[] NOT NULL DEFAULT '{}'
        CHECK (filter_okrugs <@ ARRAY['ЦАО', 'САО', 'СВАО', 'ВАО', 'ЮВАО', 'ЮАО',
                                      'ЮЗАО', 'ЗАО', 'СЗАО', 'ЗелАО', 'НАО', 'ТАО']),
    ADD COLUMN filter_price_min int NULL CHECK (filter_price_min >= 0),
    ADD COLUMN filter_price_max int NULL CHECK (filter_price_max > 0),
    ADD CHECK (filter_price_min <= filter_price_max);

UPDATE users SET filter_okrugs = okrugs, filter_price_min = price_min, filter_price_max = price_max;

-- +goose Down

ALTER TABLE users
    DROP COLUMN filter_okrugs,
    DROP COLUMN filter_price_min,
    DROP COLUMN filter_price_max;
