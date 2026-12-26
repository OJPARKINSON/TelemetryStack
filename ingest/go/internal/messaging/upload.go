package messaging

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/OJPARKINSON/IRacing-Display/ingest/go/internal/config"
)

// Upload states shown on the dashboard's session list.
const (
	UploadProcessing = "processing"
	UploadComplete   = "complete"
	UploadGaps       = "gaps"
)

type uploadBody struct {
	File  string `json:"file"`
	State string `json:"state"`
	Ticks int    `json:"ticks"`
}

// PutUpload tells the service how far one file's upload to a session has got. It is a no-op in dry runs.
func PutUpload(ctx context.Context, client *http.Client, cfg *config.Config, sessionID, file, state string, ticks int) error {
	if cfg.DryRun {
		return nil
	}

	data, err := json.Marshal(uploadBody{File: file, State: state, Ticks: ticks})
	if err != nil {
		return err
	}

	url := strings.TrimSuffix(cfg.IngestURL, "ingest") + "sessions/" + sessionID + "/upload"
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("put upload: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	res.Body.Close()

	if res.StatusCode/100 != 2 {
		return fmt.Errorf("put upload: server returned %d", res.StatusCode)
	}
	return nil
}
