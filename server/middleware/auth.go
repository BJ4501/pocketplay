package middleware

import (
	"net/http"

	"pocketplay-server/config"
	"pocketplay-server/utils"

	"github.com/gin-gonic/gin"
)

// AuthRequired 要求请求已登录。
// 若 AccessModeMiddleware 已完成认证（context 中有 user_id）则直接放行；
// 否则只从 Authorization 头读取 token（不接受 ?token=），并按数据库最新状态校验。
func AuthRequired(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, exists := c.Get("user_id"); exists {
			c.Next()
			return
		}

		if err := authenticate(c, cfg.JWTSecret, false); err != nil {
			utils.Unauthorized(c, authErrorMessage(err))
			c.Abort()
			return
		}
		c.Next()
	}
}

// AdminRequired 要求当前用户是管理员。必须挂在 AuthRequired 之后；
// context 中的 role 来自数据库，因此降级后立即失去管理员权限。
func AdminRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get("role")
		if role != utils.RoleAdmin {
			utils.Error(c, http.StatusForbidden, "需要管理员权限")
			c.Abort()
			return
		}
		c.Next()
	}
}
