package processing

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/OJPARKINSON/IRacing-Display/ingest/go/internal/config"
	"github.com/OJPARKINSON/IRacing-Display/ingest/go/internal/messaging"
	"github.com/OJPARKINSON/ibt"
)

type FileProcessor struct {
	config           *config.Config
	workerID         int
	client           *http.Client
	progressCallback ProgressCallback
}

type ProcessResult struct {
	RecordCount      int
	BatchCount       int
	SessionID        string
	TrackName        string
	MessagingMetrics *messaging.PublishMetrics
}

func NewFileProcessor(cfg *config.Config, workerID int, client *http.Client) (*FileProcessor, error) {
	return &FileProcessor{
		config:           cfg,
		workerID:         workerID,
		client:           client,
		progressCallback: &NoOpProgressCallback{},
	}, nil
}

func (fp *FileProcessor) SetProgressCallback(callback ProgressCallback) {
	if callback != nil {
		fp.progressCallback = callback
	}
}

func (fp *FileProcessor) ProcessFile(ctx context.Context, telemetryFolder string, fileEntry os.DirEntry) (*ProcessResult, error) {
	fileName := fileEntry.Name()

	if !strings.Contains(fileName, ".ibt") {
		return nil, fmt.Errorf("not an IBT file: %s\nAction: Ensure file has .ibt extension", fileName)
	}

	sessionTime, err := fp.parseFileName(fileName)
	if err != nil {
		return nil, fmt.Errorf("failed to parse time from filename %s: %w\nAction: Ensure filename contains date pattern YYYY-MM-DD HH-MM-SS", fileName, err)
	}

	file := filepath.Join(telemetryFolder, fileName)

	stubs, err := ibt.ParseStubs(file)
	if err != nil {
		return nil, fmt.Errorf("failed to parse stubs for %v: %w\nAction: File may be corrupted or incomplete - verify file integrity", file, err)
	}

	if len(stubs) == 0 {
		return nil, fmt.Errorf("no telemetry data found in IBT file: %s\nAction: File is empty or contains no valid telemetry data", fileName)
	}

	groups := stubs.Group()

	// Pre-count ticks for progress tracking; each tick becomes one wire record.
	// iRacing only records while the player is in the car, so ticks / tick rate is time on track.
	totalExpectedRecords := 0
	var onTrack time.Duration
	for _, group := range groups {
		for _, stub := range group {
			h := stub.Headers()
			totalExpectedRecords += h.DiskHeader.RecordCount
			onTrack += time.Duration(h.DiskHeader.RecordCount) * time.Second / time.Duration(h.TelemetryHeader.TickRate)
		}
	}

	fp.progressCallback.OnFileStart(fileName, totalExpectedRecords, onTrack)

	totalRecords := 0
	totalBatches := 0

	processors := make([]ibt.Processor, 0, len(groups))

	// Track metrics across all groups
	var allMessagingMetrics *messaging.PublishMetrics
	var firstSessionID string
	var firstTrackName string
	var uploadErrs []error

	// Sessions stay marked as having gaps until every one of their groups has uploaded, so
	// any early return reports them that way.
	uploads := map[string]string{}
	ticksSent := map[string]int{}
	putUpload := func(sessionID, state string) {
		// Detached from ctx: an interrupted upload still has to report its gaps.
		putCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := messaging.PutUpload(putCtx, fp.client, fp.config, sessionID, fileName, state, ticksSent[sessionID]); err != nil {
			log.Printf("Failed to report session %s as %s: %v", sessionID, state, err)
		}
	}
	defer func() {
		for sessionID, state := range uploads {
			putUpload(sessionID, state)
		}
	}()

	for groupNumber, group := range groups {
		select {
		case <-ctx.Done():
			// Graceful shutdown: flush all active processors
			log.Printf("Context cancelled, flushing %d active processors", len(processors))
			for i, proc := range processors {
				if flushErr := proc.FlushPendingData(); flushErr != nil {
					log.Printf("Failed to flush processor %d: %v", i, flushErr)
				}
			}
			return nil, ctx.Err()
		default:
		}

		// Extract SubSessionID from this group
		if len(group) == 0 {
			continue
		}

		groupHeaders := group[0].Headers()
		groupWeekendInfo := groupHeaders.SessionInfo.WeekendInfo
		groupSessionID := strconv.Itoa(groupWeekendInfo.SubSessionID)

		// Track first session's info for result
		if groupNumber == 0 {
			firstSessionID = groupSessionID
			firstTrackName = groupWeekendInfo.TrackDisplayName
		}

		// Create PubSub for this specific group
		pubSub := messaging.NewPubSub(
			groupSessionID,
			sessionTime,
			fp.config,
			fp.client,
			fp.workerID,
		)
		pubSub.OnPublished = func(n int) { fp.progressCallback.OnBatchSent(fileName, n) }

		// Create telemetry processor with the correct SubSessionID
		processor := NewProcessor(pubSub, groupNumber, fp.config, fp.workerID, groupSessionID)
		processors = append(processors, processor)

		// A missing track row must not fail the telemetry ingest.
		if err := messaging.PutTrack(ctx, fp.client, fp.config, groupHeaders.SessionInfo); err != nil {
			log.Printf("Failed to send track %d: %v", groupWeekendInfo.TrackID, err)
		}

		earlierState, seen := uploads[groupSessionID]
		if !seen {
			putUpload(groupSessionID, messaging.UploadProcessing)
		}
		uploads[groupSessionID] = messaging.UploadGaps

		if err := ibt.Process(ctx, group, processor); err != nil {
			// Try to flush this processor before returning error
			if flushErr := processor.FlushPendingData(); flushErr != nil {
				log.Printf("Failed to flush processor on error: %v", flushErr)
			}
			_ = pubSub.CloseContext(ctx) // already failing; err is the cause worth reporting
			return nil, err
		}

		if err := processor.Close(); err != nil {
			_ = pubSub.CloseContext(ctx)
			return nil, fmt.Errorf("error closing processor for group %d: %w\nAction: Check telemetry service connectivity and disk space", groupNumber, err)
		}

		// Close drains the publish queue, so metrics and failures are only final after it.
		// A failed upload doesn't stop the file's other groups; the file still fails at the end.
		if err := pubSub.CloseContext(ctx); err != nil {
			uploadErrs = append(uploadErrs, fmt.Errorf("group %d: %w", groupNumber, err))
		} else if earlierState != messaging.UploadGaps {
			uploads[groupSessionID] = messaging.UploadComplete
		}

		// Collect metrics from this group's PubSub
		metrics := pubSub.GetMetrics()
		totalRecords += metrics.TotalRecords
		ticksSent[groupSessionID] += metrics.UniqueRecords
		totalBatches += metrics.TotalBatches
		if allMessagingMetrics == nil {
			allMessagingMetrics = &metrics
		} else {
			allMessagingMetrics.TotalBatches += metrics.TotalBatches
			allMessagingMetrics.TotalRecords += metrics.TotalRecords
			allMessagingMetrics.TotalBytes += metrics.TotalBytes
			allMessagingMetrics.FailedBatches += metrics.FailedBatches
			allMessagingMetrics.PersistedBatches += metrics.PersistedBatches
		}
	}

	ibt.CloseAllStubs(groups)

	if len(uploadErrs) > 0 {
		return nil, errors.Join(uploadErrs...) // the worker reports the file as failed
	}

	// Notify progress callback that file processing is complete
	fp.progressCallback.OnFileComplete(fileName)

	return &ProcessResult{
		RecordCount:      totalRecords,
		BatchCount:       totalBatches,
		SessionID:        firstSessionID,
		TrackName:        firstTrackName,
		MessagingMetrics: allMessagingMetrics,
	}, nil
}

