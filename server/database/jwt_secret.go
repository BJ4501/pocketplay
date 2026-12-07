package database

import (
	"crypto/rand"
	"encoding/hex"
	"log"

	"pocketplay-server/utils"
)

// ResolveJWTSecret 决定本次进程使用的 JWT 签名密钥。
//
// 优先级：
//  1. 环境变量 JWT_SECRET（envValue 非空时直接采用，方便容器化部署外部注入）
//  2. settings 表中的 jwt_secret（历史已生成的随机值，重启后保持稳定）
//  3. 都不存在时，随机生成 32 字节（hex 编码 64 位）并持久化到 settings 表
//
// 此设计避免了在代码中硬编码任何默认密钥，
// 杜绝"忘记设置环境变量"导致 token 可被任意伪造的风险。
func ResolveJWTSecret(envValue string) string {
	if envValue != "" {
		return envValue
	}

	if stored := GetSetting(utils.SettingJWTSecret, ""); stored != "" {
		return stored
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		// 理论上 crypto/rand 不会失败；一旦失败必须停止启动而不是 fallback 到弱随机
		log.Fatalf("Failed to generate JWT secret: %v", err)
	}
	secret := hex.EncodeToString(buf)
	if err := SetSetting(utils.SettingJWTSecret, secret); err != nil {
		log.Fatalf("Failed to persist generated JWT secret: %v", err)
	}
	log.Println("Generated and persisted a new random JWT secret to settings table")
	return secret
}
