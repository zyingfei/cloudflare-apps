SHELL := /bin/sh
DATABASE_URL ?= postgres://contextindex:contextindex@localhost:5432/contextindex?sslmode=disable
MIGRATIONS_DIR ?= migrations
CONTEXT_INDEX_DIR := apps/context-index
CONTEXT_INDEX_BACKEND_DIR := $(CONTEXT_INDEX_DIR)/backend
CONTEXT_INDEX_FRONTEND_DIR := $(CONTEXT_INDEX_DIR)/frontend
HN_WATCHER_DIR := apps/hn-watcher
export DATABASE_URL
export MIGRATIONS_DIR

.PHONY: context-index-api context-index-web context-index-pages-build hn-watcher-sync hn-watcher-web hn-watcher-build hn-watcher-deploy hn-watcher-agent-install hn-watcher-agent-uninstall api web db-up compose-up compose-down migrate poll build-api-image pages-build hn-sync hn-web hn-build hn-publish-deploy hn-publish-agent-install hn-publish-agent-uninstall

context-index-api:
	cd $(CONTEXT_INDEX_BACKEND_DIR) && go run ./cmd/api

api: context-index-api

context-index-web:
	cd $(CONTEXT_INDEX_FRONTEND_DIR) && npm install && npm run dev

web: context-index-web

db-up:
	docker compose up -d postgres

compose-up:
	docker compose up -d postgres api

compose-down:
	docker compose down

migrate:
	cd $(CONTEXT_INDEX_BACKEND_DIR) && go run ./cmd/migrate

poll:
	cd $(CONTEXT_INDEX_BACKEND_DIR) && go run ./cmd/poller

build-api-image:
	docker build -f $(CONTEXT_INDEX_BACKEND_DIR)/Dockerfile -t context-index-api:dev .

context-index-pages-build:
	cd $(CONTEXT_INDEX_FRONTEND_DIR) && npm install && npm run build

pages-build: context-index-pages-build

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