func (fp *FileProcessor) FlushPendingData() error {
	// No-op: each processor handles its own flushing
	return nil
}

func (fp *FileProcessor) Close() error {
	// No-op: PubSub instances are closed per-group
	return nil
}

func (fp *FileProcessor) parseFileName(fileName string) (time.Time, error) {
	regex := regexp.MustCompile(`\d{4}-\d{2}-\d{2} \d{2}-\d{2}-\d{2}`)

	match := regex.FindString(fileName)
	if match == "" {
		return time.Time{}, fmt.Errorf("no date pattern found in filename: %s\nAction: Filename must contain YYYY-MM-DD HH-MM-SS pattern", fileName)
	}

	parts := strings.Split(match, " ")
	if len(parts) != 2 {
		return time.Time{}, fmt.Errorf("invalid date format: %s\nAction: Date pattern must be YYYY-MM-DD HH-MM-SS", match)
	}

	timeStr := strings.ReplaceAll(parts[1], "-", ":")
	rfc3339Str := parts[0] + "T" + timeStr + "Z"

	parsedTime, err := time.Parse(time.RFC3339, rfc3339Str)
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to parse time %s: %w\nAction: Verify date format is valid YYYY-MM-DD HH-MM-SS", rfc3339Str, err)
	}

	return parsedTime, nil
}
