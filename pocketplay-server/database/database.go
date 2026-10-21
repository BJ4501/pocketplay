package database

import (
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	"pocketplay-server/config"
	"pocketplay-server/models"
	"pocketplay-server/utils"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var DB *gorm.DB

// settings 进程内缓存：AccessModeMiddleware / GetPublicSettings 等每请求都会读设置，
// SQLite 在机械盘上并非免费。命中即读内存，SetSetting 时同步刷新，保证仍是即时的。
var (
	settingsCache   = make(map[string]string)
	settingsCacheMu sync.RWMutex
)

// versionCodeIndexName 是 app_versions 上 (app_id, version_code) 复合唯一索引的名称
const versionCodeIndexName = "idx_app_id_version_code"

// Init 打开数据库、迁移表结构、写入默认设置并执行存储布局迁移。
// 任一步骤失败都直接终止进程：数据库不可用时服务没有继续运行的意义。
func Init(cfg *config.Config) {
	openDB(cfg.DBPath)

	// 换库即丢弃旧缓存，避免残留值指向已不存在的数据库
	settingsCacheMu.Lock()
	settingsCache = make(map[string]string)
	settingsCacheMu.Unlock()

	if err := migrateSchema(); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}

	// 首次启动用启动配置做种子
	seedDefaultSettings(cfg)

	// 历史记录的文件路径迁移到"相对 UPLOAD_DIR + 按 ID 命名"的布局
	migrateStorageLayout(cfg)

	log.Println("Database migrated successfully")
}

// openDB 创建数据库目录并打开 SQLite 连接，结果写入全局 DB。
func openDB(dbPath string) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		log.Fatalf("Failed to create database directory: %v", err)
	}

	// SQLite 的外键约束默认每个连接都关闭；显式开启 foreign_keys 让级联/约束生效。
	// 同时启用 WAL 与 busy_timeout，缓解下载计数与上传并发写时的 "database is locked"。
	dsn := dbPath + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"

	var err error
	DB, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
}

// migrateSchema 修正历史遗留的错误索引后执行 AutoMigrate。
// 必须先修正再迁移：AutoMigrate 只按名称判断索引是否存在，不会修正定义错误的同名索引。
func migrateSchema() error {
	if err := fixVersionCodeIndex(); err != nil {
		return err
	}
	return DB.AutoMigrate(
		&models.User{},
		&models.App{},
		&models.AppVersion{},
		&models.Setting{},
	)
}

// fixVersionCodeIndex 删除历史库中只覆盖 version_code 单列的唯一索引。
// 该错误索引会让不同应用无法拥有相同的 versionCode；删除后由 AutoMigrate 按模型标签重建为复合索引。
// 新库（表或索引尚不存在）与已修正的库直接跳过。
func fixVersionCodeIndex() error {
	columns, err := indexColumns(versionCodeIndexName)
	if err != nil {
		return err
	}

	if len(columns) == 0 || slices.Contains(columns, "app_id") {
		return nil
	}

	log.Printf("Dropping legacy single-column unique index %s", versionCodeIndexName)
	return DB.Exec("DROP INDEX IF EXISTS " + versionCodeIndexName).Error
}

// indexColumns 返回指定索引覆盖的列名（按索引顺序）；索引不存在时返回空切片。
// 用 PRAGMA index_info 读真实列，而不是匹配建索引的 SQL 文本（索引名本身就含列名，会误判）。
func indexColumns(indexName string) ([]string, error) {
	var rows []struct{ Name string }
	if err := DB.Raw("SELECT name FROM pragma_index_info(?)", indexName).Scan(&rows).Error; err != nil {
		return nil, err
	}

	columns := make([]string, 0, len(rows))
	for _, row := range rows {
		columns = append(columns, row.Name)
	}
	return columns, nil
}

// seedDefaultSettings 初始化默认系统配置。
// 首次启动时（settings 表为空）采用启动配置 SITE_NAME / ACCESS_MODE / MAX_UPLOAD_SIZE，
// 使这些环境变量真正生效；之后运行时以数据库中的值为准。
func seedDefaultSettings(cfg *config.Config) {
	// ACCESS_MODE 可能被填成非法值，非法时回退到默认，避免种子出无效访问模式
	accessMode := cfg.AccessMode
	if accessMode != utils.AccessModePublic && accessMode != utils.AccessModeLoginRequired {
		accessMode = utils.DefaultAccessMode
	}
	siteName := cfg.SiteName
	if siteName == "" {
		siteName = utils.DefaultSiteName
	}
	uploadMaxSize := utils.DefaultUploadMaxSize
	if cfg.MaxUploadSize > 0 {
		uploadMaxSize = strconv.FormatInt(cfg.MaxUploadSize, 10)
	}

	defaults := map[string]string{
		utils.SettingAccessMode:    accessMode,
		utils.SettingSiteName:      siteName,
		utils.SettingUploadMaxSize: uploadMaxSize,
	}
	for key, value := range defaults {
		var setting models.Setting
		if DB.Where("key = ?", key).First(&setting).Error != nil {
			if err := DB.Create(&models.Setting{Key: key, Value: value}).Error; err != nil {
				log.Fatalf("Failed to seed setting %s: %v", key, err)
			}
		}
	}
}

// GetSetting 从缓存/数据库读取配置值，key 不存在时返回 fallback。
// 命中缓存直接返回；未命中则查库并回填缓存（缺失的 key 不缓存，避免污染）。
func GetSetting(key, fallback string) string {
	settingsCacheMu.RLock()
	if v, ok := settingsCache[key]; ok {
		settingsCacheMu.RUnlock()
		return v
	}
	settingsCacheMu.RUnlock()

	var setting models.Setting
	if DB.Where("key = ?", key).First(&setting).Error != nil {
		return fallback
	}

	settingsCacheMu.Lock()
	settingsCache[key] = setting.Value
	settingsCacheMu.Unlock()
	return setting.Value
}

// SetSetting 写入或更新配置值到数据库，成功后刷新缓存；返回可能的错误供调用方处理
func SetSetting(key, value string) error {
	if err := DB.Where(models.Setting{Key: key}).Assign(models.Setting{Value: value}).FirstOrCreate(&models.Setting{}).Error; err != nil {
		return err
	}
	settingsCacheMu.Lock()
	settingsCache[key] = value
	settingsCacheMu.Unlock()
	return nil
}
