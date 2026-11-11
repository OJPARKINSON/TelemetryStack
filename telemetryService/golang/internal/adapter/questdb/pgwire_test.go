package questdb

import (
	"testing"

	"github.com/ojparkinson/telemetryService/internal/domain"
)

// pgColumns and pgArgs must change together; a mismatch only surfaces as a QuestDB error at runtime.
func TestPgArgsMatchColumns(t *testing.T) {
	if got, want := len(pgArgs(&domain.TelemetryPoint{})), len(pgColumns); got != want {
		t.Fatalf("pgArgs returns %d values for %d columns", got, want)
	}
}
