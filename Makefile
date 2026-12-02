GO ?= go
# The agent stamps this into its own build identity so `noc-osquery-agent
# version` answers "which agent is installed here" without guessing.
AGENT_VERSION ?= development
# Same stamping for the Zeek sensor, whose build identity must also be readable
# from the host that runs it.
SENSOR_VERSION ?= development
NODE ?= node
COMPOSE = docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml

.PHONY: dev forwarder-status install check test build licenses configure images up redeploy migrate down schema-test verify
dev:
	npm run dev
forwarder-status:
	python3 scripts/inspect-local-splunk-forwarder.py
install:
	npm install --prefix frontend --no-audit --no-fund
check:
	python3 scripts/check-release-inputs.py
	npm --prefix frontend run check
	cd backend && $(GO) vet ./...
test:
	npm --prefix frontend run test
	cd backend && $(GO) test ./... -count=1
	python3 -m unittest discover -s tests/integration -v
schema-test:
	python3 -m unittest discover -s tests/integration -v
licenses:
	mkdir -p bin/licenses
	cp backend/third_party/licenses/*.txt bin/licenses/
build: licenses
	mkdir -p bin
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-api ./cmd/noc-api
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-worker ./cmd/noc-worker
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/nocctl ./cmd/nocctl
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-log-evidence-verify ./cmd/noc-log-evidence-verify
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-log-collector ./cmd/noc-log-collector
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-log-archive ./cmd/noc-log-archive
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-wal-decode ./cmd/noc-wal-decode
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/aether-sentinel ./cmd/aether-sentinel
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-neighbor-capture ./cmd/noc-neighbor-capture
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-osquery-agent ./cmd/noc-osquery-agent
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-zeek-sensor ./cmd/noc-zeek-sensor
	npm --prefix frontend run build
	@printf '%s\n' "Build complete: bin/* and frontend/dist updated. If serving via Docker Compose, run 'make redeploy'. If running 'make dev', restart the dev server."
agent:
	mkdir -p bin
	cd backend && $(GO) build -buildvcs=false -trimpath \
		-ldflags "-X main.buildVersion=$(AGENT_VERSION)" -o ../bin/noc-osquery-agent ./cmd/noc-osquery-agent
	@printf '%s\n' "Agent built: bin/noc-osquery-agent ($(AGENT_VERSION)). Verify with 'bin/noc-osquery-agent version'."
sensor:
	mkdir -p bin
	cd backend && $(GO) build -buildvcs=false -trimpath \
		-ldflags "-X main.buildVersion=$(SENSOR_VERSION)" -o ../bin/noc-zeek-sensor ./cmd/noc-zeek-sensor
	@printf '%s\n' "Sensor built: bin/noc-zeek-sensor ($(SENSOR_VERSION)). Verify with 'bin/noc-zeek-sensor version'."
configure:
	$(NODE) deployment/configure.mjs
images:
	$(COMPOSE) build api
up:
	$(COMPOSE) up -d
redeploy: images
	$(COMPOSE) up -d --force-recreate api worker
migrate:
	$(COMPOSE) run --rm nocctl migrate
down:
	$(COMPOSE) down
verify:
	$(MAKE) check test build
