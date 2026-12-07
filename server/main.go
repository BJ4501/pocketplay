package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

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

// ensureStorageDirs 确保 APK 与图标存储目录存在，创建失败时终止启动。
func ensureStorageDirs(uploadDir string) {
	for _, sub := range []string{utils.ApkSubDir, utils.IconSubDir} {
		dir := filepath.Join(uploadDir, sub)
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Fatalf("Failed to create storage directory %s: %v", dir, err)
		}
	}
}

func main() {
	// 加载配置
	cfg := config.Load()

	// 设置 APK 解析调试模式
	services.SetDebugMode(cfg.DebugAPK)

	ensureStorageDirs(cfg.UploadDir)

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
	// Gin 默认信任所有代理，任何人都能用伪造的 X-Forwarded-For 冒充任意 IP；
	// 只信任显式配置的代理（未配置时为 nil，即一个都不信任）。
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		log.Fatalf("Invalid TRUSTED_PROXIES: %v", err)
	}
	r.Use(gin.LoggerWithFormatter(accessLogFormatter), gin.Recovery())
	routes.Setup(r, cfg)

	// 启动服务
	accessMode := database.GetSetting(utils.SettingAccessMode, utils.DefaultAccessMode)
	siteName := database.GetSetting(utils.SettingSiteName, utils.DefaultSiteName)
	log.Printf("Server starting on port %s", cfg.Port)
	log.Printf("Site name: %s | Access mode: %s", siteName, accessMode)

	// 显式配置 http.Server：
	//   - ReadHeaderTimeout 防慢速请求头攻击；IdleTimeout 回收空闲 keep-alive 连接。
	//   - 不设 ReadTimeout/WriteTimeout，避免大文件上传/下载被整体超时中断。
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// 优雅关闭：收到 SIGINT/SIGTERM 后给在途请求最多 30s 收尾，避免 docker stop 直接掐断。
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("Server forced to shutdown: %v", err)
	}
	log.Println("Server exited")
}
