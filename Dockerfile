# Multi-stage build for PocketPlay
# Stage 1: Build frontend (cd web && yarn install && yarn build)
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder
WORKDIR /app/web
COPY web/package.json web/yarn.lock ./
RUN yarn install --frozen-lockfile
COPY web/ ./
RUN yarn build

# Stage 2: Build backend (cp dist → server/dist, then go build)
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS backend-builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /app/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
COPY --from=frontend-builder /app/web/dist ./dist
# -trimpath 去掉构建机绝对路径，-ldflags="-s -w" 去掉调试符号与 DWARF，减小体积
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o pocketplay-server .

# Stage 3: Runtime (./pocketplay-server)
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget su-exec
WORKDIR /app
COPY --from=backend-builder /app/server/pocketplay-server .
COPY --from=backend-builder /app/server/dist ./dist
COPY docker-entrypoint.sh /app/docker-entrypoint.sh

# 兼容 Windows 检出可能带来的 CRLF，并赋予执行权限；
# 容器启动后由 docker-entrypoint.sh 依据 PUID/PGID（默认 1000:1000）修正数据目录权限并降权运行。
RUN sed -i 's/\r$//' /app/docker-entrypoint.sh \
  && chmod +x /app/docker-entrypoint.sh \
  && mkdir -p data/uploads/apk data/uploads/icons

EXPOSE 8080
ENV PORT=8080
ENV PUID=1000
ENV PGID=1000
ENV DB_PATH=data/pocketplay.db
ENV UPLOAD_DIR=data/uploads
ENV SITE_NAME=PocketPlay
ENV ACCESS_MODE=public
# 不设置 JWT_SECRET：留空时后端会随机生成并持久化到数据目录。
# 仅当需要多实例共享 token 时，才在部署时显式注入 JWT_SECRET。

VOLUME ["/app/data"]

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget --quiet --tries=1 --spider http://localhost:8080/api/settings/public || exit 1

ENTRYPOINT ["/app/docker-entrypoint.sh"]
