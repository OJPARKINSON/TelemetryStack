-- name: ListSessions :many
SELECT session_id, track_name, session_name, COUNT(DISTINCT lap_id) AS lap_count, MAX(timestamp) as last_updated FROM TelemetryTicks
WHERE session_name IN ('PRACTICE', 'QUALIFY', 'RACE') AND lap_id > 0
  AND session_id <> '0' -- offline files all share ID 0, so their laps are mixed together
GROUP BY session_id, track_name, session_name
ORDER BY last_updated DESC;

-- name: UpsertUpload :exec
INSERT INTO SessionUploads (session_id, file, state, ticks, updated_at, ts)
VALUES ($1, $2, $3, $4, now(), '1970-01-01T00:00:00.000000Z');

-- name: ListUploads :many
SELECT session_id, state, ticks, updated_at FROM SessionUploads;

-- name: CountTicks :many
SELECT session_id, COUNT(*) AS ticks FROM TelemetryTicks GROUP BY session_id;
