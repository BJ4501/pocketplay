package middleware

import (
	"pocketplay-server/config"
	"pocketplay-server/utils"

	"github.com/gin-gonic/gin"
)

func AuthRequired(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 如果 context 中已有 user 信息（由 AccessModeMiddleware 设置），直接放行
		if _, exists := c.Get("user_id"); exists {
			c.Next()
			return
		}

		token := utils.ExtractBearerToken(c)
		if token == "" {
			utils.Unauthorized(c, "请先登录")
			c.Abort()
			return
		}
		claims, err := utils.ParseToken(token, cfg.JWTSecret)
		if err != nil {
			utils.Unauthorized(c, "登录已过期，请重新登录")
			c.Abort()
			return
		}
		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("role", claims.Role)
		c.Next()
	}
}

func AdminRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get("role")
		if role != utils.RoleAdmin {
			utils.Error(c, 403, "需要管理员权限")
			c.Abort()
			return
		}
		c.Next()
	}
}
