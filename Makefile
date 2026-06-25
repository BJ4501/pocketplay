.PHONY: all dev build docker-build run clean

all: build

# Development - run backend and frontend separately
dev-server:
	cd pocketplay-server && go run .

dev-web:
	cd pocketplay-web && npm run dev

dev: dev-server dev-web

# Build frontend
build-web:
	cd pocketplay-web && npm install && npm run build

# Build backend (requires frontend to be built first)
build-server: build-web
	cp -r pocketplay-web/dist pocketplay-server/dist
	cd pocketplay-server && CGO_ENABLED=0 go build -o pocketplay-server .

build: build-server

# Docker
docker-build:
	docker build -t pocketplay .

docker-run:
	docker compose up -d

docker-stop:
	docker compose down

# Clean
clean:
	rm -f pocketplay-server/pocketplay-server
	rm -rf pocketplay-web/dist
	rm -rf pocketplay-server/pocketplay-server.exe

# Quick start (dev mode)
start-server:
	cd pocketplay-server && go run .
