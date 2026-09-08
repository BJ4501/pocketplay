package database

import (
	"log"
	"os"
	"path/filepath"

	"pocketplay-server/config"
	"pocketplay-server/models"
	"pocketplay-server/utils"
)

// storageLayoutVersion 是当前的存储布局版本：
//
//	1（历史）：DB 存 "<UPLOAD_DIR>/apk/<包名>/<版本名>-<versionCode>.apk"，
//	          带 UPLOAD_DIR 前缀且相对当前工作目录，换目录启动即全部失效。
//	2（当前）：DB 只存相对 UPLOAD_DIR 的 "apk/<appID>/<versionCode>.apk"，
//	          路径与 APK 内字段、与数据目录位置均无关。
const storageLayoutVersion = "2"

// migrateStorageLayout 把历史记录迁移到 v2 布局：物理移动文件并改写数据库路径。
// 迁移只做一次，完成后在 settings 表打标记；单个条目失败不影响其余条目。
func migrateStorageLayout(cfg *config.Config) {
	if GetSetting(utils.SettingStorageLayout, "1") == storageLayoutVersion {
		return
	}

	var versions []models.AppVersion
	if err := DB.Find(&versions).Error; err != nil {
		log.Printf("存储布局迁移：读取版本列表失败: %v", err)
		return
	}

	// 旧图标路径 → 新相对路径，用于同步修正 App.IconPath（它与某个版本图标指向同一文件）
	iconRemap := make(map[string]string, len(versions))
	migrated, failed := 0, 0

	for _, v := range versions {
		apkRel, ok := relocate(cfg.UploadDir, v.FilePath, utils.ApkSubDir,
			utils.ApkRelPath(v.AppID, v.VersionCode))
		if !ok {
			failed++
		}
		iconRel := ""
		if v.IconPath != "" {
			ext := filepath.Ext(v.IconPath)
			if ext == "" {
				ext = ".png"
			}
			iconRel, ok = relocate(cfg.UploadDir, v.IconPath, utils.IconSubDir,
				utils.IconRelPath(v.AppID, v.VersionCode, ext))
			if !ok {
				failed++
			}
			iconRemap[v.IconPath] = iconRel
		}

		if apkRel == v.FilePath && iconRel == v.IconPath {
			continue
		}
		if err := DB.Model(&models.AppVersion{}).Where("id = ?", v.ID).
			Updates(map[string]any{"file_path": apkRel, "icon_path": iconRel}).Error; err != nil {
			log.Printf("存储布局迁移：更新版本 %d 失败: %v", v.ID, err)
			failed++
			continue
		}
		migrated++
	}

	var apps []models.App
	if err := DB.Find(&apps).Error; err == nil {
		for _, a := range apps {
			if a.IconPath == "" {
				continue
			}
			newPath, ok := iconRemap[a.IconPath]
			if !ok || newPath == a.IconPath {
				continue
			}
			if err := DB.Model(&models.App{}).Where("id = ?", a.ID).
				Update("icon_path", newPath).Error; err != nil {
				log.Printf("存储布局迁移：更新应用 %d 图标路径失败: %v", a.ID, err)
			}
		}
	}

	pruneLegacyDirs(cfg.UploadDir)

	if err := SetSetting(utils.SettingStorageLayout, storageLayoutVersion); err != nil {
		log.Printf("存储布局迁移：写入版本标记失败: %v", err)
		return
	}
	if migrated > 0 || failed > 0 {
		log.Printf("存储布局迁移完成：%d 条记录已迁移，%d 条未找到对应文件", migrated, failed)
	}
}

// relocate 把一条历史路径迁移到新布局，返回应写入数据库的相对路径。
// 找到并成功移动文件时返回 (newRel, true)；文件缺失或移动失败时
// 返回一个尽量可用的相对路径与 false，调用方只统计不中断。
func relocate(uploadDir, oldPath, subDir, newRel string) (string, bool) {
	if oldPath == "" {
		return "", true
	}
	// 已经是新布局（相对路径且能正常解析）则不动
	if !filepath.IsAbs(oldPath) {
		if _, err := utils.ResolveStoragePath(uploadDir, subDir, oldPath); err == nil {
			if _, serr := os.Stat(filepath.Join(uploadDir, oldPath)); serr == nil {
				return oldPath, true
			}
		}
	}

	oldAbs, err := filepath.Abs(oldPath)
	if err != nil {
		return newRel, false
	}
	if _, serr := os.Stat(oldAbs); serr != nil {
		return newRel, false
	}

	newAbs, perr := utils.ResolveStoragePath(uploadDir, subDir, newRel)
	if perr != nil {
		return newRel, false
	}
	if oldAbs == newAbs {
		return newRel, true
	}
	if err := os.MkdirAll(filepath.Dir(newAbs), 0755); err != nil {
		log.Printf("存储布局迁移：创建目录失败 %s: %v", filepath.Dir(newAbs), err)
		return newRel, false
	}
	if err := os.Rename(oldAbs, newAbs); err != nil {
		log.Printf("存储布局迁移：移动 %s → %s 失败: %v", oldAbs, newAbs, err)
		return newRel, false
	}
	// 旧的按包名分的目录留空后回收（非空则忽略）
	_ = os.Remove(filepath.Dir(oldAbs))
	return newRel, true
}

// pruneLegacyDirs 清理迁移后残留的空目录（旧布局按包名分目录）
func pruneLegacyDirs(uploadDir string) {
	for _, sub := range []string{utils.ApkSubDir, utils.IconSubDir} {
		entries, err := os.ReadDir(filepath.Join(uploadDir, sub))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				_ = os.Remove(filepath.Join(uploadDir, sub, e.Name()))
			}
		}
	}
}
