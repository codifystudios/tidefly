# =============================================================================
# Build Stage
# =============================================================================
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN --mount=type=cache,id=gomod-agent,target=/go/pkg/mod \
    go mod download && go mod verify

COPY . .

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
ARG TARGETOS
# Without a default, so that buildx sets it for each platform.
ARG TARGETARCH

RUN --mount=type=cache,id=gomod-agent,target=/go/pkg/mod \
    --mount=type=cache,id=gobuild-agent,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build \
      -trimpath \
      -ldflags="-s -w \
        -X main.version=${VERSION}" \
      -o /out/tidefly-agent \
      ./cmd/tidefly-agent

# =============================================================================
# Runtime Stage — scratch
# =============================================================================
FROM scratch

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=builder /out/tidefly-agent /tidefly-agent

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown

LABEL org.opencontainers.image.title="tidefly-agent" \
      org.opencontainers.image.description="Tidefly Agent — worker node daemon" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.source="https://github.com/codifystudios/tidefly" \
      org.opencontainers.image.licenses="AGPL-3.0"

VOLUME ["/etc/tidefly-agent"]

ENTRYPOINT ["/tidefly-agent"]