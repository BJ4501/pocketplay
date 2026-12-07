// Package services
//
// icon_store.go 负责把解析出的图标数据落盘。与 apk_parser.go（纯解析）分开，
// 解析器不再关心文件系统布局。
package services

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"pocketplay-server/utils"
)

// SaveIcon 将提取的图标数据保存到 <uploadDir>/icons/<appID>/<versionCode><ext>，
// 返回相对 UPLOAD_DIR 的路径（数据库只保存相对路径，便于整体迁移数据目录）。
// iconData 为空时返回空路径且不报错。
func SaveIcon(uploadDir string, appID uint, versionCode int64, iconData []byte) (string, error) {
	if len(iconData) == 0 {
		return "", nil
	}

	relPath := utils.IconRelPath(appID, versionCode, detectImageExt(iconData))
	absPath, err := utils.ResolveStoragePath(uploadDir, utils.IconSubDir, relPath)
	if err != nil {
		return "", fmt.Errorf("图标路径越界: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(absPath), 0755); err != nil {
		return "", fmt.Errorf("failed to create icon directory: %w", err)
	}
	if err := os.WriteFile(absPath, iconData, 0644); err != nil {
		return "", fmt.Errorf("failed to write icon: %w", err)
	}
	return relPath, nil
}

// detectImageExt 根据魔数判断图片格式并返回扩展名，无法识别时回退 .png。
func detectImageExt(data []byte) string {
	switch {
	case len(data) >= 8 && bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}):
		return ".png"
	case len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return ".webp"
	case len(data) >= 3 && bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return ".jpg"
	default:
		return ".png"
	}
}
