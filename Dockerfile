FROM node:24-bookworm-slim@sha256:f3690d9da7fcdea20facb2f14f08cbd0f6e442164d8b4bae44f11e850597b48f AS console
WORKDIR /src/frontend
COPY frontend/package*.json ./
# Refuse manifest/lockfile drift rather than resolving a different dependency set.
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
# Console rules consume the same reviewed registry as the backend.
COPY backend/internal/logintel/attack_mappings.json /src/backend/internal/logintel/attack_mappings.json
RUN npm run build
RUN node scripts/build-release-notices.mjs /release-notices/npm

FROM golang:1.26.11-bookworm@sha256:ea47ee45f1284d60f9cc09cb2c3bb4f508c256b640bd8bb30342ff13d1adcb52 AS backend
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/noc-api ./cmd/noc-api
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/noc-worker ./cmd/noc-worker
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/nocctl ./cmd/nocctl
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/noc-neighbor-capture ./cmd/noc-neighbor-capture
COPY scripts/build-release-notices.go /src/scripts/build-release-notices.go
RUN go run ../scripts/build-release-notices.go /release-notices/go

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS runtime
COPY deployment/runtime-snapshot.list deployment/runtime-packages.amd64.lock deployment/runtime-debs.amd64.sha256 /tmp/atlas-runtime-inputs/
COPY scripts/install-runtime-packages.sh /tmp/install-runtime-packages.sh
RUN sh /tmp/install-runtime-packages.sh /tmp/atlas-runtime-inputs && rm -rf /tmp/atlas-runtime-inputs /tmp/install-runtime-packages.sh
RUN groupadd --gid 10001 noc && useradd --uid 10001 --gid noc --home-dir /nonexistent --no-create-home --shell /usr/sbin/nologin noc
COPY --from=backend /out/ /usr/local/bin/
COPY --from=backend /src/backend/third_party/licenses/ /usr/share/licenses/aether-atlas/
COPY --from=backend /release-notices/go/ /usr/share/licenses/aether-atlas/go/
COPY --from=console /release-notices/npm/ /usr/share/licenses/aether-atlas/npm/
COPY --from=console /src/frontend/dist/ /opt/noc/console/
USER 10001:10001
ENV NOC_ADDR=0.0.0.0:8728 NOC_FRONTEND_DIR=/opt/noc/console NOC_AUTH_MODE=oidc
EXPOSE 8728
ENTRYPOINT ["noc-api"]
