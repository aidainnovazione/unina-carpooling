-- +goose Up
-- +goose StatementBegin
CREATE TABLE trip_status_update (
    -- primary key
    "id" text PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- trip reference
    "trip_id" text NOT NULL,
    "tenant" text NOT NULL,
    
    -- status update details
    "status" text NOT NULL, -- 'departed', 'arrived_origin', 'arrived_stop', 'arrived_destination', 'delay'
    "stop_index" int, -- nullable, used when status is 'arrived_stop'
    "delay_minutes" int, -- nullable, used when status is 'delay' (ritardo in minuti)
    "location_lat" double precision,
    "location_lon" double precision,
    "note" text,
    
    -- record date trackers
    "created_at" timestamp with time zone DEFAULT now(),
    
    -- foreign keys
    FOREIGN KEY ("trip_id") REFERENCES "trip"(id)
);

CREATE INDEX idx_trip_status_update_trip_id ON trip_status_update(trip_id);
CREATE INDEX idx_trip_status_update_created_at ON trip_status_update(created_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS "trip_status_update";
-- +goose StatementEnd
