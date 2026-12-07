package models

import (
	"time"
)

type App struct {
	ID           uint         `json:"id" gorm:"primaryKey"`
	PackageName  string       `json:"package_name" gorm:"uniqueIndex;size:255;not null"`
	Name         string       `json:"name" gorm:"size:255;not null"`
	Description  string       `json:"description" gorm:"size:2000;not null;default:''"`
	Category     string       `json:"category" gorm:"size:64;index;not null;default:''"`
	IconPath     string       `json:"icon_path" gorm:"size:500;not null;default:''"`
	DefaultVerID *uint        `json:"default_version_id"`
	Versions     []AppVersion `json:"versions,omitempty" gorm:"foreignKey:AppID;constraint:OnDelete:CASCADE"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

type AppVersion struct {
	ID uint `json:"id" gorm:"primaryKey"`
	// AppID 与 VersionCode 共同构成复合唯一索引：同一应用内 versionCode 唯一，不同应用之间可以重复。
	// GORM 要求复合索引的每一列都带同名 uniqueIndex 标签，漏掉任何一列都会退化成单列索引。
	AppID       uint      `json:"app_id" gorm:"uniqueIndex:idx_app_id_version_code,priority:1;not null"`
	VersionName string    `json:"version_name" gorm:"size:64;not null"`
	VersionCode int64     `json:"version_code" gorm:"uniqueIndex:idx_app_id_version_code,priority:2;not null"`
	FileSize    int64     `json:"file_size"`
	FilePath    string    `json:"-" gorm:"size:500;not null"`
	FileHash    string    `json:"file_hash" gorm:"size:64;not null;default:''"` // SHA-256
	IconPath    string    `json:"icon_path" gorm:"size:500;not null;default:''"`
	MinSDK      int       `json:"min_sdk"`
	TargetSDK   int       `json:"target_sdk"`
	Permissions string    `json:"permissions" gorm:"type:text;not null;default:'[]'"`
	ChangeLog   string    `json:"change_log" gorm:"size:2000"`
	Downloads   int64     `json:"downloads" gorm:"default:0"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
