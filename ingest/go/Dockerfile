# Ingest CLI image, used by the e2e network/resource sandbox (e2e/tests/netsim_test.go).
FROM golang:1.27.1-alpine AS builder

ARG TARGETARCH

WORKDIR /build

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .

# The CLI log.Fatal()s without a .env in its working dir; config comes from the container env instead.
RUN --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache/go-build \
  CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build \
  -o /out/ingest \
  -trimpath \
  -ldflags="-w -s" \
  ./cmd/ingest \
  && touch /out/.env

FROM gcr.io/distroless/static:nonroot

WORKDIR /app
COPY --from=builder /out/ /app/

USER nonroot:nonroot

ENTRYPOINT ["/app/ingest"]
