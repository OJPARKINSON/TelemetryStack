package containers

import (
	"os"
	"strings"

	"github.com/testcontainers/testcontainers-go"
)

// fromSource builds df, or with E2E_PREBUILT=1 runs the image `make e2e-images` already built.
// The Dockerfiles use RUN --mount, which needs BuildKit, and testcontainers builds with Docker's
// legacy builder; on Podman the in-test build works.
func fromSource(df testcontainers.FromDockerfile) testcontainers.ContainerCustomizer {
	if os.Getenv("E2E_PREBUILT") == "1" {
		return testcontainers.WithImage(strings.ToLower(df.Repo) + ":" + df.Tag)
	}
	return testcontainers.WithDockerfile(df)
}
