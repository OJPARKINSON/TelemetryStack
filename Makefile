.PHONY: build restart logs build-push build-push-dashboard build-push-telemetry e2e-netsim e2e-resources e2e-protocols e2e-images

build:
	@cd ingest/go && go build -o bin/ingest ./cmd/ingest
	@cd telemetryService/golang && go build -o bin/telemetry-service ./cmd/telemetry-service
	@cd dashboard && pnpm build

restart:
	@echo "🚀 Restarting Docker services..."
	@docker compose --file docker-compose.yml down -v
	@docker compose --file docker-compose.yml build --no-cache
	@docker compose --file docker-compose.yml up --pull=always -d
	@echo "✅ Done! Check logs with: make logs"

restart-dev:
	@echo "🚀 Restarting Docker services..."
	@docker compose --file docker-compose.dev.yml down -v
	@docker compose --file docker-compose.dev.yml build --no-cache
	@docker compose --file docker-compose.dev.yml up -d
	@echo "✅ Done! Check logs with: make logs"

restart-lite:
	@echo "🚀 Restarting Dashboard..."
	@docker compose --file docker-compose.dev.yml build
	@docker compose --file docker-compose.dev.yml up -d
	@echo "✅ Done! Check logs with: make logs"

restart-p:
	@echo "🚀 Restarting Docker services..."
	@podman compose --file docker-compose.yml down -v
	@podman compose --file docker-compose.yml build --no-cache
	@podman compose --file docker-compose.yml up -d
	@echo "✅ Done! Check logs with: make logs"

restart-dev-p:
	@echo "🚀 Restarting Docker services..."
	@podman compose --file docker-compose.dev.yml down -v
	@podman compose --file docker-compose.dev.yml build --no-cache
	@podman compose --file docker-compose.dev.yml up -d
	@echo "✅ Done! Check logs with: make logs"

restart-lite-p:
	@echo "🚀 Restarting Dashboard..."
	@podman compose --file docker-compose.dev.yml build
	@podman compose --file docker-compose.dev.yml up -d
	@echo "✅ Done! Check logs with: make logs"

build-push-dashboard:
	@echo "🔨 Building dashboard image..."
	@docker build -t ghcr.io/ojparkinson/iracing-display:latest ./dashboard
	@echo "📤 Pushing ghcr.io/ojparkinson/iracing-display:latest..."
	@docker push ghcr.io/ojparkinson/iracing-display:latest
	@echo "✅ Dashboard image pushed."

build-push-telemetry:
	@echo "🔨 Building telemetry-service image..."
	@docker build -t ghcr.io/ojparkinson/iracing-telemetryservice:latest ./telemetryService/golang
	@echo "📤 Pushing ghcr.io/ojparkinson/iracing-telemetryservice:latest..."
	@docker push ghcr.io/ojparkinson/iracing-telemetryservice:latest
	@echo "✅ Telemetry service image pushed."

build-push: build-push-dashboard build-push-telemetry
	@echo "🎉 All images built and pushed."

# Upload sandbox (e2e/tests/netsim_test.go): ingest → toxiproxy → service → QuestDB in containers.
# Env: IBT_DIR, SUBSET_FILES, RUNS. Results feed learnings/upload-bottleneck.md.
e2e-netsim:
	@cd e2e && E2E_NETSIM=1 go test ./tests -run TestUploadNetworkProfiles -skip 'TestUploadNetworkProfiles/slow' -v -timeout 180m

e2e-resources:
	@cd e2e && E2E_NETSIM=1 go test ./tests -run TestUploadResourceLimits -v -timeout 180m

# QuestDB write protocol sweep (v1, v2, qwp, pgwire) × CPU tiers. Env: PROTOCOLS, IBT_DIR, SUBSET_FILES, RUNS.
e2e-protocols:
	@cd e2e && E2E_NETSIM=1 go test ./tests -run TestUploadProtocols -v -timeout 300m

# Prebuilt e2e images, for Docker (its API build lacks BuildKit). Then run e2e targets with E2E_PREBUILT=1.
e2e-images:
	@docker build -t iracingservice:latest telemetryService/golang
	@docker build -t iracing-ingest:e2e ingest/go
