package database

import (
	"log"
	"os"
	"path/filepath"
	"strconv"

	"pocketplay-server/config"
	"pocketplay-server/models"
	"pocketplay-server/utils"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var DB *gorm.DB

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

// GetSetting 从数据库读取配置值，key 不存在时返回 fallback
func GetSetting(key, fallback string) string {
	var setting models.Setting
	if DB.Where("key = ?", key).First(&setting).Error != nil {
		return fallback
	}
	return setting.Value
}

// SetSetting 写入或更新配置值到数据库，返回可能的错误供调用方处理
func SetSetting(key, value string) error {
	return DB.Where(models.Setting{Key: key}).Assign(models.Setting{Value: value}).FirstOrCreate(&models.Setting{}).Error
}
