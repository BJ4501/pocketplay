package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"pocketplay-server/config"
	"pocketplay-server/database"
	"pocketplay-server/models"
	"pocketplay-server/utils"

	"github.com/gin-gonic/gin"
)

// setupVersionTest 建立临时数据库与一个带两个版本的应用：
// v1（versionCode=1）的图标被提升为应用图标，v2（versionCode=2）是默认版本。
func setupVersionTest(t *testing.T) (*gin.Engine, models.App, models.AppVersion, models.AppVersion) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	t.Chdir(t.TempDir())
	cfg := &config.Config{DBPath: "data/test.db", UploadDir: "data/uploads", AccessMode: utils.AccessModePublic}
	database.Init(cfg)

	app := models.App{PackageName: "com.example.app", Name: "示例", IconPath: utils.IconRelPath(1, 1, ".png")}
	database.DB.Create(&app)
	v1 := models.AppVersion{AppID: app.ID, VersionName: "1", VersionCode: 1, FilePath: "apk/1/1.apk", IconPath: app.IconPath}
	v2 := models.AppVersion{AppID: app.ID, VersionName: "2", VersionCode: 2, FilePath: "apk/1/2.apk", IconPath: utils.IconRelPath(1, 2, ".png")}
	database.DB.Create(&v1)
	database.DB.Create(&v2)
	database.DB.Model(&app).Update("default_ver_id", v2.ID)

	h := NewAppsHandler(cfg)
	r := gin.New()
	r.PUT("/api/apps/:id/default-version/:versionId", h.SetDefaultVersion)
	r.DELETE("/api/apps/:id/versions/:versionId", h.DeleteVersion)
	return r, app, v1, v2
}

// serve 发起请求并返回状态码。
func serve(r *gin.Engine, method, target string) int {
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec.Code
}

// reloadIcon 读取应用当前的 icon_path。
func reloadIcon(t *testing.T, appID uint) string {
	t.Helper()
	var app models.App
	if err := database.DB.First(&app, appID).Error; err != nil {
		t.Fatalf("读取应用失败: %v", err)
	}
	return app.IconPath
}

// TestDeleteVersionRepointsAppIcon 删除应用图标来源版本后，应用图标改指向剩余版本。
func TestDeleteVersionRepointsAppIcon(t *testing.T) {
	r, app, v1, v2 := setupVersionTest(t)

	target := fmt.Sprintf("/api/apps/%d/versions/%d", app.ID, v1.ID)
	if code := serve(r, http.MethodDelete, target); code != http.StatusOK {
		t.Fatalf("删除版本返回 %d", code)
	}
	if got := reloadIcon(t, app.ID); got != v2.IconPath {
		t.Errorf("应用图标 = %q, want %q", got, v2.IconPath)
	}
}

// TestDeleteVersionGuards 默认版本与不存在的版本不能删除。
func TestDeleteVersionGuards(t *testing.T) {
	r, app, _, v2 := setupVersionTest(t)

	if code := serve(r, http.MethodDelete, fmt.Sprintf("/api/apps/%d/versions/%d", app.ID, v2.ID)); code != http.StatusBadRequest {
		t.Errorf("删除默认版本应返回 400，got %d", code)
	}
	if code := serve(r, http.MethodDelete, fmt.Sprintf("/api/apps/%d/versions/999", app.ID)); code != http.StatusNotFound {
		t.Errorf("删除不存在的版本应返回 404，got %d", code)
	}
}

// TestSetDefaultVersionSyncsIcon 设置默认版本时应用图标随之切换。
func TestSetDefaultVersionSyncsIcon(t *testing.T) {
	r, app, v1, _ := setupVersionTest(t)
	database.DB.Model(&app).Update("icon_path", "")

	target := fmt.Sprintf("/api/apps/%d/default-version/%d", app.ID, v1.ID)
	if code := serve(r, http.MethodPut, target); code != http.StatusOK {
		t.Fatalf("设置默认版本返回 %d", code)
	}
	if got := reloadIcon(t, app.ID); got != v1.IconPath {
		t.Errorf("应用图标 = %q, want %q", got, v1.IconPath)
	}
}
