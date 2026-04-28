-- name: CountItineraries :one
SELECT COUNT(*) AS totalTrips
FROM trip 
WHERE tenant = $1;

-- name: DailyTripsByMonth :many
WITH month_range AS (
  SELECT
    date_trunc('month', $2::date) AS month_start,
    (date_trunc('month', $2::date) + INTERVAL '1 month') AS month_end
),
days AS (
  SELECT generate_series(
      (SELECT month_start FROM month_range),
      (SELECT month_end   FROM month_range) - INTERVAL '1 day',
      INTERVAL '1 day'
  )::date AS day
)
SELECT
  d.day,
  COUNT(t.id) AS total_trips
FROM days d
LEFT JOIN trip t
  ON t.departure_date::date = d.day
  AND t.tenant = $1
GROUP BY d.day
ORDER BY d.day;

-- name: WeeklyTripsByMonth :many
WITH month_range AS (
  SELECT 
    date_trunc('month', $2::date) AS month_start,
    (date_trunc('month', $2::date) + INTERVAL '1 month') AS month_end
),
week_series AS (
  SELECT generate_series(
      date_trunc('week', (SELECT month_start FROM month_range)),
      date_trunc('week', (SELECT month_end FROM month_range)) - INTERVAL '1 week',
      INTERVAL '1 week'
  )::date AS week_start
),
weeks AS (
  SELECT
    week_start,
    EXTRACT(week FROM week_start)::int AS week_number
  FROM week_series
)
SELECT
  w.week_number,
  w.week_start,
  COUNT(t.id) AS total_trips
FROM weeks w
LEFT JOIN trip t
  ON date_trunc('week', t.departure_date)::date = w.week_start
  AND t.departure_date >= (SELECT month_start FROM month_range)
  AND t.departure_date <  (SELECT month_end   FROM month_range)
  AND t.tenant = $1
GROUP BY w.week_number, w.week_start
ORDER BY w.week_start;
