package tests

import (
	"context"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/ojparkinson/IRacing-Display/e2e/pkg/containers"
	mockPublisher "github.com/ojparkinson/IRacing-Display/e2e/pkg/publisher"
	"github.com/ojparkinson/IRacing-Display/e2e/pkg/verification"
	"github.com/testcontainers/testcontainers-go"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

func TestAllTicksAreStored(t *testing.T) {
	testCases := []struct {
		name            string
		numBatches      int
		recordsPerBatch int
		maxWaitTime     time.Duration
		short           bool
	}{
		{
			name:            "2.5M_Records",
			numBatches:      100,
			recordsPerBatch: 25000,
			maxWaitTime:     2 * time.Minute,
			short:           false,
		},
		{
			name:            "5M_Records",
			numBatches:      200,
			recordsPerBatch: 25000,
			maxWaitTime:     10 * time.Minute,
			short:           true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if testing.Short() && tc.short {
				t.Skip()
			}

			ctx := context.Background()
			network, _ := containers.CreateNetwork(ctx)
			testcontainers.CleanupNetwork(t, network)

			containers.SpinUpQuestDB(t, ctx, network)

			telemetryService := containers.StartTelemetryService(t, ctx, network)

			batches := mockPublisher.GenerateBatch(tc.numBatches, tc.recordsPerBatch)

			pub, err := mockPublisher.NewPublisher(ctx, telemetryService)
			if err != nil {
				t.Fatalf("Failed to create publisher: %v", err)
			}

			publishStart := time.Now()
			pub.PublishBatch(ctx, batches)

			publishDuration := time.Since(publishStart)
			expectedCount := tc.numBatches * tc.recordsPerBatch
			publishThroughput := float64(expectedCount) / publishDuration.Seconds()

			metrics, err := verification.WaitForRecordCountWithMetrics(expectedCount, 5*time.Minute)
			if err != nil {
				t.Fatalf("Processing failed: %v", err)
			}

			// Report
			p := message.NewPrinter(language.English)

			publishThroughputDisplay := strings.ReplaceAll(p.Sprintf("%v", number.Decimal(publishThroughput)), ",", "_")
			avgThroughput := strings.ReplaceAll(p.Sprintf("%v", number.Decimal(metrics.AvgThroughput())), ",", "_")
			peakThroughput := strings.ReplaceAll(p.Sprintf("%v", number.Decimal(metrics.PeakThroughput())), ",", "_")
			p95Throughput := strings.ReplaceAll(p.Sprintf("%v", number.Decimal(metrics.P95Throughput())), ",", "_")

			t.Logf("📊 Throughput Metrics:")
			t.Logf("  Publisher:  %s rec/sec", publishThroughputDisplay)
			t.Logf("  E2E Avg:    %s rec/sec", avgThroughput)
			t.Logf("  E2E Peak:   %s rec/sec", peakThroughput)
			t.Logf("  E2E P95:    %s rec/sec", p95Throughput)

			if metrics.P95Throughput() < 25000 {
				t.Errorf("P95 throughput below target: %.0f < 25000 rec/sec",
					metrics.P95Throughput())
			}

			err2 := verification.TunicateTable()
			if err2 != nil {
				log.Fatal("error TunicateTable, ", err)
			}
		})
	}
}
