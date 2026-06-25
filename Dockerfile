# Multi-stage build for PocketPlay
# Stage 1: Build frontend (cd pocketplay-web && npm install && npm run build)
FROM node:22-alpine AS frontend-builder
WORKDIR /app/pocketplay-web
COPY pocketplay-web/package.json pocketplay-web/package-lock.json* ./
RUN npm install
COPY pocketplay-web/ ./
RUN npm run build

# Stage 2: Build backend (cp dist → pocketplay-server/dist, then go build)
FROM golang:1.26-alpine AS backend-builder
WORKDIR /app/pocketplay-server
COPY pocketplay-server/go.mod pocketplay-server/go.sum ./
RUN go mod download
COPY pocketplay-server/ ./
COPY --from=frontend-builder /app/pocketplay-web/dist ./dist
RUN CGO_ENABLED=0 go build -o pocketplay-server .

# Stage 3: Runtime (./pocketplay-server)
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget
WORKDIR /app
COPY --from=backend-builder /app/pocketplay-server/pocketplay-server .
COPY --from=backend-builder /app/pocketplay-server/dist ./dist
RUN mkdir -p data/uploads/apk data/uploads/icons

EXPOSE 8080
ENV PORT=8080
ENV DB_PATH=data/pocketplay.db
ENV UPLOAD_DIR=data/uploads
ENV SITE_NAME=PocketPlay
ENV ACCESS_MODE=public
ENV JWT_SECRET=change-this-secret-in-production

VOLUME ["/app/data"]

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget --quiet --tries=1 --spider http://localhost:8080/api/settings/public || exit 1

ENTRYPOINT ["./pocketplay-server"]
