package api

import (
	"bytes"
	"compress/gzip"
	"encoding/csv"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/ojparkinson/telemetryService/internal/domain"
	"github.com/ojparkinson/telemetryService/internal/geojson"
	"github.com/ojparkinson/telemetryService/internal/messaging"
	"github.com/ojparkinson/telemetryService/internal/sync"
	"google.golang.org/protobuf/proto"
)

// /api/sessions
func (s *Server) handleGetSessions(w http.ResponseWriter, r *http.Request) {
	sessions, err := s.sessions.ListSessions(r.Context())
	if err != nil {
		log.Println(err)
		respondError(w, http.StatusInternalServerError, "Failed to fetch sessions")
		return
	}

	respondJSON(w, 200, sessions)
}

// sessionNameParam reads ?type=, defaulting to RACE so links from before it existed keep working.
func sessionNameParam(r *http.Request) (string, bool) {
	switch name := r.URL.Query().Get("type"); name {
	case "":
		return "RACE", true
	case "PRACTICE", "QUALIFY", "RACE":
		return name, true
	default:
		return "", false
	}
}

// /api/sessions/123456/laps?type=QUALIFY
func (s *Server) handleGetLaps(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	if sessionID == "" {
		respondError(w, http.StatusInternalServerError, "Invalid session ID")
		return
	}

	sessionName, ok := sessionNameParam(r)
	if !ok {
		respondError(w, http.StatusBadRequest, "Invalid session type")
		return
	}

	rows, err := s.sessions.ListLaps(r.Context(), sessionID, sessionName)
	if err != nil {
		log.Println(err)
		respondError(w, http.StatusInternalServerError, "Failed to fetch laps")
		return
	}

	lapIDs := make([]int, len(rows))

	for i, row := range rows {
		lapIDs[i] = row.LapID
	}

	respondJSON(w, 200, lapIDs)

}

// /api/sessions/123456/laps/summary?type=QUALIFY
func (s *Server) handleGetLapSummaries(w http.ResponseWriter, r *http.Request) {
	sessionName, ok := sessionNameParam(r)
	if !ok {
		respondError(w, http.StatusBadRequest, "Invalid session type")
		return
	}

	laps, err := s.sessions.ListLapSummaries(r.Context(), chi.URLParam(r, "sessionId"), sessionName)
	if err != nil {
		log.Println(err)
		respondError(w, http.StatusInternalServerError, "Failed to fetch lap summaries")
		return
	}

	respondJSON(w, http.StatusOK, laps)
}

type putUploadBody struct {
	File  string `json:"file"`
	State string `json:"state"`
	Ticks int64  `json:"ticks"` // ticks sent so far
}

