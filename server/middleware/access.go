package middleware

import (
	"net/http"
	"strings"

	"pocketplay-server/config"
	"pocketplay-server/database"
	"pocketplay-server/utils"

	"github.com/gin-gonic/gin"
)

// CORSMiddleware 提供跨域支持。
// allowOrigin 由配置 CORS_ALLOW_ORIGIN 提供，默认 "*"；生产环境建议设为前端实际部署域名。
func CORSMiddleware(allowOrigin string) gin.HandlerFunc {
	if allowOrigin == "" {
		allowOrigin = "*"
	}
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", allowOrigin)
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization")
		c.Header("Access-Control-Expose-Headers", "Content-Disposition")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}

// AccessModeMiddleware 根据数据库中的 access_mode 设置控制访问权限。
//
// 逻辑说明：
//   - 非 /api/ 请求（前端静态资源、SPA 页面）始终放行，否则登录模式下用户连登录页都打不开
//   - 公开模式 (public)：本中间件一律放行，写操作由路由组上的 AuthRequired 鉴权
//   - 登录模式 (login_required)：所有请求必须携带有效 JWT，白名单路径除外；
//     ?token= 只对图标与下载 GET 生效
//   - 白名单路径始终放行：/api/auth/login, /api/settings/public, OPTIONS 请求
func AccessModeMiddleware(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path

		// 静态资源与前端页面不做访问模式拦截：浏览器首次打开站点时无法携带
		// Authorization 头，若在此拦截会导致 index.html / JS / CSS 全部 401，
		// 登录页都无法加载。
		if !strings.HasPrefix(path, "/api/") {
			c.Next()
			return
		}

		// 白名单：始终放行（登录接口、公开设置、OPTIONS）
		if path == "/api/auth/login" || path == "/api/settings/public" || c.Request.Method == "OPTIONS" {
			c.Next()
			return
		}

		// 从数据库读取当前访问模式（运行时可动态修改）
		accessMode := database.GetSetting(utils.SettingAccessMode, utils.DefaultAccessMode)

		if accessMode == utils.AccessModePublic {
			// 公开模式：本中间件一律放行；写操作的鉴权由路由组上的 AuthRequired 负责。
			c.Next()
			return
		}

		// login_required 模式：所有请求必须携带有效 JWT。
		// 只有图标与下载这类无法设置请求头的 GET 资源允许用 ?token= 携带令牌。
		// 认证成功后用户信息写入 context，后续 AuthRequired 直接复用。
		if err := authenticate(c, cfg.JWTSecret, allowsQueryToken(c)); err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    http.StatusUnauthorized,
				"message": "login_required",
			})
			return
		}
		c.Next()
	}
}
