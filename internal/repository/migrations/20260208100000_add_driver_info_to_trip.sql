-- +goose Up
-- +goose StatementBegin
ALTER TABLE trip
    ADD COLUMN "driver_email" text NOT NULL DEFAULT '',
    ADD COLUMN "driver_phone" text NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE trip
    DROP COLUMN IF EXISTS "driver_email",
    DROP COLUMN IF EXISTS "driver_phone";
-- +goose StatementEnd
