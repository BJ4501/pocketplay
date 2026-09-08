package config

import (
	"log"
	"os"
	"strconv"
)

type Config struct {
	Port             string
	DBPath           string
	JWTSecret        string
	UploadDir        string
	SiteName         string // 初始默认值，运行时由 DB settings 覆盖
	AccessMode       string // 初始默认值，运行时由 DB settings 覆盖
	TokenExpireHours int
	DebugAPK         bool
	MaxUploadSize    int64  // 单位字节
	CORSAllowOrigin  string // CORS 允许的源，默认 *；生产可设为前端实际域名
}

func Load() *Config {
	return &Config{
		Port:   getEnv("PORT", "8080"),
		DBPath: getEnv("DB_PATH", "data/pocketplay.db"),
		// JWT_SECRET 为空时，启动阶段会优先读取 DB 中的 jwt_secret，
		// 若仍为空则随机生成并持久化到 settings 表（详见 database.ResolveJWTSecret）。
		JWTSecret:        getEnv("JWT_SECRET", ""),
		UploadDir:        getEnv("UPLOAD_DIR", "data/uploads"),
		SiteName:         getEnv("SITE_NAME", "PocketPlay"),
		AccessMode:       getEnv("ACCESS_MODE", "public"),
		TokenExpireHours: getEnvInt("TOKEN_EXPIRE_HOURS", 72),
		DebugAPK:         getEnvBool("DEBUG_APK", false),
		MaxUploadSize:    getEnvInt64("MAX_UPLOAD_SIZE", 1073741824), // 1 GiB
		CORSAllowOrigin:  getEnv("CORS_ALLOW_ORIGIN", "*"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// 以下 getEnv* 在环境变量存在但格式非法时直接 log.Fatalf 退出，
// 而不是静默回退默认值，避免配置写错（如 MAX_UPLOAD_SIZE=1G）被悄悄忽略。

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("环境变量 %s=%q 不是合法整数: %v", key, v, err)
	}
	return i
}

func getEnvInt64(key string, fallback int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	i, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		log.Fatalf("环境变量 %s=%q 不是合法整数: %v", key, v, err)
	}
	return i
}

func getEnvBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		log.Fatalf("环境变量 %s=%q 不是合法布尔值: %v", key, v, err)
	}
	return b
}
