# GAUS — common commands. Run `make help`.
SHELL := /bin/bash
COMPOSE := docker compose
API := $(COMPOSE) exec api /gaus-api

.DEFAULT_GOAL := help
.PHONY: help env up down restart ps logs seed seed-demo admin admin-reset check test-web test-api build-web dev-db dev-api dev-web destroy

help: ## Show this help
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  \033[1m%-12s\033[0m %s\n", $$1, $$2}'

env: ## Create .env with random secrets (does nothing if .env exists)
	@if [ -f .env ]; then echo ".env already exists, left unchanged"; exit 0; fi; \
	cp .env.example .env; \
	sed -i.bak \
	  -e "s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$$(openssl rand -hex 24)/" \
	  -e "s/^SESSION_SECRET=.*/SESSION_SECRET=$$(openssl rand -hex 32)/" \
	  -e "s/^PREVIEW_SECRET=.*/PREVIEW_SECRET=$$(openssl rand -hex 32)/" .env && rm -f .env.bak; \
	chmod 600 .env; echo ".env created with fresh secrets"

up: ## Build and start everything, wait until all services are healthy
	$(COMPOSE) up -d --build --wait

down: ## Stop containers (data volumes are kept)
	$(COMPOSE) down

restart: ## Restart containers without rebuilding (data survives)
	$(COMPOSE) restart && $(COMPOSE) up -d --wait

ps: ## Service status and health
	$(COMPOSE) ps

logs: ## Follow logs
	$(COMPOSE) logs -f --tail=100

seed: ## Load real GAUS facts only (contacts, categories, services)
	$(API) seed --base /app/seed/base.json

seed-demo: ## Load real facts plus the marked demo catalogue and its images
	$(API) seed --base /app/seed/base.json --demo /app/demo/seed.json --demo-media /app/demo/media

admin: ## Create the first admin: make admin EMAIL=name@example.com (password is asked, not echoed)
	@test -n "$(EMAIL)" || { echo "usage: make admin EMAIL=name@example.com"; exit 1; }
	$(API) admin create --email "$(EMAIL)"

admin-reset: ## Reset an admin password: make admin-reset EMAIL=...
	@test -n "$(EMAIL)" || { echo "usage: make admin-reset EMAIL=name@example.com"; exit 1; }
	$(API) admin reset-password --email "$(EMAIL)"

check: test-web test-api ## Typecheck, unit tests and build for both apps

test-web: ## Astro typecheck and unit tests
	cd web && npm run typecheck && npm test

build-web: ## Production build of the site
	cd web && npm run build

test-api: ## Go vet and tests (integration tests need TEST_DATABASE_URL)
	cd api && go vet ./... && go test ./...

# --- local development without Docker for the apps -------------------------
dev-db: ## Start only PostgreSQL from compose, published on 127.0.0.1:55432
	$(COMPOSE) run -d --rm --name gaus-dev-db -p 127.0.0.1:55432:5432 db

dev-api: ## Run the API locally (needs DATABASE_URL etc. in your shell)
	cd api && go run ./cmd/gaus-api serve

dev-web: ## Run Astro dev server; API_MODE=fixtures works without the API
	cd web && ASTRO_DEV_BACKGROUND=0 npx astro dev --host 127.0.0.1 --port 4321

destroy: ## Stop and DELETE all data volumes (database and uploaded images). Asks first
	@read -p "Delete the database and all uploaded images? Type 'yes': " a; [ "$$a" = yes ] && $(COMPOSE) down -v || echo "cancelled"
