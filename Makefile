.PHONY: all dev dev-server dev-web build build-web build-server docker-build docker-run docker-stop clean start-server

all: build

# Development - run backend and frontend separately
dev-server:
	cd pocketplay-server && go run .

dev-web:
	cd pocketplay-web && yarn dev

# 一键开发：后端(后台) + 前端(前台)。
# 注意：退出前端(Ctrl-C)后，后台的 go 进程需手动停止（或改用两个终端分别跑 dev-server / dev-web）。
dev:
	@echo "后端(后台) http://localhost:8080 + 前端(前台) http://localhost:5173"
	cd pocketplay-server && go run . & cd pocketplay-web && yarn dev

# Build frontend
build-web:
	cd pocketplay-web && yarn install --frozen-lockfile && yarn build

# Build backend (requires frontend to be built first)
build-server: build-web
	cp -r pocketplay-web/dist pocketplay-server/dist
	cd pocketplay-server && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o pocketplay-server .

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
