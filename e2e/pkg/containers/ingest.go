package containers

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
)

// IngestResult is one finished run of the ingest CLI container.
type IngestResult struct {
	Wall      time.Duration // container start → exit, so image build time is excluded
	ExitCode  int
	OOMKilled bool
	Logs      string
}

// StartIngest runs the ingest CLI (ingest/go/Dockerfile) against corpusDir, posting through toxiproxy.
// corpusDir must be absolute and under /Users so the Podman VM can mount it.
func StartIngest(t *testing.T, ctx context.Context, nw *testcontainers.DockerNetwork, corpusDir string, res Resources) *testcontainers.DockerContainer {
	const name = "e2e-ingest"
	removeContainerByName(ctx, name)

	df := testcontainers.FromDockerfile{
		Context:    filepath.Join("..", "..", "ingest", "go"),
		Dockerfile: "Dockerfile",
		Repo:       "iracing-ingest",
		Tag:        "e2e",
		KeepImage:  true,
	}
	c, err := testcontainers.Run(
		ctx,
		"",
		testcontainers.WithDockerfile(df),
		testcontainers.WithName(name),
		testcontainers.WithCmd(ingestArgs()...),
		testcontainers.WithEnv(map[string]string{
			"INGEST_URL": "http://" + ProxyAddr + "/api/ingest",
			"SERVER_URL": "http://toxiproxy", // only the metrics push uses it; a failed push just logs
		}),
		testcontainers.WithHostConfigModifier(func(hc *container.HostConfig) {
			res.apply(hc)
			hc.Binds = append(hc.Binds, corpusDir+":/data:ro")
		}),
		network.WithNetwork([]string{"ingest"}, nw),
	)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatalf("Error running ingest: %v", err)
	}
	return c
}

// ingestArgs adds -v (full zap + std logs) when INGEST_VERBOSE=1, to see why batches failed.
func ingestArgs() []string {
	args := []string{"--telemetryPath", "/data"}
	if os.Getenv("INGEST_VERBOSE") == "1" {
		args = append(args, "-v")
	}
	return args
}

// WaitIngest blocks until the ingest container exits.
func WaitIngest(ctx context.Context, c *testcontainers.DockerContainer) (IngestResult, error) {
	for {
		st, err := c.State(ctx)
		if err != nil {
			return IngestResult{}, err
		}
		if !st.Running {
			started, _ := time.Parse(time.RFC3339Nano, st.StartedAt)
			finished, _ := time.Parse(time.RFC3339Nano, st.FinishedAt)
			r := IngestResult{Wall: finished.Sub(started), ExitCode: st.ExitCode, OOMKilled: st.OOMKilled}
			if rc, err := c.Logs(ctx); err == nil {
				b, _ := io.ReadAll(rc)
				rc.Close()
				r.Logs = string(b)
			}
			return r, nil
		}
		select {
		case <-ctx.Done():
			return IngestResult{}, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}
