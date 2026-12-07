package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"pocketplay-server/config"
	"pocketplay-server/database"
	"pocketplay-server/models"
	"pocketplay-server/utils"

	"github.com/gin-gonic/gin"
)

const testSecret = "test-secret"

// setupAuthTest 初始化临时数据库与一个管理员账号，返回配置与该管理员。
func setupAuthTest(t *testing.T, accessMode string) (*config.Config, models.User) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	t.Chdir(t.TempDir())

	cfg := &config.Config{
		DBPath:     "data/test.db",
		UploadDir:  "data/uploads",
		AccessMode: accessMode,
		SiteName:   utils.DefaultSiteName,
		JWTSecret:  testSecret,
	}
	database.Init(cfg)

	admin := models.User{Username: "admin", Password: "x", Role: utils.RoleAdmin}
	if err := database.DB.Create(&admin).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return cfg, admin
}

// newTestRouter 按生产的中间件顺序组装一个最小路由：
// 一个允许 ?token= 的图标 GET，以及一个管理员 POST。
func newTestRouter(cfg *config.Config) *gin.Engine {
	r := gin.New()
	r.Use(AccessModeMiddleware(cfg))
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }

	api := r.Group("/api")
	api.GET("/apps/:id/icon", ok)
	admin := api.Group("", AuthRequired(cfg), AdminRequired())
	admin.POST("/users", ok)
	return r
}

// tokenFor 为用户签发一个测试 token。
func tokenFor(t *testing.T, user models.User) string {
	t.Helper()
	token, err := utils.GenerateToken(utils.TokenSubject{
		UserID: user.ID, Username: user.Username, Role: user.Role, TokenVersion: user.TokenVersion,
	}, testSecret, 1)
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	return token
}

// doRequest 发起请求并返回状态码；bearer 非空时放入 Authorization 头。
func doRequest(r *gin.Engine, method, target, bearer string) int {
	req := httptest.NewRequest(method, target, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Code
}

// TestQueryTokenOnlyForResourceGET ?token= 只能用于图标/下载 GET，写操作必须用请求头。
func TestQueryTokenOnlyForResourceGET(t *testing.T) {
	cfg, admin := setupAuthTest(t, utils.AccessModeLoginRequired)
	r := newTestRouter(cfg)
	token := tokenFor(t, admin)

	if code := doRequest(r, http.MethodGet, "/api/apps/1/icon?token="+token, ""); code != http.StatusOK {
		t.Errorf("图标 GET 带 ?token= 应放行，got %d", code)
	}
	if code := doRequest(r, http.MethodPost, "/api/users?token="+token, ""); code != http.StatusUnauthorized {
		t.Errorf("POST 带 ?token= 应被拒绝，got %d", code)
	}
	if code := doRequest(r, http.MethodPost, "/api/users", token); code != http.StatusOK {
		t.Errorf("POST 带 Authorization 头应放行，got %d", code)
	}
}

// TestDeletedUserTokenRejected 用户被删除后其旧 token 立即失效（两种访问模式都要覆盖）。
func TestDeletedUserTokenRejected(t *testing.T) {
	for _, mode := range []string{utils.AccessModePublic, utils.AccessModeLoginRequired} {
		cfg, admin := setupAuthTest(t, mode)
		r := newTestRouter(cfg)
		token := tokenFor(t, admin)

		database.DB.Delete(&models.User{}, admin.ID)
		if code := doRequest(r, http.MethodPost, "/api/users", token); code != http.StatusUnauthorized {
			t.Errorf("[%s] 已删除用户的 token 应返回 401，got %d", mode, code)
		}
	}
}

// TestDemotedAdminLosesAccess 降级后角色以数据库为准，旧 token 里的 admin 声明不再生效。
func TestDemotedAdminLosesAccess(t *testing.T) {
	cfg, admin := setupAuthTest(t, utils.AccessModePublic)
	r := newTestRouter(cfg)
	token := tokenFor(t, admin)

	database.DB.Model(&admin).Update("role", utils.RoleUser)
	if code := doRequest(r, http.MethodPost, "/api/users", token); code != http.StatusForbidden {
		t.Errorf("降级用户访问管理员接口应返回 403，got %d", code)
	}
}

// TestTokenVersionRevokesOldTokens 修改密码（TokenVersion 自增）后旧 token 失效。
func TestTokenVersionRevokesOldTokens(t *testing.T) {
	cfg, admin := setupAuthTest(t, utils.AccessModePublic)
	r := newTestRouter(cfg)
	oldToken := tokenFor(t, admin)

	database.DB.Model(&admin).Update("token_version", admin.TokenVersion+1)
	if code := doRequest(r, http.MethodPost, "/api/users", oldToken); code != http.StatusUnauthorized {
		t.Errorf("TokenVersion 变化后旧 token 应返回 401，got %d", code)
	}
}
