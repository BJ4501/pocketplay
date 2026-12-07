// Package routes 提供 HTTP 路由的集中注册。
// 将路由定义从 main.go 中独立出来，便于后续按模块拆分和扩展。
package routes

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"pocketplay-server/config"
	"pocketplay-server/handlers"
	"pocketplay-server/middleware"

	"github.com/gin-gonic/gin"
)

// =============================================================================
// 路由注册入口
// =============================================================================

// maxMultipartMemory 是 multipart 表单在内存中缓存的上限（32 MiB）。
// 超出部分由 net/http 落到临时文件，因此单次上传不会把整个文件读进内存。
const maxMultipartMemory = 32 << 20

// Setup 在 gin.Engine 上注册所有路由和中间件。
// cfg 用于 handler 初始化和 middleware 配置。
func Setup(r *gin.Engine, cfg *config.Config) {
	// ---- 全局中间件 ----
	r.Use(middleware.CORSMiddleware(cfg.CORSAllowOrigin))
	r.Use(middleware.AccessModeMiddleware(cfg))

	// 将 config 注入 gin context，供 standalone handler 使用
	r.Use(func(c *gin.Context) {
		c.Set("config", cfg)
		c.Next()
	})

	// multipart 表单在内存中缓存的上限（不是允许上传的最大体积）。
	// 超过该阈值的部分会自动落到临时文件，避免大文件整个进内存导致 OOM。
	// 真正的上传体积限制在上传 handler 内用 http.MaxBytesReader 强制执行。
	r.MaxMultipartMemory = maxMultipartMemory

	// ---- API 路由组 ----
	api := r.Group("/api")

	// 初始化 handlers
	authHandler := handlers.NewAuthHandler(cfg)
	appsHandler := handlers.NewAppsHandler(cfg)

	// 公开路由（无需认证）
	registerPublicRoutes(api, authHandler, appsHandler)

	// 需要认证的路由
	registerAuthRoutes(api, cfg, authHandler, appsHandler)

	// ---- 前端静态文件服务（SPA 回退） ----
	r.NoRoute(serveFrontend())
}

// =============================================================================
// 公开路由
// =============================================================================

func registerPublicRoutes(api *gin.RouterGroup, authHandler *handlers.AuthHandler, appsHandler *handlers.AppsHandler) {
	// 应用浏览（公开模式下无需认证，login_required 模式由 AccessModeMiddleware 控制）
	api.GET("/apps", appsHandler.ListApps)
	api.GET("/apps/:id", appsHandler.GetApp)
	api.GET("/apps/categories", appsHandler.GetCategories)

	// 设置 & 下载 & 图标
	api.GET("/settings/public", handlers.GetPublicSettings)
	api.GET("/download/:id", handlers.ServeFile)
	api.GET("/apps/:id/icon", handlers.ServeAppIcon)
	api.GET("/apps/:id/versions/:versionId/icon", handlers.ServeVersionIcon)

	// 登录
	api.POST("/auth/login", authHandler.Login)
}

// =============================================================================
// 需要认证的路由
// =============================================================================

func registerAuthRoutes(api *gin.RouterGroup, cfg *config.Config, authHandler *handlers.AuthHandler, appsHandler *handlers.AppsHandler) {
	authed := api.Group("")
	authed.Use(middleware.AuthRequired(cfg))

	// 当前用户操作（所有已登录用户）
	authed.GET("/auth/me", authHandler.GetCurrentUser)
	authed.PUT("/auth/password", authHandler.ChangePassword)

	// ---- 管理员专属路由 ----
	admin := authed.Group("")
	admin.Use(middleware.AdminRequired())

	// 应用管理（仅管理员）
	admin.POST("/apps/upload", appsHandler.UploadApk)
	admin.PUT("/apps/:id", appsHandler.UpdateApp)
	admin.DELETE("/apps/:id", appsHandler.DeleteApp)
	admin.PUT("/apps/:id/default-version/:versionId", appsHandler.SetDefaultVersion)
	admin.DELETE("/apps/:id/versions/:versionId", appsHandler.DeleteVersion)

	// 用户管理（仅管理员）
	admin.GET("/users", handlers.ListUsers)
	admin.POST("/users", handlers.CreateUser)
	admin.PUT("/users/:id/role", handlers.UpdateUserRole)
	admin.DELETE("/users/:id", handlers.DeleteUser)

	// 系统设置（仅管理员）
	admin.PUT("/settings", handlers.UpdateSettings)
}

// =============================================================================
// 前端 SPA 静态文件服务
// =============================================================================

// frontendDistPath 是编译后的前端静态资源目录路径。
// 在 init() 中自动探测。
var frontendDistPath string

func init() {
	// 按优先级探测前端 dist 目录
	candidates := []string{
		"../pocketplay-web/dist",
		"dist",
		"./dist",
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			frontendDistPath = path
			return
		}
	}
}

// serveFrontend 返回处理前端 SPA 回退的中间件。
// 非 /api/ 路径的请求，如果对应文件不存在，回退到 index.html
// （以支持前端路由的 History Mode）。
func serveFrontend() gin.HandlerFunc {
	fileServer := http.FileServer(http.Dir(frontendDistPath))

	return func(c *gin.Context) {
		// API 路径不拦截
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Next()
			return
		}

		// 前端未构建时返回 404
		if frontendDistPath == "" {
			c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "Frontend not found (development mode)"})
			return
		}

		// 请求的文件存在则直接返回
		requestedPath := filepath.Join(frontendDistPath, c.Request.URL.Path)
		if info, err := os.Stat(requestedPath); err == nil && !info.IsDir() {
			// Vite 产物 /assets/* 带内容哈希，文件名变则内容变，可长期强缓存
			if strings.HasPrefix(c.Request.URL.Path, "/assets/") {
				c.Header("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(c.Writer, c.Request)
			return
		}

		// SPA 回退到 index.html
		c.Header("Cache-Control", "no-cache")
		http.ServeFile(c.Writer, c.Request, filepath.Join(frontendDistPath, "index.html"))
	}
}
