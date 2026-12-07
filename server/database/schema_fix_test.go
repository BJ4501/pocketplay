package database

import (
	"slices"
	"testing"

	"pocketplay-server/models"
)

// createVersion 插入一条最小可用的版本记录，返回数据库错误。
func createVersion(appID uint, versionCode int64) error {
	return DB.Create(&models.AppVersion{
		AppID:       appID,
		VersionName: "1.0",
		VersionCode: versionCode,
		FilePath:    "apk/x.apk",
	}).Error
}

// createTwoApps 创建两个不同包名的应用，用于验证跨应用的 versionCode 约束。
func createTwoApps(t *testing.T) (models.App, models.App) {
	t.Helper()
	first := models.App{PackageName: "com.first.app", Name: "First"}
	second := models.App{PackageName: "com.second.app", Name: "Second"}
	if err := DB.Create(&first).Error; err != nil {
		t.Fatalf("创建应用失败: %v", err)
	}
	if err := DB.Create(&second).Error; err != nil {
		t.Fatalf("创建应用失败: %v", err)
	}
	return first, second
}

// assertCompositeVersionIndex 断言版本唯一约束是 (app_id, version_code) 复合约束：
// 不同应用可共用 versionCode，同一应用内重复则被拒绝。
func assertCompositeVersionIndex(t *testing.T) {
	t.Helper()
	first, second := createTwoApps(t)

	if err := createVersion(first.ID, 1); err != nil {
		t.Fatalf("首个版本插入失败: %v", err)
	}
	if err := createVersion(second.ID, 1); err != nil {
		t.Errorf("不同应用使用相同 versionCode 应当允许，实际报错: %v", err)
	}
	if err := createVersion(first.ID, 1); err == nil {
		t.Error("同一应用重复 versionCode 应当被唯一索引拒绝")
	}
}

// TestVersionCodeIndexIsComposite 新建库的索引应直接是复合索引。
func TestVersionCodeIndexIsComposite(t *testing.T) {
	setupTestDB(t)
	assertCompositeVersionIndex(t)
}

// TestFixLegacyVersionCodeIndex 模拟历史库中只覆盖 version_code 的错误索引，
// 重新迁移后应被修正为复合索引。
func TestFixLegacyVersionCodeIndex(t *testing.T) {
	setupTestDB(t)

	legacy := []string{
		"DROP INDEX IF EXISTS " + versionCodeIndexName,
		"CREATE UNIQUE INDEX " + versionCodeIndexName + " ON app_versions(version_code)",
	}
	for _, stmt := range legacy {
		if err := DB.Exec(stmt).Error; err != nil {
			t.Fatalf("构造历史索引失败: %v", err)
		}
	}

	if err := migrateSchema(); err != nil {
		t.Fatalf("migrateSchema 失败: %v", err)
	}

	columns, err := indexColumns(versionCodeIndexName)
	if err != nil {
		t.Fatalf("读取索引列失败: %v", err)
	}
	if !slices.Equal(columns, []string{"app_id", "version_code"}) {
		t.Fatalf("索引列 = %v, want [app_id version_code]", columns)
	}
	assertCompositeVersionIndex(t)
}
