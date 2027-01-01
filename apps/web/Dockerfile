FROM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e3342 AS base
WORKDIR /app
RUN npm install -g pnpm@12.30.1
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json apps/web/

FROM base AS builder
RUN pnpm install --frozen-lockfile --ignore-scripts
COPY apps/web apps/web
ARG VERSION=dev
ENV PUBLIC_VERSION=${VERSION}
RUN pnpm --filter web run prepare && pnpm --filter web run build

FROM base AS runtime
RUN pnpm install --frozen-lockfile --prod --ignore-scripts
COPY --from=builder /app/apps/web/build ./apps/web/build
WORKDIR /app/apps/web

ARG VERSION=dev
LABEL org.opencontainers.image.title="tidefly-ui" \
      org.opencontainers.image.description="Tidefly Dashboard" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.source="https://github.com/codifystudios/tidefly" \
      org.opencontainers.image.licenses="AGPL-3.0"

ENV NODE_ENV=production \
    PORT=3000 \
    HOST=0.0.0.0

EXPOSE 3000

HEALTHCHECK --interval=10s --timeout=3s --start-period=15s --retries=3 \
    CMD node -e "require('http').get('http://localhost:3000/', r => process.exit(r.statusCode < 500 ? 0 : 1)).on('error', () => process.exit(1))"

CMD ["node", "build"]
