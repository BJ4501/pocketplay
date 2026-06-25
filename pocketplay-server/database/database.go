package database

import (
	"log"
	"os"
	"path/filepath"

	"pocketplay-server/models"
	"pocketplay-server/utils"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var DB *gorm.DB

func Init(dbPath string) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Fatalf("Failed to create database directory: %v", err)
	}

	var err error
	DB, err = gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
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

	// Seed default settings if not present
	seedDefaultSettings()

	log.Println("Database migrated successfully")
}

// seedDefaultSettings 初始化默认系统配置
func seedDefaultSettings() {
	defaults := map[string]string{
		utils.SettingAccessMode:    utils.DefaultAccessMode,
		utils.SettingSiteName:      utils.DefaultSiteName,
		utils.SettingUploadMaxSize: utils.DefaultUploadMaxSize,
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

// SetSetting 写入或更新配置值到数据库
func SetSetting(key, value string) {
	DB.Where(models.Setting{Key: key}).Assign(models.Setting{Value: value}).FirstOrCreate(&models.Setting{})
}
