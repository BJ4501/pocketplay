package middleware

import (
	"errors"
	"net/http"
	"regexp"

	"pocketplay-server/database"
	"pocketplay-server/models"
	"pocketplay-server/utils"

	"github.com/gin-gonic/gin"
)

// =============================================================================
// 统一的请求认证：AccessModeMiddleware 与 AuthRequired 共用，避免两套逻辑漂移
// =============================================================================

var (
	errMissingToken = errors.New("missing token")
	errInvalidToken = errors.New("invalid token")
	errUserRevoked  = errors.New("user deleted or token revoked")
)

// queryTokenPathRegex 匹配允许用 ?token= 携带凭证的资源路径。
// 只有 <img> 与 <a download> 这类无法设置请求头的 GET 资源需要它；
// 写操作与普通 JSON 接口一律只认 Authorization 头，避免凭证随 URL 进入历史与代理日志。
var queryTokenPathRegex = regexp.MustCompile(
	`^/api/(download/\d+|apps/\d+/icon|apps/\d+/versions/\d+/icon)$`)

// allowsQueryToken 判断当前请求是否允许从查询参数读取 token。
func allowsQueryToken(c *gin.Context) bool {
	return c.Request.Method == http.MethodGet && queryTokenPathRegex.MatchString(c.Request.URL.Path)
}

// authenticate 校验请求携带的 JWT，并以数据库中的最新用户状态写入 context。
//
// 输入：allowQueryToken 为 true 时，Authorization 头缺失可回退到 ?token=。
// 输出：认证失败时返回错误（缺 token / token 无效 / 用户已删除或 token 已吊销）。
// 作用：用户被删除、修改密码后旧 token 立即失效；角色以库中值为准，降级即时生效。
func authenticate(c *gin.Context, secret string, allowQueryToken bool) error {
	token := utils.ExtractBearerToken(c)
	if token == "" && allowQueryToken {
		token = c.Query("token")
	}
	if token == "" {
		return errMissingToken
	}

	claims, err := utils.ParseToken(token, secret)
	if err != nil {
		return errInvalidToken
	}

	var user models.User
	if err := database.DB.Select("id", "username", "role", "token_version").
		First(&user, claims.UserID).Error; err != nil {
		return errUserRevoked
	}
	if user.TokenVersion != claims.TokenVersion {
		return errUserRevoked
	}

	c.Set("user_id", user.ID)
	c.Set("username", user.Username)
	c.Set("role", user.Role)
	return nil
}

// authErrorMessage 把认证错误转换为面向用户的中文提示。
func authErrorMessage(err error) string {
	switch {
	case errors.Is(err, errMissingToken):
		return "请先登录"
	case errors.Is(err, errUserRevoked):
		return "登录状态已失效，请重新登录"
	default:
		return "登录已过期，请重新登录"
	}
}
