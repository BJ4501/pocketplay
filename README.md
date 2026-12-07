<p align="center">
  <img src="docs/pocketplay-logo.svg" alt="PocketPlay" width="96" height="107" />
</p>

<h1 align="center">PocketPlay - 自托管 APK 应用商店</h1>

<p align="center">
  PocketPlay — A self-hosted Android app store. Your apps, your rules.<br/>
  自托管 Android 应用商店，你的应用由你掌控。
</p>

## 技术栈

| 层级 | 技术 | 版本 |
|------|------|------|
| 后端 | Go + Gin + GORM | Go 1.26 / Gin 1.12 / GORM 1.26 |
| 前端 | React + TypeScript + Tailwind CSS | React 19 / TS 6 / Tailwind 4 |
| 构建 | Vite (Rolldown) | Vite 8 |
| 数据库 | SQLite | GORM Driver |
| PWA | vite-plugin-pwa | Workbox |
| 部署 | Docker 多阶段构建 | Alpine |

## 快速开始

### 方式一：Docker Compose（推荐）

镜像自动构建并发布至 GitHub Container Registry（GHCR），同时支持 `linux/amd64` 与 `linux/arm64`（适配常见 x86 服务器与 ARM NAS 设备），无需克隆仓库即可直接部署。

1. 新建目录并创建 `docker-compose.yml`：

```yaml
services:
  pocketplay:
    image: ghcr.io/bj4501/pocketplay:latest
    container_name: pocketplay
    ports:
      - "8080:8080"
    volumes:
      - pocketplay_data:/app/data
    environment:
      - TZ=Asia/Shanghai
      - PUID=1000
      - PGID=1000
      - SITE_NAME=PocketPlay
      - ACCESS_MODE=public
      # 可选：指定首次启动时管理员初始密码；留空则自动生成并在日志中打印一次
      # - ADMIN_PASSWORD=your-strong-password
    restart: unless-stopped

volumes:
  pocketplay_data:
```

> 如需锁定版本，可将 `latest` 替换为具体版本号（例如 `ghcr.io/bj4501/pocketplay:0.1.0`）；如需将数据直接存放在宿主机指定目录（如 NAS 路径 `/vol2/1000/Docker/pocketplay/data:/app/data`），直接替换 `volumes` 映射并按宿主机用户设置 `PUID`/`PGID`（默认 `1000:1000`）即可，无需手动调整目录权限（此时可删去底部的 `volumes: pocketplay_data:` 声明）。

2. 启动服务：

```bash
docker compose up -d
```

3. 获取管理员初始密码（若未设置 `ADMIN_PASSWORD`）：

```bash
docker compose logs pocketplay
```

4. 浏览器访问 http://localhost:8080 即可使用。

**升级到最新版本：**

```bash
docker compose pull
docker compose up -d
```

> 如需从本地源码自行构建镜像，可克隆仓库后取消根目录 `docker-compose.yml` 中的 `build` 注释并执行 `docker compose up -d --build`。

### 方式二：本地开发

**后端：**
```bash
cd server
go run .
```

**前端：**
```bash
cd web
yarn install --frozen-lockfile
yarn dev
```

前端开发服务器运行在 http://localhost:5173，自动代理 API 到后端 8080 端口。

### 方式三：本地构建后运行

```bash
# 先构建前端
cd web && yarn install --frozen-lockfile && yarn build
# 将前端产物放到后端目录（后端会从 dist/ 提供静态资源）
cp -r dist ../server/dist
# 再构建后端
cd ../server && CGO_ENABLED=0 go build -o pocketplay-server .
# 启动（需保证 dist/ 与二进制在同一目录，或存在 ../web/dist）
./pocketplay-server
```

> 说明：当前后端在运行时从磁盘 `dist/` 目录提供前端静态资源（按 `../web/dist` → `dist` → `./dist` 顺序探测），尚未使用 `go:embed` 打成真正的单文件。

## 默认账户

首次启动且用户表为空时会自动创建管理员账号：

| 用户名 | 密码 | 角色 |
|--------|------|------|
| admin | 取自 `ADMIN_PASSWORD` 环境变量；未设置时随机生成 18 位十六进制密码，并**仅在首次启动日志中打印一次** | 管理员 |

首次登录后请立即修改密码（如使用 Docker 部署且未指定 `ADMIN_PASSWORD`，可通过 `docker compose logs` 查看首次生成的密码）。

## 功能特性

- APK 上传与自动解析（包名、版本、权限、图标）
- 多版本管理，支持设置默认版本
- 访问模式切换：公开模式 / 登录模式
- 多用户权限：管理员 / 普通用户
- 响应式设计：桌面端 + 移动端自适应
- PWA 支持：可添加到主屏幕，离线缓存
- Docker 一键部署

## 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| PORT | 8080 | 服务端口 |
| PUID | 1000 | Docker 容器运行用户 UID（启动时自动修正 `/app/data` 权限并降权运行） |
| PGID | 1000 | Docker 容器运行用户组 GID |
| DB_PATH | data/pocketplay.db | SQLite 数据库路径 |
| UPLOAD_DIR | data/uploads | APK 文件上传目录 |
| SITE_NAME | PocketPlay | 站点名称（仅首次启动作为初始值，之后以数据库设置为准） |
| ACCESS_MODE | public | 访问模式 (public / login_required)，仅首次启动作为初始值 |
| MAX_UPLOAD_SIZE | 1073741824 | APK 上传大小上限（字节，默认 1 GiB），仅首次启动作为初始值 |
| ADMIN_PASSWORD | (留空随机生成) | 首次启动自动创建 `admin` 账号时的初始密码；未设置时随机生成并仅打印一次 |
| JWT_SECRET | (留空自动生成) | JWT 签名密钥；留空时随机生成并持久化到数据库，仅多实例共享 token 时才需显式设置 |

## 项目结构

```
PocketPlay/
├── server/                 # Go 后端
│   ├── main.go             # 入口
│   ├── config/             # 配置
│   ├── database/           # 数据库初始化
│   ├── models/             # 数据模型
│   ├── services/           # APK 解析服务
│   ├── handlers/           # API 处理器
│   ├── middleware/         # 认证/访问控制中间件
│   └── utils/              # JWT/响应工具
├── web/                    # React 前端
│   └── src/
│       ├── pages/          # 页面组件
│       ├── components/     # 通用组件
│       ├── layouts/        # 布局组件
│       ├── contexts/       # React Context
│       ├── atoms/          # Jotai 状态
│       ├── hooks/          # 自定义 Hooks
│       ├── services/       # API 调用
│       └── utils/          # 工具函数
├── docs/                   # 设计文档
├── Dockerfile
├── docker-compose.yml
└── Makefile
```
