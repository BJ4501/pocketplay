package models

import (
	"time"
)

// User 是系统账号。Password 只存 bcrypt 哈希且永不序列化输出。
type User struct {
	ID       uint   `json:"id" gorm:"primaryKey"`
	Username string `json:"username" gorm:"uniqueIndex;size:64;not null"`
	Password string `json:"-" gorm:"size:255;not null"`
	Role     string `json:"role" gorm:"size:16;not null;default:user"` // admin | user
	// TokenVersion 写入 JWT claims；修改密码时自增，使此前签发的全部 token 立即失效
	TokenVersion int       `json:"-" gorm:"not null;default:0"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
