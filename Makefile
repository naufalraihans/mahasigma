SHELL := /bin/bash

API_MAIN := ./cmd/api
API_LINUX_BIN := dist/mahasigma-api-linux-amd64
FE_DEPLOY_SCRIPT := deployment/deploy_fe.py
VPS_ENV ?= deployment/.env
PYTHON ?= python
BUN ?= bun
PUBLIC_API_BASE_URL ?= https://api.mahasigma.cloud

.PHONY: dev build build-linux deploy deploy-api deploy-fe test fmt fmt-check vet check gen migrate-up migrate-down migrate-status seed-admin seed-content fe-install fe-dev fe-build fe-check fe-test fe-brand

dev:
	@set -a; if [ -f .env ]; then . ./.env; fi; set +a; \
	cd backend && go run $(API_MAIN)

build:
	mkdir -p dist
	cd backend && go build -o ../dist/mahasigma-api $(API_MAIN)

build-linux:
	mkdir -p dist
	cd backend && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o ../$(API_LINUX_BIN) $(API_MAIN)

deploy: check deploy-api deploy-fe

deploy-api: build-linux
	$(PYTHON) deployment/deploy_api.py --env-file $(VPS_ENV) --binary $(API_LINUX_BIN) --unit deployment/mahasigma-api.service

deploy-fe: fe-check fe-test fe-build
	$(PYTHON) $(FE_DEPLOY_SCRIPT) --env-file $(VPS_ENV) --build-dir apps/build

test:
	@set -a; if [ -f .env ]; then . ./.env; fi; set +a; \
	cd backend && go test ./...

fmt:
	gofmt -w backend

fmt-check:
	@files="$$(gofmt -l backend)" || exit $$?; \
	if [ -n "$$files" ]; then \
		printf '%s\n' "$$files"; \
		exit 1; \
	fi

vet:
	cd backend && go vet ./...

check: fmt-check vet test build

gen:
	cd backend && go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

migrate-up:
	@set -a; if [ -f .env ]; then . ./.env; fi; set +a; \
	cd backend && go run $(API_MAIN) migrate up

migrate-down:
	@set -a; if [ -f .env ]; then . ./.env; fi; set +a; \
	cd backend && go run $(API_MAIN) migrate down

migrate-status:
	@set -a; if [ -f .env ]; then . ./.env; fi; set +a; \
	cd backend && go run $(API_MAIN) migrate status

seed-admin:
	@set -o pipefail; set -a; if [ -f .env ]; then . ./.env; fi; set +a; \
	if [ -z "$$SEED_ADMIN_EMAIL" ] || [ -z "$$SEED_ADMIN_PASSWORD" ]; then \
		printf 'SEED_ADMIN_EMAIL and SEED_ADMIN_PASSWORD are required\n' >&2; exit 1; \
	fi; \
	seed_admin_password="$$SEED_ADMIN_PASSWORD"; unset SEED_ADMIN_PASSWORD; \
	printf '%s' "$$seed_admin_password" | (cd backend && go run $(API_MAIN) seed-admin)

seed-content:
	@set -a; if [ -f .env ]; then . ./.env; fi; set +a; \
	cd backend && go run $(API_MAIN) seed-content

FE_DEPS := apps/node_modules

$(FE_DEPS): apps/package.json apps/bun.lock
	cd apps && $(BUN) install --frozen-lockfile

fe-install:
	cd apps && $(BUN) install --frozen-lockfile

fe-dev: $(FE_DEPS)
	cd apps && $(BUN) run dev

fe-build: $(FE_DEPS)
	cd apps && PUBLIC_API_BASE_URL=$(PUBLIC_API_BASE_URL) $(BUN) run --bun build

fe-check: $(FE_DEPS)
	cd apps && $(BUN) run check

fe-test: $(FE_DEPS)
	cd apps && $(BUN) test

fe-brand:
	cd apps && $(PYTHON) infra/scripts/brand-assets.py --master static/brand/mahasigma-mark-master.png --out static
