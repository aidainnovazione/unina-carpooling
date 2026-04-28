-- name: CreateTripStatusUpdate :one
INSERT INTO trip_status_update (
    trip_id,
    tenant,
    status,
    stop_index,
    delay_minutes,
    location_lat,
    location_lon,
    note
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
) RETURNING *;

-- name: GetTripStatusUpdates :many
SELECT * FROM trip_status_update
WHERE trip_id = $1 AND tenant = $2
ORDER BY created_at DESC;

-- name: GetLatestTripStatusUpdate :one
SELECT * FROM trip_status_update
WHERE trip_id = $1 AND tenant = $2
ORDER BY created_at DESC
LIMIT 1;

-- name: DeleteTripStatusUpdatesByTripId :exec
DELETE FROM trip_status_update
WHERE trip_id = $1 AND tenant = $2;
