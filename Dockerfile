# Multi-stage build for PocketPlay
# Stage 1: Build frontend (cd pocketplay-web && yarn install && yarn build)
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder
WORKDIR /app/pocketplay-web
COPY pocketplay-web/package.json pocketplay-web/yarn.lock ./
RUN yarn install --frozen-lockfile
COPY pocketplay-web/ ./
RUN yarn build

# Stage 2: Build backend (cp dist → pocketplay-server/dist, then go build)
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS backend-builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /app/pocketplay-server
COPY pocketplay-server/go.mod pocketplay-server/go.sum ./
RUN go mod download
COPY pocketplay-server/ ./
COPY --from=frontend-builder /app/pocketplay-web/dist ./dist
# -trimpath 去掉构建机绝对路径，-ldflags="-s -w" 去掉调试符号与 DWARF，减小体积
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o pocketplay-server .

# Stage 3: Runtime (./pocketplay-server)
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget
WORKDIR /app
COPY --from=backend-builder /app/pocketplay-server/pocketplay-server .
COPY --from=backend-builder /app/pocketplay-server/dist ./dist

# 以非 root 用户运行，降低容器逃逸放大面并避免挂载卷时宿主机权限混乱。
# chown 需在声明 VOLUME 之前完成，命名卷首次创建时才会继承 app 的属主。
RUN addgroup -S app && adduser -S -G app app \
  && mkdir -p data/uploads/apk data/uploads/icons \
  && chown -R app:app /app
USER app

EXPOSE 8080
ENV PORT=8080
ENV DB_PATH=data/pocketplay.db
ENV UPLOAD_DIR=data/uploads
ENV SITE_NAME=PocketPlay
ENV ACCESS_MODE=public
# 不设置 JWT_SECRET：留空时后端会随机生成并持久化到数据目录。
# 仅当需要多实例共享 token 时，才在部署时显式注入 JWT_SECRET。

VOLUME ["/app/data"]

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget --quiet --tries=1 --spider http://localhost:8080/api/settings/public || exit 1

ENTRYPOINT ["./pocketplay-server"]
