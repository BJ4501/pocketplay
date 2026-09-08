package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"pocketplay-server/config"
	"pocketplay-server/database"
	"pocketplay-server/handlers"
	"pocketplay-server/routes"
	"pocketplay-server/services"
	"pocketplay-server/utils"

	"github.com/gin-gonic/gin"
)

// accessLogFormatter 是自定义的 Gin 访问日志格式，去掉了 URL 的 query string。
// 默认 Logger 会把完整 query（含图标/下载链接上的 ?token=）原样打进日志，
// 造成长效登录凭证泄漏；这里只记录纯路径。
func accessLogFormatter(p gin.LogFormatterParams) string {
	path := p.Path
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	return fmt.Sprintf("[GIN] %s | %3d | %13v | %15s | %-7s %s\n",
		p.TimeStamp.Format("2006/01/02 - 15:04:05"),
		p.StatusCode, p.Latency, p.ClientIP, p.Method, path)
}

func main() {
	// 加载配置
	cfg := config.Load()

	// 设置 APK 解析调试模式
	services.SetDebugMode(cfg.DebugAPK)

	// 确保存储目录存在
	os.MkdirAll(filepath.Join(cfg.UploadDir, utils.ApkSubDir), 0755)
	os.MkdirAll(filepath.Join(cfg.UploadDir, utils.IconSubDir), 0755)

	// 初始化数据库
	database.Init(cfg)

	// 解析 JWT 签名密钥（env > settings 表 > 首启时随机生成并持久化）
	cfg.JWTSecret = database.ResolveJWTSecret(cfg.JWTSecret)

	// 创建默认管理员账号
	handlers.SeedAdmin(cfg)

	// 未显式指定 GIN_MODE 时默认使用 release 模式，避免生产容器一直跑 debug
	// （打印路由表与调试警告）。需要调试时设置 GIN_MODE=debug 即可。
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	// 初始化 Gin：使用自定义访问日志（剥离 query）+ Recovery，而非 gin.Default()
	r := gin.New()
	r.Use(gin.LoggerWithFormatter(accessLogFormatter), gin.Recovery())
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
