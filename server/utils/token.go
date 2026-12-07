package utils

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// ExtractBearerToken 从 Authorization 头解析 Bearer token，格式不合法时返回空串。
// 供 AuthRequired 与 AccessModeMiddleware 复用，避免各自实现一遍解析逻辑。
func ExtractBearerToken(c *gin.Context) string {
	auth := c.GetHeader("Authorization")
	if auth == "" {
		return ""
	}
	parts := strings.SplitN(auth, " ", 2)
	if len(parts) != 2 || parts[0] != "Bearer" {
		return ""
	}
	return parts[1]
}
