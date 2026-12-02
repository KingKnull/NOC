FROM node:24-bookworm-slim AS console
WORKDIR /src/frontend
COPY frontend/package*.json ./
# Direct versions are pinned. Generate/review the lockfile before qualification.
RUN npm install --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.26.10-bookworm AS backend
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/noc-api ./cmd/noc-api
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/noc-worker ./cmd/noc-worker
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/nocctl ./cmd/nocctl
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/noc-neighbor-capture ./cmd/noc-neighbor-capture

FROM debian:trixie-slim AS runtime
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates postgresql-client-17 gnupg && rm -rf /var/lib/apt/lists/*
RUN groupadd --gid 10001 noc && useradd --uid 10001 --gid noc --home-dir /nonexistent --no-create-home --shell /usr/sbin/nologin noc
COPY --from=backend /out/ /usr/local/bin/
COPY --from=backend /src/backend/third_party/licenses/ /usr/share/licenses/aether-atlas/
COPY --from=console /src/frontend/dist/ /opt/noc/console/
USER 10001:10001
ENV NOC_ADDR=0.0.0.0:8728 NOC_FRONTEND_DIR=/opt/noc/console NOC_AUTH_MODE=oidc
EXPOSE 8728
ENTRYPOINT ["noc-api"]
