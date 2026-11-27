ROOT_DIR ?= $(HOME)
PORT ?= 8090
DB_PATH ?= ./data/control_tower.db

.PHONY: start run start-open install-service uninstall-service dev-backend dev-frontend build test

start:
	./start.sh --port $(PORT) --root "$(ROOT_DIR)"

run: start

start-open:
	./start.sh --open --port $(PORT) --root "$(ROOT_DIR)"

install-service:
	./scripts/install-macos-service.sh install

uninstall-service:
	./scripts/install-macos-service.sh uninstall

dev-backend:
	cd backend && go run ./cmd/server -root "$(ROOT_DIR)" -port $(PORT) -db ../data/control_tower.db -harness-core ../harness-core -ci-templates ../ci-templates

dev-frontend:
	cd frontend && npm run dev

build:
	cd frontend && npm run build
	cd backend && go build -o bin/control-tower ./cmd/server

test:
	cd backend && go test -v ./...
	cd frontend && npm run build
