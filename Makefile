.PHONY: build restart logs build-push build-push-dashboard build-push-telemetry e2e-netsim e2e-resources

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
