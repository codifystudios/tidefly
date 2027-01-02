# =============================================================================
# Dashboard, which the plane has built in
# =============================================================================
FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS web
WORKDIR /app
RUN npm install -g pnpm@12.30.1
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json apps/web/
RUN pnpm install --frozen-lockfile --ignore-scripts
COPY apps/web apps/web
RUN pnpm --filter web run build

# =============================================================================
# Build Stage
# =============================================================================
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata

# Dependencies cachen
COPY go.mod go.sum ./
RUN --mount=type=cache,id=gomod,target=/go/pkg/mod \
    go mod download && go mod verify

COPY . .
COPY --from=web /app/apps/web/build/ internal/plane/webui/files/

ARG VERSION=v0.0.1-alpha.1
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
# Set by buildx for each platform; the build itself runs natively.
ARG TARGETARCH

# Main binary
RUN --mount=type=cache,id=gomod,target=/go/pkg/mod \
    --mount=type=cache,id=gobuild,target=/root/.cache/go-build \
    mkdir -p /out && \
    CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} \
    go build \
      -trimpath \
      -ldflags="-s -w \
        -X github.com/codifystudios/tidefly/internal/plane/platform/version.Version=${VERSION} \
        -X github.com/codifystudios/tidefly/internal/plane/platform/version.Commit=${COMMIT} \
        -X github.com/codifystudios/tidefly/internal/plane/platform/version.BuildDate=${BUILD_DATE}" \
      -o /out/tidefly-plane \
      ./cmd/tidefly-plane

# Healthcheck binary
RUN --mount=type=cache,id=gomod,target=/go/pkg/mod \
    --mount=type=cache,id=gobuild,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} \
    go build \
      -trimpath \
      -ldflags="-s -w" \
      -o /out/healthcheck \
      ./cmd/healthcheck

# =============================================================================
# Runtime Stage - scratch
# =============================================================================
FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo
WORKDIR /app
COPY --from=builder /out/tidefly-plane .
COPY --from=builder /out/healthcheck .
# podman-compose runs every check through a shell, which scratch has not.
COPY --from=builder /out/healthcheck /bin/sh

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown

LABEL org.opencontainers.image.title="tidefly-plane" \
      org.opencontainers.image.description="Tidefly Plane - container management backend" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.source="https://github.com/codifystudios/tidefly" \
      org.opencontainers.image.licenses="AGPL-3.0"

EXPOSE 8181 7443

HEALTHCHECK --interval=10s --timeout=5s --start-period=30s --retries=5 \
    CMD ["/app/healthcheck"]

ENTRYPOINT ["/app/tidefly-plane"]