// PUT /api/sessions/123456/upload
func (s *Server) handlePutUpload(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	if !validNumericID(sessionID) {
		respondError(w, http.StatusBadRequest, "Invalid session ID")
		return
	}

	var body putUploadBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&body); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	validState := body.State == domain.UploadProcessing || body.State == domain.UploadComplete || body.State == domain.UploadGaps
	if body.File == "" || len(body.File) > 255 || body.Ticks < 0 || !validState {
		respondError(w, http.StatusBadRequest, "Invalid file or state")
		return
	}

	if err := s.sessions.UpsertUpload(r.Context(), sessionID, body.File, body.State, body.Ticks); err != nil {
		log.Println(err)
		respondError(w, http.StatusInternalServerError, "Failed to store upload state")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type telemetryPointWire struct {
	SessionTime        float64 `json:"session_time"`
	Speed              float64 `json:"speed"`
	RPM                float64 `json:"rpm"`
	Throttle           float64 `json:"throttle"`
	Brake              float64 `json:"brake"`
	Gear               uint32  `json:"gear"`
	LapDistPct         float64 `json:"lap_dist_pct"`
	SteeringWheelAngle float64 `json:"steering_wheel_angle"`
	PlayerCarPosition  float64 `json:"player_car_position"`
	Lat                float64 `json:"lat"`
	Lon                float64 `json:"lon"`
	VelocityX          float64 `json:"velocity_x"`
	VelocityY          float64 `json:"velocity_y"`
	VelocityZ          float64 `json:"velocity_z"`
	LatAccel           float64 `json:"lat_accel"`
	LapCurrentLapTime  float64 `json:"lap_current_lap_time"`
	FuelLevel          float64 `json:"fuel_level"`
}

type telemetryEnvelope struct {
	TrackName  string               `json:"track_name"`
	SessionNum string               `json:"session_num"`
	Points     []telemetryPointWire `json:"points"`
}

// /api/sessions/123456/laps/1
func (s *Server) handleGetTelemetry(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	lapID := chi.URLParam(r, "lapId")
	if sessionID == "" || lapID == "" {
		respondError(w, http.StatusBadRequest, "Invalid session ID")
		return
	}

	sessionName, ok := sessionNameParam(r)
	if !ok {
		respondError(w, http.StatusBadRequest, "Invalid session type")
		return
	}

	lapData, err := s.sessions.GetLapTelemetry(r.Context(), sessionID, lapID, sessionName)
	if err != nil {
		log.Println(err)
		respondError(w, http.StatusInternalServerError, "Failed to fetch lap data")
		return
	}

	envelope := telemetryEnvelope{Points: make([]telemetryPointWire, len(lapData))}
	if len(lapData) > 0 {
		envelope.TrackName = lapData[0].TrackName
		envelope.SessionNum = lapData[0].SessionNum
	}
	for i, p := range lapData {
		envelope.Points[i] = telemetryPointWire{
			SessionTime:        p.SessionTime,
			Speed:              p.Speed,
			RPM:                p.RPM,
			Throttle:           p.Throttle,
			Brake:              p.Brake,
			Gear:               p.Gear,
			LapDistPct:         p.LapDistPct,
			SteeringWheelAngle: p.SteeringWheelAngle,
			PlayerCarPosition:  p.PlayerCarPosition,
			Lat:                p.Lat,
			Lon:                p.Lon,
			VelocityX:          p.VelocityX,
			VelocityY:          p.VelocityY,
			VelocityZ:          p.VelocityZ,
			LatAccel:           p.LatAccel,
			LapCurrentLapTime:  p.LapCurrentLapTime,
			FuelLevel:          p.FuelLevel,
		}
	}

	respondJSON(w, 200, envelope)
}

// /api/sessions/123456/laps/1.csv?type=QUALIFY
func (s *Server) handleGetTelemetryCSV(w http.ResponseWriter, r *http.Request) {
	sessionName, ok := sessionNameParam(r)
	if !ok {
		respondError(w, http.StatusBadRequest, "Invalid session type")
		return
	}

	points, err := s.sessions.GetLapTelemetry(r.Context(), chi.URLParam(r, "sessionId"), chi.URLParam(r, "lapId"), sessionName)
	if err != nil {
		log.Println(err)
		respondError(w, http.StatusInternalServerError, "Failed to fetch lap data")
		return
	}
	if len(points) == 0 {
		respondError(w, http.StatusNotFound, "Lap not found")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	out := csv.NewWriter(w)
	_ = out.Write([]string{
		"session_time", "lap_current_lap_time", "lap_dist_pct", "speed", "rpm", "gear", "throttle", "brake",
		"steering_wheel_angle", "lat", "lon", "velocity_x", "velocity_y", "velocity_z", "lat_accel",
		"fuel_level",
	})
	for _, p := range points {
		row := make([]string, 0, 16)
		for _, v := range []float64{
			p.SessionTime, p.LapCurrentLapTime, p.LapDistPct, p.Speed, p.RPM, float64(p.Gear), p.Throttle, p.Brake,
			p.SteeringWheelAngle, p.Lat, p.Lon, p.VelocityX, p.VelocityY, p.VelocityZ, p.LatAccel,
			p.FuelLevel,
		} {
			row = append(row, strconv.FormatFloat(v, 'f', -1, 64))
		}
		_ = out.Write(row)
	}
	out.Flush()
	if err := out.Error(); err != nil {
		log.Printf("write lap csv: %v", err) // headers are sent; the client sees a cut-off body
	}
}

// /api/sessions/123456/laps/1/geojson
func (s *Server) handleGetTelemetryGeoJson(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	lapID := chi.URLParam(r, "lapId")

	options := geojson.ConversionOptions{}

	sessionName, ok := sessionNameParam(r)
	if !ok {
		respondError(w, http.StatusBadRequest, "Invalid session type")
		return
	}

	lapData, err := s.sessions.GetLapTelemetry(r.Context(), sessionID, lapID, sessionName)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to fetch lap data")
		return
	}

	geoJSON, err := geojson.ConvertToGeoJSON(lapData, options)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to convert to GeoJSON")
		return
	}

	respondJSON(w, http.StatusOK, geoJSON)

}

