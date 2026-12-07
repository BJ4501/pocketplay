package database

import (
	"os"
	"path/filepath"
	"testing"

	"pocketplay-server/config"
	"pocketplay-server/models"
	"pocketplay-server/utils"
)

// setupTestDB 在临时工作目录下初始化一套与生产一致的相对路径配置。
func setupTestDB(t *testing.T) *config.Config {
	t.Helper()
	t.Chdir(t.TempDir())

	cfg := &config.Config{
		DBPath:        "data/pocketplay.db",
		UploadDir:     "data/uploads",
		MaxUploadSize: 1 << 20,
		AccessMode:    utils.AccessModePublic,
		SiteName:      utils.DefaultSiteName,
	}
	Init(cfg)

	// Init 会把布局标记直接写成最新版本（新库无需迁移），测试里退回旧版本
	if err := SetSetting(utils.SettingStorageLayout, "1"); err != nil {
		t.Fatalf("重置布局标记失败: %v", err)
	}
	return cfg
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("写入文件失败: %v", err)
	}
}

// TestMigrateStorageLayout 验证旧布局（含 UPLOAD_DIR 前缀、按包名/版本名命名）
// 的记录会被物理迁移到 apk/<appID>/<versionCode>.apk，并且数据库改存相对路径。
func TestMigrateStorageLayout(t *testing.T) {
	cfg := setupTestDB(t)

	legacyApk := filepath.Join(cfg.UploadDir, utils.ApkSubDir, "com.example.app", "1.0-5.apk")
	legacyIcon := filepath.Join(cfg.UploadDir, utils.IconSubDir, "com.example.app", "1.0-5.png")
	writeFile(t, legacyApk, "apk-content")
	writeFile(t, legacyIcon, "icon-content")

	app := models.App{PackageName: "com.example.app", Name: "示例", IconPath: legacyIcon}
	if err := DB.Create(&app).Error; err != nil {
		t.Fatalf("创建应用失败: %v", err)
	}
	version := models.AppVersion{
		AppID:       app.ID,
		VersionName: "1.0",
		VersionCode: 5,
		FilePath:    legacyApk,
		IconPath:    legacyIcon,
	}
	if err := DB.Create(&version).Error; err != nil {
		t.Fatalf("创建版本失败: %v", err)
	}

	migrateStorageLayout(cfg)

	var got models.AppVersion
	if err := DB.First(&got, version.ID).Error; err != nil {
		t.Fatalf("读取版本失败: %v", err)
	}
	wantApk := utils.ApkRelPath(app.ID, 5)
	wantIcon := utils.IconRelPath(app.ID, 5, ".png")
	if got.FilePath != wantApk {
		t.Errorf("FilePath = %q, want %q", got.FilePath, wantApk)
	}
	if got.IconPath != wantIcon {
		t.Errorf("IconPath = %q, want %q", got.IconPath, wantIcon)
	}

	var gotApp models.App
	if err := DB.First(&gotApp, app.ID).Error; err != nil {
		t.Fatalf("读取应用失败: %v", err)
	}
	if gotApp.IconPath != wantIcon {
		t.Errorf("App.IconPath = %q, want %q", gotApp.IconPath, wantIcon)
	}

	// 文件确实被移动，且新路径能通过安全解析
	absApk, err := utils.ResolveStoragePath(cfg.UploadDir, utils.ApkSubDir, got.FilePath)
	if err != nil {
		t.Fatalf("解析新路径失败: %v", err)
	}
	content, err := os.ReadFile(absApk)
	if err != nil {
		t.Fatalf("读取迁移后的 APK 失败: %v", err)
	}
	if string(content) != "apk-content" {
		t.Errorf("APK 内容 = %q, want %q", content, "apk-content")
	}
	if _, err := os.Stat(legacyApk); !os.IsNotExist(err) {
		t.Errorf("旧路径 %s 仍然存在", legacyApk)
	}

	// 幂等：标记已写入，再次调用不应改变任何路径
	if v := GetSetting(utils.SettingStorageLayout, "1"); v != storageLayoutVersion {
		t.Fatalf("布局标记 = %q, want %q", v, storageLayoutVersion)
	}
	migrateStorageLayout(cfg)
	var again models.AppVersion
	DB.First(&again, version.ID)
	if again.FilePath != wantApk {
		t.Errorf("重复迁移后 FilePath = %q, want %q", again.FilePath, wantApk)
	}
}

// TestMigrateStorageLayoutMissingFile 文件已丢失时不应中断迁移，
// 数据库仍改写为新布局的相对路径。
func TestMigrateStorageLayoutMissingFile(t *testing.T) {
	cfg := setupTestDB(t)

	app := models.App{PackageName: "com.missing.app", Name: "缺失"}
	if err := DB.Create(&app).Error; err != nil {
		t.Fatalf("创建应用失败: %v", err)
	}
	version := models.AppVersion{
		AppID:       app.ID,
		VersionName: "2.0",
		VersionCode: 7,
		FilePath:    filepath.Join(cfg.UploadDir, utils.ApkSubDir, "com.missing.app", "2.0-7.apk"),
	}
	if err := DB.Create(&version).Error; err != nil {
		t.Fatalf("创建版本失败: %v", err)
	}

	migrateStorageLayout(cfg)

	var got models.AppVersion
	DB.First(&got, version.ID)
	if want := utils.ApkRelPath(app.ID, 7); got.FilePath != want {
		t.Errorf("FilePath = %q, want %q", got.FilePath, want)
	}
}

// TestResolveStoragePathRejectsTraversal 相对路径中的 .. 必须被拒绝。
func TestResolveStoragePathRejectsTraversal(t *testing.T) {
	for _, rel := range []string{"apk/../../etc/passwd", "../secrets/x.apk", "/etc/passwd"} {
		if _, err := utils.ResolveStoragePath("data/uploads", utils.ApkSubDir, rel); err == nil {
			t.Errorf("ResolveStoragePath(%q) 应当返回错误", rel)
		}
	}
}
