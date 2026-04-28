-- +goose Up
-- +goose StatementBegin
ALTER TABLE trip
    ALTER COLUMN price DROP NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE trip
    ALTER COLUMN price SET NOT NULL;
-- +goose StatementEnd
