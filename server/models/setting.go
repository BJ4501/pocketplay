package models

import "time"

// Setting 系统配置键值对，持久化到数据库
type Setting struct {
	Key       string    `json:"key" gorm:"primaryKey;size:64"`
	Value     string    `json:"value" gorm:"size:500;not null;default:''"`
	UpdatedAt time.Time `json:"updated_at"`
}
