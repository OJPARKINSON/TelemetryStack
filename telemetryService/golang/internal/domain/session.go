package domain

import "time"

type Session struct {
	SessionID   string    `json:"session_id"`
	TrackName   string    `json:"track_name"`
	SessionName string    `json:"session_name"`
	LapCount    int       `json:"lap_count"`
	LastUpdated time.Time `json:"last_updated"`
	UploadState string    `json:"upload_state,omitempty"`
}

// Upload states, reported by the ingest per file.
const (
	UploadProcessing = "processing"
	UploadComplete   = "complete"
	UploadGaps       = "gaps"
)

type Lap struct {
	LapID int `json:"lap_id"`
}

type LapSummary struct {
	LapID    int      `json:"lap_id"`
	LapTime  *float64 `json:"lap_time"`  // seconds; null when iRacing gave no official time
	FuelUsed float64  `json:"fuel_used"` // litres; negative when the car was refuelled
	MaxSpeed float64  `json:"max_speed"` // m/s
	AvgSpeed float64  `json:"avg_speed"` // m/s
	Complete bool     `json:"complete"`
}

type Track struct {
	TrackID        string    `json:"track_id"`
	TrackName      string    `json:"track_name"`
	SectorStartPct []float64 `json:"sector_start_pct"` // fractions 0..1
}