// /api/sync/lap/{sessionId}/{lapId}
func (s *Server) handleSyncLap(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	lapID := chi.URLParam(r, "lapId")

	sessionData, err := s.sessions.GetLapTelemetry(r.Context(), sessionID, lapID, "RACE")
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Failed to fetch lap data")
		return
	}

	data, _ := json.Marshal(sessionData)

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	gz.Write(data)
	gz.Close()

	sync.SyncLap(sessionData)

	w.WriteHeader(http.StatusOK)

}

// /api/ingest
func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	if !acceptableIngestContentType(r.Header.Get("Content-Type")) {
		respondError(w, http.StatusUnsupportedMediaType, "expected application/x-protobuf")
		return
	}

	body, ok := s.readIngestBody(w, r)
	if !ok {
		return
	}

	batch := &messaging.TelemetryBatch{}
	if err := proto.Unmarshal(body, batch); err != nil {
		respondError(w, http.StatusBadRequest, "invalid protobuf body")
		return
	}

	points := make([]*domain.TelemetryPoint, len(batch.Records))
	for i, record := range batch.Records {
		singlePoint := domain.TelemetryPointFromProto(record, batch.SessionId, batch.CarId)
		points[i] = &singlePoint
	}

	if err := s.writer.WriteBatch(r.Context(), points); err != nil {
		if errors.Is(err, domain.ErrQueueFull) {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		s.logger.Printf("ingest: write batch: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

type putTrackBody struct {
	TrackName      string    `json:"track_name"`
	SectorStartPct []float64 `json:"sector_start_pct"`
}

// Track and session IDs are both digits only.
func validNumericID(id string) bool {
	if id == "" {
		return false
	}
	for _, c := range id {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func validSectorStarts(pcts []float64) bool {
	if len(pcts) < 1 || len(pcts) > 64 || pcts[0] != 0 {
		return false
	}
	for i, p := range pcts {
		if p < 0 || p >= 1 || (i > 0 && p <= pcts[i-1]) {
			return false
		}
	}
	return true
}

// PUT /api/tracks/123
func (s *Server) handlePutTrack(w http.ResponseWriter, r *http.Request) {
	trackID := chi.URLParam(r, "trackId")
	if !validNumericID(trackID) {
		respondError(w, http.StatusBadRequest, "Invalid track ID")
		return
	}

	var body putTrackBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		respondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if !validSectorStarts(body.SectorStartPct) {
		respondError(w, http.StatusBadRequest, "Invalid sector_start_pct")
		return
	}

	err := s.sessions.UpsertTrack(r.Context(), domain.Track{
		TrackID:        trackID,
		TrackName:      body.TrackName,
		SectorStartPct: body.SectorStartPct,
	})
	if err != nil {
		log.Println(err)
		respondError(w, http.StatusInternalServerError, "Failed to store track")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// /api/sessions/123456/laps/1/track
func (s *Server) handleGetLapTrack(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	lapID := chi.URLParam(r, "lapId")

	trackID, err := s.sessions.GetLapTrackID(r.Context(), sessionID, lapID)
	if err == nil {
		var track domain.Track
		track, err = s.sessions.GetTrack(r.Context(), trackID)
		if err == nil {
			respondJSON(w, http.StatusOK, track)
			return
		}
	}

	if errors.Is(err, domain.ErrNotFound) {
		respondError(w, http.StatusNotFound, "Track not found")
		return
	}
	log.Println(err)
	respondError(w, http.StatusInternalServerError, "Failed to fetch track")
}
