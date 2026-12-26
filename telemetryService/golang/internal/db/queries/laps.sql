-- name: ListLaps :many
SELECT DISTINCT CAST(lap_id AS INT) AS lap_id FROM TelemetryTicks
WHERE session_id = $1 AND session_name = $2 AND lap_id > 0
ORDER BY lap_id;

-- name: ListLapSummaries :many
SELECT CAST(lap_id AS INT)::int AS lap_id,
       first(fuel_level) AS fuel_start,
       last(fuel_level) AS fuel_end,
       last(lapLastLapTime) AS prev_lap_time,
       last(lap_dist_pct) AS end_dist_pct,
       MAX(speed)::float8 AS max_speed,
       AVG(speed)::float8 AS avg_speed
FROM TelemetryTicks
WHERE session_id = $1 AND session_name = $2 AND lap_id > 0
GROUP BY lap_id
ORDER BY lap_id;
