ROOT_DIR ?= $(HOME)
PORT ?= 8090
DB_PATH ?= ./data/control_tower.db

.PHONY: dev-backend dev-frontend build test

dev-backend:
	cd backend && go run ./cmd/server -root "$(ROOT_DIR)" -port $(PORT) -db ../data/control_tower.db

dev-frontend:
	cd frontend && npm run dev

build:
	cd frontend && npm run build
	cd backend && go build -o bin/control-tower ./cmd/server

test:
	cd backend && go test -v ./...
	cd frontend && npm run build
