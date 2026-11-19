GO ?= go
NODE ?= node
COMPOSE = docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml

.PHONY: dev install check test build configure images up redeploy migrate down schema-test verify
dev:
	npm run dev
install:
	npm install --prefix frontend --no-audit --no-fund
check:
	npm --prefix frontend run check
	cd backend && $(GO) vet ./...
test:
	npm --prefix frontend run test
	cd backend && $(GO) test ./... -count=1
	python3 -m unittest discover -s tests/integration -v
schema-test:
	python3 -m unittest discover -s tests/integration -v
build:
	mkdir -p bin
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-api ./cmd/noc-api
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-worker ./cmd/noc-worker
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/nocctl ./cmd/nocctl
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-log-evidence-verify ./cmd/noc-log-evidence-verify
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-log-collector ./cmd/noc-log-collector
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-wal-decode ./cmd/noc-wal-decode
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/aether-sentinel ./cmd/aether-sentinel
	cd backend && $(GO) build -buildvcs=false -trimpath -o ../bin/noc-neighbor-capture ./cmd/noc-neighbor-capture
	npm --prefix frontend run build
	@printf '%s\n' "Build complete: bin/* and frontend/dist updated. If serving via Docker Compose, run 'make redeploy'. If running 'make dev', restart the dev server."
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
