package database

import (
	"log"
	"os"
	"path/filepath"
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

func Init(cfg *config.Config) {
	dir := filepath.Dir(cfg.DBPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Fatalf("Failed to create database directory: %v", err)
	}

	// SQLite 的外键约束默认每个连接都关闭；显式开启 foreign_keys 让级联/约束生效。
	// 同时启用 WAL 与 busy_timeout，缓解下载计数与上传并发写时的 "database is locked"。
	dsn := cfg.DBPath + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"

	var err error
	DB, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// 换库即丢弃旧缓存，避免残留值指向已不存在的数据库
	settingsCacheMu.Lock()
	settingsCache = make(map[string]string)
	settingsCacheMu.Unlock()

	// Auto-migrate models
	if err := DB.AutoMigrate(
		&models.User{},
		&models.App{},
		&models.AppVersion{},
		&models.Setting{},
	); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}

	// Seed default settings if not present（首次启动用启动配置做种子）
	seedDefaultSettings(cfg)

	// 历史记录的文件路径迁移到"相对 UPLOAD_DIR + 按 ID 命名"的布局
	migrateStorageLayout(cfg)

	log.Println("Database migrated successfully")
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
			DB.Create(&models.Setting{Key: key, Value: value})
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
