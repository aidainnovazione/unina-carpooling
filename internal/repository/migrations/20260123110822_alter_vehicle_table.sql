-- +goose Up
-- +goose StatementBegin
ALTER TABLE vehicle
    ALTER COLUMN license_plate DROP NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE vehicle
    ALTER COLUMN license_plate SET NOT NULL;
-- +goose StatementEnd
