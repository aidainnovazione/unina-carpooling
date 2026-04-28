-- name: GetTrip :one
SELECT * FROM trip
WHERE id = @id
AND tenant = @tenant;

-- name: GetTripSeries :one
SELECT * FROM trip_series
WHERE id = @id
AND tenant = @tenant;

-- name: GetUserTripsWithVehicle :many
SELECT sqlc.embed(trip), sqlc.embed(vehicle)
FROM trip
LEFT JOIN vehicle ON trip.vehicle_id = vehicle.id AND trip.tenant = vehicle.tenant
WHERE driver_username = @driver_username
  AND trip.tenant = @tenant
  AND trip.status != 'CANCELLED'
ORDER BY trip.departure_date ASC;

-- name: GetUserTripsHistoryWithVehicle :many
SELECT sqlc.embed(trip), sqlc.embed(vehicle)
FROM trip
LEFT JOIN vehicle ON trip.vehicle_id = vehicle.id AND trip.tenant = vehicle.tenant
WHERE driver_username = @driver_username
  AND trip.tenant = @tenant
  AND trip.status = 'COMPLETED'
ORDER BY trip.departure_date DESC;

-- name: GetTenantTripsWithVehicle :many
SELECT sqlc.embed(trip), sqlc.embed(vehicle)
FROM trip
LEFT JOIN vehicle ON trip.vehicle_id = vehicle.id AND trip.tenant = vehicle.tenant
WHERE trip.tenant = @tenant;

-- name: CreateTrip :one
INSERT INTO trip ("from_lat", "from_lon", "from_display_name", "to_lat", "to_lon", "to_display_name", "departure_date", "arrival_date", "status", "driver_username", "tenant", "vehicle_id", "available_seats", "price", "intermediate_stops", "rules", "recurrence_series_id", "recurrence_local_date", "is_recurrence_exception")
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
RETURNING *;

-- name: CreateTripSeries :one
INSERT INTO trip_series ("driver_username", "tenant", "frequency", "interval", "week_days", "monthly_mode", "month_day", "nth_week", "nth_weekday", "until_date", "time_zone")
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: UpdateTrip :one
UPDATE trip
SET "from_lat" = $2, "from_lon" = $3, "from_display_name" = $4, "to_lat" = $5, "to_lon" = $6, "to_display_name" = $7, "departure_date" = $8, "arrival_date" = $9, "status" = $10, "driver_username" = $11, "tenant" = $12, "vehicle_id" = $13, "available_seats" = $14, "price" = $15, "intermediate_stops" = $16, "rules" = $17, "recurrence_series_id" = $18, "recurrence_local_date" = $19, "is_recurrence_exception" = $20, "updated_at" = now()
WHERE id = $1
RETURNING *;

-- name: UpdateTripSeries :one
UPDATE trip_series
SET "frequency" = $2, "interval" = $3, "week_days" = $4, "monthly_mode" = $5, "month_day" = $6, "nth_week" = $7, "nth_weekday" = $8, "until_date" = $9, "time_zone" = $10, "updated_at" = now()
WHERE id = $1
RETURNING *;

-- name: DeleteTrip :one
DELETE FROM trip
WHERE id = @id
AND driver_username = @driver_username
AND tenant = @tenant
RETURNING *;

-- name: GetTripsBySeries :many
SELECT * FROM trip
WHERE recurrence_series_id = @recurrence_series_id
AND tenant = @tenant
AND driver_username = @driver_username
ORDER BY departure_date ASC;

-- name: GetTripsBySeriesFromDate :many
SELECT * FROM trip
WHERE recurrence_series_id = @recurrence_series_id
AND tenant = @tenant
AND driver_username = @driver_username
AND recurrence_local_date >= @recurrence_local_date
ORDER BY departure_date ASC;

