-- +goose Up
-- +goose StatementBegin
CREATE TABLE trip_series (
    "id" text PRIMARY KEY DEFAULT gen_random_uuid(),
    "driver_username" text NOT NULL,
    "tenant" text NOT NULL,
    "frequency" text NOT NULL,
    "interval" integer NOT NULL,
    "week_days" integer[],
    "monthly_mode" text,
    "month_day" integer,
    "nth_week" integer,
    "nth_weekday" integer,
    "until_date" timestamp with time zone NOT NULL,
    "time_zone" text NOT NULL,
    "created_at" timestamp with time zone DEFAULT now(),
    "updated_at" timestamp with time zone DEFAULT now()
);

ALTER TABLE trip
    ADD COLUMN "recurrence_series_id" text,
    ADD COLUMN "recurrence_local_date" date,
    ADD COLUMN "is_recurrence_exception" boolean NOT NULL DEFAULT false;

ALTER TABLE trip
    ADD CONSTRAINT trip_recurrence_series_fk
    FOREIGN KEY ("recurrence_series_id") REFERENCES trip_series(id) ON DELETE SET NULL;

CREATE INDEX idx_trip_recurrence_series ON trip ("tenant", "recurrence_series_id");
CREATE INDEX idx_trip_recurrence_local_date ON trip ("tenant", "recurrence_series_id", "recurrence_local_date");
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_trip_recurrence_local_date;
DROP INDEX IF EXISTS idx_trip_recurrence_series;

ALTER TABLE trip DROP CONSTRAINT IF EXISTS trip_recurrence_series_fk;
ALTER TABLE trip
    DROP COLUMN IF EXISTS "is_recurrence_exception",
    DROP COLUMN IF EXISTS "recurrence_local_date",
    DROP COLUMN IF EXISTS "recurrence_series_id";

DROP TABLE IF EXISTS trip_series;
-- +goose StatementEnd
