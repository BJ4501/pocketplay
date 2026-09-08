package middleware

import (
	"strings"

	"pocketplay-server/config"
	"pocketplay-server/database"
	"pocketplay-server/utils"

	"github.com/gin-gonic/gin"
)

// CORSMiddleware 提供跨域支持。
// TODO: 当前为全源放行 (Access-Control-Allow-Origin: *)，生产环境应限制为前端实际部署域名白名单
func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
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
//   - 公开模式 (public)：GET 请求无需认证直接放行，写操作需要认证
//   - 登录模式 (login_required)：所有请求必须携带有效 JWT，白名单路径除外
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
			// 公开模式：GET 请求无需认证
			if c.Request.Method == "GET" {
				c.Next()
				return
			}
			// 写操作需要认证，交给后续 AuthRequired 中间件处理
			c.Next()
			return
		}

		// login_required 模式：所有请求必须携带有效 JWT。
		// 优先从 Authorization 头获取；对于 <img>、下载链接等无法设置请求头的 GET 资源，
		// 允许通过 ?token= 查询参数携带令牌。
		token := ""
		if auth := c.GetHeader("Authorization"); auth != "" {
			if parts := strings.SplitN(auth, " ", 2); len(parts) == 2 && parts[0] == "Bearer" {
				token = parts[1]
			}
		}
		if token == "" {
			token = c.Query("token")
		}
		if token == "" {
			c.AbortWithStatusJSON(401, gin.H{
				"code":    401,
				"message": "login_required",
			})
			return
		}

		claims, err := utils.ParseToken(token, cfg.JWTSecret)
		if err != nil {
			c.AbortWithStatusJSON(401, gin.H{
				"code":    401,
				"message": "login_required",
			})
			return
		}

		// JWT 验证成功，将用户信息写入 context（后续中间件可复用）
		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("role", claims.Role)
		c.Next()
	}
}
