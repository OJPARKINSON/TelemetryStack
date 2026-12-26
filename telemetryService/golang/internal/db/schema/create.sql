-- sqlc schema: standard PostgreSQL types for type inference only.
-- The actual QuestDB DDL lives in internal/adapter/questdb/schema.go.
CREATE TABLE IF NOT EXISTS TelemetryTicks (
    session_id TEXT,
    lap_id INT,
    session_num TEXT,
    session_name TEXT,
    track_name TEXT,
    session_type TEXT,
    car_id TEXT,
    track_id TEXT,
    gear INT,
    player_car_position INT,
    speed DOUBLE PRECISION,
    lap_dist_pct DOUBLE PRECISION,
    session_time DOUBLE PRECISION,
    lat DOUBLE PRECISION,
    lon DOUBLE PRECISION,
    lap_current_lap_time DOUBLE PRECISION,
    lapLastLapTime DOUBLE PRECISION,
    lapDeltaToBestLap DOUBLE PRECISION,
    throttle DOUBLE PRECISION,
    brake DOUBLE PRECISION,
    steering_wheel_angle DOUBLE PRECISION,
    rpm DOUBLE PRECISION,
    velocity_x DOUBLE PRECISION,
    velocity_y DOUBLE PRECISION,
    velocity_z DOUBLE PRECISION,
    fuel_level DOUBLE PRECISION,
    alt DOUBLE PRECISION,
    lat_accel DOUBLE PRECISION,
    long_accel DOUBLE PRECISION,
    vert_accel DOUBLE PRECISION,
    pitch DOUBLE PRECISION,
    roll DOUBLE PRECISION,
    yaw DOUBLE PRECISION,
    yaw_north DOUBLE PRECISION,
    voltage DOUBLE PRECISION,
    waterTemp DOUBLE PRECISION,
    lFpressure DOUBLE PRECISION,
    rFpressure DOUBLE PRECISION,
    lRpressure DOUBLE PRECISION,
    rRpressure DOUBLE PRECISION,
    lFtempM DOUBLE PRECISION,
    rFtempM DOUBLE PRECISION,
    lRtempM DOUBLE PRECISION,
    rRtempM DOUBLE PRECISION,
    timestamp TIMESTAMP
);

CREATE TABLE IF NOT EXISTS Tracks (
    track_id TEXT,
    track_name TEXT,
    sector_start_pct TEXT,
    ts TIMESTAMP
);

CREATE TABLE IF NOT EXISTS SessionUploads (
    session_id TEXT,
    file TEXT,
    state TEXT,
    ticks BIGINT,
    updated_at TIMESTAMP,
    ts TIMESTAMP
);

-- QuestDB built-ins that sqlc's PostgreSQL catalog doesn't know.
CREATE FUNCTION first(DOUBLE PRECISION) RETURNS DOUBLE PRECISION AS '' LANGUAGE sql;
CREATE FUNCTION last(DOUBLE PRECISION) RETURNS DOUBLE PRECISION AS '' LANGUAGE sql;
