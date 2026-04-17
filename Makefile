SHELL := /bin/sh
DATABASE_URL ?= postgres://upgradescope:upgradescope@localhost:5432/upgradescope?sslmode=disable
MIGRATIONS_DIR ?= migrations
UPGRADE_SCOPE_DIR := apps/upgrade-scope
UPGRADE_SCOPE_BACKEND_DIR := $(UPGRADE_SCOPE_DIR)/backend
UPGRADE_SCOPE_FRONTEND_DIR := $(UPGRADE_SCOPE_DIR)/frontend
HN_WATCHER_DIR := apps/hn-watcher
export DATABASE_URL
export MIGRATIONS_DIR

.PHONY: upgrade-scope-api upgrade-scope-web upgrade-scope-pages-build hn-watcher-sync hn-watcher-web hn-watcher-build hn-watcher-deploy hn-watcher-agent-install hn-watcher-agent-uninstall api web db-up compose-up compose-down migrate poll build-api-image pages-build hn-sync hn-web hn-build hn-publish-deploy hn-publish-agent-install hn-publish-agent-uninstall

upgrade-scope-api:
	cd $(UPGRADE_SCOPE_BACKEND_DIR) && go run ./cmd/api

api: upgrade-scope-api

upgrade-scope-web:
	cd $(UPGRADE_SCOPE_FRONTEND_DIR) && npm install && npm run dev

web: upgrade-scope-web

db-up:
	docker compose up -d postgres

compose-up:
	docker compose up -d postgres api

compose-down:
	docker compose down

migrate:
	cd $(UPGRADE_SCOPE_BACKEND_DIR) && go run ./cmd/migrate

poll:
	cd $(UPGRADE_SCOPE_BACKEND_DIR) && go run ./cmd/poller

build-api-image:
	docker build -f $(UPGRADE_SCOPE_BACKEND_DIR)/Dockerfile -t upgrade-scope-api:dev .

upgrade-scope-pages-build:
	cd $(UPGRADE_SCOPE_FRONTEND_DIR) && npm install && npm run build

pages-build: upgrade-scope-pages-build

hn-watcher-sync:
	cd $(HN_WATCHER_DIR) && npm install && npm run sync

hn-sync: hn-watcher-sync

hn-watcher-web:
	cd $(HN_WATCHER_DIR) && npm install && npm run dev

hn-web: hn-watcher-web

hn-watcher-build:
	cd $(HN_WATCHER_DIR) && npm install && npm run build

hn-build: hn-watcher-build

hn-watcher-deploy:
	./scripts/publish-hn-watchers.sh

hn-publish-deploy: hn-watcher-deploy

hn-watcher-agent-install:
	./scripts/install-hn-publish-launchd.sh

hn-publish-agent-install: hn-watcher-agent-install

hn-watcher-agent-uninstall:
	./scripts/uninstall-hn-publish-launchd.sh

hn-publish-agent-uninstall: hn-watcher-agent-uninstall
