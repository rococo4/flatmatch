-- +goose Up

ALTER TABLE users
    DROP CONSTRAINT users_pets_check,
    DROP CONSTRAINT users_cleaning_check,
    DROP CONSTRAINT users_guests_check,
    DROP CONSTRAINT users_expenses_check;

UPDATE users SET pets = 'against' WHERE pets = 'allergy';
UPDATE users SET cleaning = 'tidy' WHERE cleaning = 'at_once';
UPDATE users SET guests = 'none' WHERE guests = 'quiet';
UPDATE users SET expenses = 'agreed' WHERE expenses = 'separate';

ALTER TABLE users
    ADD CONSTRAINT users_pets_check CHECK (pets IN ('have', 'fine', 'against')),
    ADD CONSTRAINT users_cleaning_check CHECK (cleaning IN ('tidy', 'schedule', 'as_it_goes')),
    ADD CONSTRAINT users_guests_check CHECK (guests IN ('none', 'sometimes', 'often')),
    ADD CONSTRAINT users_expenses_check CHECK (expenses IN ('equally', 'receipts', 'agreed'));

-- +goose Down

ALTER TABLE users
    DROP CONSTRAINT users_pets_check,
    DROP CONSTRAINT users_cleaning_check,
    DROP CONSTRAINT users_guests_check,
    DROP CONSTRAINT users_expenses_check;

UPDATE users SET pets = 'allergy' WHERE pets = 'against';
UPDATE users SET cleaning = 'at_once' WHERE cleaning = 'tidy';
UPDATE users SET guests = 'quiet' WHERE guests = 'none';
UPDATE users SET expenses = 'separate' WHERE expenses = 'agreed';

ALTER TABLE users
    ADD CONSTRAINT users_pets_check CHECK (pets IN ('have', 'fine', 'allergy')),
    ADD CONSTRAINT users_cleaning_check CHECK (cleaning IN ('at_once', 'schedule', 'as_it_goes')),
    ADD CONSTRAINT users_guests_check CHECK (guests IN ('quiet', 'sometimes', 'often')),
    ADD CONSTRAINT users_expenses_check CHECK (expenses IN ('equally', 'receipts', 'separate'));
