package worker

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/OJPARKINSON/IRacing-Display/ingest/go/internal/processing"
	"go.uber.org/zap"
)

func (wp *WorkerPool) startWorker(workerID int) {
	workerCtx := wp.ctx

	for {
		select {
		case workItem, ok := <-wp.fileQueue:
			if !ok {
				// Worker shutting down - queue closed (normal shutdown)
				return
			}

			wp.processWorkItem(workerCtx, workerID, workItem)

		case <-workerCtx.Done():
			// Worker shutting down due to context cancellation (normal shutdown)
			return
		}
	}
}

func (wp *WorkerPool) processWorkItem(ctx context.Context, workerID int, item WorkItem) {
	startTime := time.Now()

	if item.FileInfo == nil {
		wp.logger.Error("Worker FileInfo is nil", zap.Int("worker_id", workerID), zap.String("file_path", item.FilePath))
		wp.errorsChan <- WorkError{
			FilePath:   item.FilePath,
			Error:      fmt.Errorf("FileInfo is nil"),
			Retry:      false,
			WorkerID:   workerID,
			RetryCount: item.RetryCount,
			Timestamp:  time.Now(),
		}
		return
	}

	filename := item.FileInfo.Name()
	wp.UpdateWorkerStatus(workerID, filename, "PROCESSING")

	processor, err := processing.NewFileProcessor(wp.config, workerID, wp.httpClient)

	if err != nil {
		wp.logger.Error("Failed to create file processor",
			zap.String("file", item.FilePath),
			zap.Error(err),
			zap.String("action", "Check system resources and telemtry service connectivity"))
		wp.UpdateWorkerStatus(workerID, filename, "ERROR")
		wp.errorsChan <- WorkError{
			FilePath:   item.FilePath,
			Error:      err,
			Retry:      true,
			WorkerID:   workerID,
			RetryCount: item.RetryCount,
			Timestamp:  time.Now(),
		}
		return
	}
	defer processor.Close()
	processor.SetProgressCallback(wp.progress)

	// No timeout: every wait in ProcessFile is bounded (HTTP timeout, capped retries), and a timeout
	// here would cut off the publish drain mid-upload. An interrupt stops it early through ctx, and
	// returning only once it has finished lets it report the upload's final state.
	result, processErr := processor.ProcessFile(ctx, filepath.Dir(item.FilePath), item.FileInfo)

	if processErr != nil {
		wp.UpdateWorkerStatus(workerID, filename, "ERROR")
		wp.errorsChan <- WorkError{
			FilePath:   item.FilePath,
			Error:      processErr,
			Retry:      shouldRetry(processErr, item.RetryCount),
			WorkerID:   workerID,
			RetryCount: item.RetryCount,
			Timestamp:  time.Now(),
		}
		return
	}

	wp.resultsChan <- WorkResult{
		FilePath:         item.FilePath,
		ProcessedCount:   result.RecordCount,
		BatchCount:       result.BatchCount,
		Duration:         time.Since(startTime),
		SessionID:        result.SessionID,
		TrackName:        result.TrackName,
		WorkerID:         workerID,
		MessagingMetrics: result.MessagingMetrics,
	}
}

func shouldRetry(err error, retryCount int) bool {
	if retryCount >= 3 {
		return false
	}

	if err == context.Canceled || err == context.DeadlineExceeded {
		return false
	}

	return true
}
