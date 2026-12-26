-- name: ListSessions :many
SELECT session_id, track_name, session_name, COUNT(DISTINCT lap_id) AS lap_count, MAX(timestamp) as last_updated FROM TelemetryTicks
WHERE session_name IN ('PRACTICE', 'QUALIFY', 'RACE') AND lap_id > 0
  AND session_id <> '0' -- offline files all share ID 0, so their laps are mixed together
GROUP BY session_id, track_name, session_name
ORDER BY last_updated DESC;
