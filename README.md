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
| 后端 | Go + Gin + GORM | Go 1.25 / Gin 1.12 / GORM 1.26 |
| 前端 | React + TypeScript + Tailwind CSS | React 19 / TS 6 / Tailwind 4 |
| 构建 | Vite (Rolldown) | Vite 8 |
| 数据库 | SQLite | GORM Driver |
| PWA | vite-plugin-pwa | Workbox |
| 部署 | Docker 多阶段构建 | Alpine |

## 快速开始

### 方式一：Docker（推荐）

```bash
docker compose up -d
```

访问 http://localhost:8080

### 方式二：本地开发

**后端：**
```bash
cd pocketplay-server
go run .
```

**前端：**
```bash
cd pocketplay-web
npm install
npm run dev
```

前端开发服务器运行在 http://localhost:5173，自动代理 API 到后端 8080 端口。

### 方式三：单二进制部署

```bash
# 先构建前端
cd pocketplay-web && npm install && npm run build
# 再构建后端（自动嵌入前端 dist/）
cd ../pocketplay-server && go build -o ../pocketplay-server .
# 启动
./pocketplay-server
```

## 默认账户

| 用户名 | 密码 | 角色 |
|--------|------|------|
| admin | admin123 | 管理员 |

首次启动后请立即修改默认密码。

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
| DB_PATH | data/pocketplay.db | SQLite 数据库路径 |
| UPLOAD_DIR | data/uploads | APK 文件上传目录 |
| SITE_NAME | PocketPlay | 站点名称 |
| ACCESS_MODE | public | 访问模式 (public / login) |
| JWT_SECRET | (内置) | JWT 签名密钥，生产环境务必修改 |

## 项目结构

```
PocketPlay/
├── pocketplay-server/      # Go 后端
│   ├── main.go             # 入口
│   ├── config/             # 配置
│   ├── database/           # 数据库初始化
│   ├── models/             # 数据模型
│   ├── services/           # APK 解析服务
│   ├── handlers/           # API 处理器
│   ├── middleware/         # 认证/访问控制中间件
│   └── utils/              # JWT/响应工具
├── pocketplay-web/         # React 前端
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
