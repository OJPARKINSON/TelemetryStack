package containers

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

func StartTelemetryService(t *testing.T, ctx context.Context, nw *testcontainers.DockerNetwork, opts ...testcontainers.ContainerCustomizer) *testcontainers.DockerContainer {
	const name = "e2e-telemetryService"
	removeContainerByName(ctx, name)

	df := testcontainers.FromDockerfile{
		Context:    filepath.Join("..", "..", "telemetryService", "golang"),
		Dockerfile: "Dockerfile",
		Repo:       "IRacingService",
		Tag:        "latest",
		KeepImage:  true,
		BuildArgs:  map[string]*string{},
	}

	base := []testcontainers.ContainerCustomizer{
		testcontainers.WithDockerfile(df),
		testcontainers.WithExposedPorts("9092/tcp", "6060/tcp", "8010/tcp"),
		testcontainers.WithName(name),
		testcontainers.WithEnv(map[string]string{
			"QUESTDB_URL":      "questdb:8812;username=admin;password=quest",
			"QUESTDB_HOST":     "questdb",
			"QUESTDB_PORT":     "9000",
			"SENDER_POOL_SIZE": "60",
			"QUESTDB_PROTOCOL": os.Getenv("QUESTDB_PROTOCOL"), // v1 (default) | v2 | qwp
		}),
		testcontainers.WithWaitStrategy(
			wait.ForLog("Starting to consume tick batches"),
		),
		network.WithNetwork([]string{"telemetry-service"}, nw),
	}
	// opts go last so they override the defaults above (env maps merge, later wins).
	container, err := testcontainers.Run(ctx, "", append(base, opts...)...)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatalf("Error running telemetry service: %v", err)
	}

	return container
}
