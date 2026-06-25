package main

import (
	"log"
	"os"
	"path/filepath"

	"pocketplay-server/config"
	"pocketplay-server/database"
	"pocketplay-server/handlers"
	"pocketplay-server/routes"
	"pocketplay-server/services"
	"pocketplay-server/utils"

	"github.com/gin-gonic/gin"
)

func main() {
	// 加载配置
	cfg := config.Load()

	// 设置 APK 解析调试模式
	services.SetDebugMode(cfg.DebugAPK)

	// 确保存储目录存在
	os.MkdirAll(filepath.Join(cfg.UploadDir, utils.ApkSubDir), 0755)
	os.MkdirAll(filepath.Join(cfg.UploadDir, utils.IconSubDir), 0755)

	// 初始化数据库
	database.Init(cfg.DBPath)

	// 解析 JWT 签名密钥（env > settings 表 > 首启时随机生成并持久化）
	cfg.JWTSecret = database.ResolveJWTSecret(cfg.JWTSecret)

	// 创建默认管理员账号
	handlers.SeedAdmin(cfg)

	// 初始化 Gin 并注册所有路由
	r := gin.Default()
	routes.Setup(r, cfg)

	// 启动服务
	accessMode := database.GetSetting(utils.SettingAccessMode, utils.DefaultAccessMode)
	siteName := database.GetSetting(utils.SettingSiteName, utils.DefaultSiteName)
	log.Printf("Server starting on port %s", cfg.Port)
	log.Printf("Site name: %s | Access mode: %s", siteName, accessMode)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
