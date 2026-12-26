-- +goose Up

-- Схема начинается с чистого листа: модель поисков, зон, точек и пулов удалена
-- вместе с миграциями 0001–0013. На базе со старой схемой эта миграция упадёт
-- на первой же таблице, и api не поднимется: такую базу создают заново.

CREATE TABLE users (
    id       uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tg_id    bigint NOT NULL UNIQUE,
    name     text   NOT NULL,
    username text   NULL,
    source   text   NULL,

    -- «О тебе»
    photo_key text     NULL,
    gender    text     NULL CHECK (gender IN ('male', 'female')),
    age       smallint NULL CHECK (age BETWEEN 18 AND 99),
    mate      text     NOT NULL DEFAULT 'any' CHECK (mate IN ('any', 'male', 'female')),
    about     text     NULL CHECK (char_length(about) BETWEEN 1 AND 300),

    -- Быт: каждый ответ по желанию
    smoking  text NULL CHECK (smoking IN ('no', 'outside', 'home')),
    pets     text NULL CHECK (pets IN ('have', 'fine', 'allergy')),
    cleaning text NULL CHECK (cleaning IN ('at_once', 'schedule', 'as_it_goes')),
    guests   text NULL CHECK (guests IN ('quiet', 'sometimes', 'often')),
    expenses text NULL CHECK (expenses IN ('equally', 'receipts', 'separate')),

    -- «Что ищешь»: фильтры, они же видны в карточке. Пусто — неважно
    look_for  text   NOT NULL DEFAULT 'all' CHECK (look_for IN ('all', 'home', 'people')),
    okrugs    text[] NOT NULL DEFAULT '{}'
              CHECK (okrugs <@ ARRAY['ЦАО', 'САО', 'СВАО', 'ВАО', 'ЮВАО', 'ЮАО',
                                     'ЮЗАО', 'ЗАО', 'СЗАО', 'ЗелАО', 'НАО', 'ТАО']),
    price_min int    NULL CHECK (price_min >= 0),
    price_max int    NULL CHECK (price_max > 0),

    joined_at    timestamptz NULL, -- анкета заполнена впервые
    shown        boolean     NOT NULL DEFAULT true,
    banned       boolean     NOT NULL DEFAULT false,
    push_blocked boolean     NOT NULL DEFAULT false,
    seen_at      timestamptz NOT NULL DEFAULT now(),
    created_at   timestamptz NOT NULL DEFAULT now(), -- открыл впервые: для счёта «открыли → заполнили»

    CHECK (price_min <= price_max),
    CHECK (joined_at IS NULL OR num_nulls(photo_key, gender, age, about) = 0)
);

-- Жильё одно на человека. Есть строка — статус «Есть жильё», нет — «Ищет жильё».
CREATE TABLE homes (
    user_id    uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    kind       text   NOT NULL CHECK (kind IN ('room', 'flat')),
    station    text   NOT NULL,
    residents  text   NULL CHECK (char_length(residents) BETWEEN 1 AND 60),
    photo_keys text[] NOT NULL DEFAULT '{}' CHECK (cardinality(photo_keys) <= 10),
    area       int    NULL CHECK (area BETWEEN 1 AND 1000),
    free_from  date   NULL,
    rent       int    NOT NULL CHECK (rent BETWEEN 1 AND 1000000),
    bills      int    NULL CHECK (bills BETWEEN 0 AND 1000000),
    deposit    int    NULL CHECK (deposit BETWEEN 0 AND 1000000),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Одна строка на пару. Состояние выражено датами:
--   ждёт ответа — обе пусты; мэтч — только matched_at;
--   отказ — только closed_at; удалённый мэтч — обе заполнены.
-- Отказ действует неделю, потом строки как будто нет. Удалённый мэтч — навсегда.
CREATE TABLE responses (
    from_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    to_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    message    text NULL CHECK (char_length(message) BETWEEN 1 AND 500),
    created_at timestamptz NOT NULL DEFAULT now(),
    matched_at timestamptz NULL,
    closed_at  timestamptz NULL,
    PRIMARY KEY (from_id, to_id),
    CHECK (from_id <> to_id)
);
CREATE UNIQUE INDEX responses_pair ON responses (least(from_id, to_id), greatest(from_id, to_id));
CREATE INDEX responses_to ON responses (to_id);

CREATE TABLE passes (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    target_id  uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, target_id)
);

-- Очередь сообщений бота. Текст собирается при отправке, здесь только повод.
CREATE TABLE outbox (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type       text NOT NULL CHECK (type IN ('first_response', 'response', 'matched', 'home_added',
                                             'new_person', 'still_searching', 'review')),
    peer_id    uuid NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    done_at    timestamptz NULL -- отправлено или больше не нужно
);
CREATE INDEX outbox_pending ON outbox (id) WHERE done_at IS NULL;
CREATE INDEX outbox_user ON outbox (user_id, type, created_at);

-- +goose Down

DROP TABLE outbox, passes, responses, homes, users;
