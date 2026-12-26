package geojson

import (
	"testing"

	"github.com/ojparkinson/telemetryService/internal/domain"
)

func TestLineBreaksWhenTheCarIsResetToThePits(t *testing.T) {
	point := func(pct, lon float64) domain.TelemetryPoint {
		return domain.TelemetryPoint{LapDistPct: pct, Lon: lon, Speed: 10}
	}
	// The last point has its own speed, so the others share one colour.
	got, err := ConvertToGeoJSON([]domain.TelemetryPoint{
		point(0.164, 1), point(0.165, 2), point(0.937, 8), point(0.937, 8),
		{LapDistPct: 0.938, Lon: 9, Speed: 90},
	}, ConversionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Features) != 3 {
		t.Fatalf("got %d lines, want 3: driven, in the pits, and the fast point", len(got.Features))
	}
	if first := got.Features[0].Geometry.Coordinates; len(first) != 2 || first[1][0] != 2 {
		t.Fatalf("driven line = %v, want it to stop at the last driven point", first)
	}
}
