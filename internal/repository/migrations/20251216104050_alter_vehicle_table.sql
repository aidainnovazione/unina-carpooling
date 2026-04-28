-- +goose Up
-- +goose StatementBegin
ALTER TABLE "vehicle"
    ALTER COLUMN "make" DROP NOT NULL,
    ALTER COLUMN "model" DROP NOT NULL,
    ALTER COLUMN "year" DROP NOT NULL,
    ALTER COLUMN "color" DROP NOT NULL,
    ALTER COLUMN "ac" DROP NOT NULL;
-- +goose StatementEnd


-- +goose Down
-- +goose StatementBegin
ALTER TABLE "vehicle"
    ALTER COLUMN "make" SET NOT NULL,
    ALTER COLUMN "model" SET NOT NULL,
    ALTER COLUMN "year" SET NOT NULL,
    ALTER COLUMN "color" SET NOT NULL,
    ALTER COLUMN "ac" SET NOT NULL;
-- +goose StatementEnd