-- name: SearchTrips :many
WITH
booked_seats AS (
    SELECT
        trip_id,
        SUM(booked_seats) AS total_booked_seats
    FROM book
    WHERE status = 'CONFIRMED'
    GROUP BY trip_id
),
available_trips AS (
    SELECT
        t.*,
        COALESCE(b.total_booked_seats, 0) AS booked_seats
    FROM trip t
    LEFT JOIN booked_seats b ON t.id = b.trip_id
    WHERE t.tenant = @user_tenant
      AND t.status = 'SCHEDULED'
      AND t.departure_date >= date_trunc('day', @departure_date::timestamptz)
      AND t.departure_date < date_trunc('day', @range_date::timestamptz) + interval '1 day'
      AND t.departure_date >= NOW()
      AND t.available_seats - COALESCE(b.total_booked_seats, 0) >= @requested_seats
),
from_stop_candidates AS (
    SELECT
        t.id AS trip_id,
        (stop.elem->>'stop_sequence')::int AS stop_order,
        ROW_NUMBER() OVER (
            PARTITION BY t.id
            ORDER BY ST_Distance(
                ST_MakePoint(CAST(stop.elem->'location'->>'longitude' AS double precision),
                             CAST(stop.elem->'location'->>'latitude' AS double precision))::geography,
                ST_MakePoint(@user_longitude::double precision, @user_latitude::double precision)::geography
            )
        ) AS rn
    FROM available_trips t
    JOIN jsonb_array_elements(t.intermediate_stops) AS stop(elem)
        ON stop.elem->>'stop_sequence' ~ '^\d+$'
        AND ST_DWithin(
            ST_MakePoint(CAST(stop.elem->'location'->>'longitude' AS double precision),
                         CAST(stop.elem->'location'->>'latitude' AS double precision))::geography,
            ST_MakePoint(@user_longitude::double precision, @user_latitude::double precision)::geography,
            @accepted_radius
        )
        AND (
            (stop.elem->>'departure_date_time')::bigint = 0
            OR to_timestamp((stop.elem->>'departure_date_time')::bigint) >= @departure_date
        )
        AND (
            (stop.elem->>'departure_date_time')::bigint = 0
            OR to_timestamp((stop.elem->>'departure_date_time')::bigint) <= @range_date
        )
),
to_stop_candidates AS (
    SELECT
        t.id AS trip_id,
        (stop.elem->>'stop_sequence')::int AS stop_order,
        ROW_NUMBER() OVER (
            PARTITION BY t.id
            ORDER BY ST_Distance(
                ST_MakePoint(CAST(stop.elem->'location'->>'longitude' AS double precision),
                             CAST(stop.elem->'location'->>'latitude' AS double precision))::geography,
                ST_MakePoint(@to_longitude::double precision, @to_latitude::double precision)::geography
            )
        ) AS rn
    FROM available_trips t
    JOIN jsonb_array_elements(t.intermediate_stops) AS stop(elem)
        ON stop.elem->>'stop_sequence' ~ '^\d+$'
        AND ST_DWithin(
            ST_MakePoint(CAST(stop.elem->'location'->>'longitude' AS double precision),
                         CAST(stop.elem->'location'->>'latitude' AS double precision))::geography,
            ST_MakePoint(@to_longitude::double precision, @to_latitude::double precision)::geography,
            @accepted_radius
        )
),
from_to_stops AS (
    SELECT
        f.trip_id,
        f.stop_order AS matched_from_stop,
        t.stop_order AS matched_to_stop
    FROM from_stop_candidates f
    JOIN to_stop_candidates t ON f.trip_id = t.trip_id
    WHERE f.rn = 1 AND t.rn = 1 AND t.stop_order > f.stop_order
)
SELECT
    at.id,
    at.from_lat,
    at.from_lon,
    at.from_display_name,
    at.to_lat,
    at.to_lon,
    at.to_display_name,
    at.departure_date,
    at.arrival_date,
    at.status,
    at.available_seats,
    at.available_seats - at.booked_seats AS remaining_seats,
    at.price,
    fts.matched_from_stop,
    fts.matched_to_stop,
    at.intermediate_stops,
    at.rules,
    at.vehicle_id,
    at.driver_username,
    at.tenant,
    at.created_at,
    at.updated_at,
    -- removed driver_email, driver_phone
    at.booked_seats,
    sqlc.embed(vehicle)
FROM available_trips at
JOIN from_to_stops fts ON at.id = fts.trip_id
JOIN vehicle ON at.vehicle_id = vehicle.id AND at.tenant = vehicle.tenant
WHERE fts.matched_from_stop != fts.matched_to_stop;

-- name: UpdateTripStatus :one
UPDATE trip
SET "status" = $2, "updated_at" = now()
WHERE id = $1 AND tenant = $3
RETURNING *;
