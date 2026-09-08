package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"pocketplay-server/config"
	"pocketplay-server/database"
	"pocketplay-server/models"
	"pocketplay-server/services"
	"pocketplay-server/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AppsHandler struct {
	cfg *config.Config
}

func NewAppsHandler(cfg *config.Config) *AppsHandler {
	return &AppsHandler{cfg: cfg}
}

// 分页边界：page_size 上限防止一次性拉出全部数据（含各版本长文本）拖垮服务。
const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// packageUploadLocks 按包名串行化上传，避免两个管理员同时上传同一包名时
// 并发 First → 同时 Create → 撞唯一索引回滚等竞态。
var packageUploadLocks sync.Map // packageName -> *sync.Mutex

// lockPackageUpload 获取指定包名的互斥锁，返回释放函数。
func lockPackageUpload(pkg string) func() {
	v, _ := packageUploadLocks.LoadOrStore(pkg, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// =============================================================================
// 应用浏览 Handler
// =============================================================================

// ListApps returns all apps with their latest version info
func (h *AppsHandler) ListApps(c *gin.Context) {
	search := c.Query("search")
	category := c.Query("category")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	// 校验分页参数，避免 page=0 产生负 offset、page_size 过大一次性拉出全部数据
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}

	var apps []models.App
	query := database.DB.Model(&models.App{}).
		Preload("Versions", func(db *gorm.DB) *gorm.DB {
			// 按 versionCode 倒序，让前端把 versions[0] 当"最新版"，
			// 补传旧版本时不会因 created_at 更晚而排到最前
			return db.Order("version_code desc")
		})

	if search != "" {
		// 转义 LIKE 通配符，避免用户搜 "100%" 匹配到所有记录
		like := "%" + escapeLike(search) + "%"
		query = query.Where(
			"name LIKE ? ESCAPE '\\' OR package_name LIKE ? ESCAPE '\\' OR description LIKE ? ESCAPE '\\'",
			like, like, like)
	}
	if category != "" {
		query = query.Where("category = ?", category)
	}

	var total int64
	query.Count(&total)

	offset := (page - 1) * pageSize
	if err := query.Offset(offset).Limit(pageSize).Order("created_at desc").Find(&apps).Error; err != nil {
		utils.InternalError(c, "获取应用列表失败")
		return
	}

	utils.Success(c, gin.H{
		"apps":      apps,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetApp returns a single app with all versions
func (h *AppsHandler) GetApp(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.BadRequest(c, "无效的应用ID")
		return
	}

	var app models.App
	if err := database.DB.Preload("Versions", func(db *gorm.DB) *gorm.DB {
		return db.Order("version_code desc")
	}).First(&app, id).Error; err != nil {
		utils.NotFound(c, "应用不存在")
		return
	}

	utils.Success(c, app)
}

// =============================================================================
// APK 上传 Handler（管理员专属）
// =============================================================================

// UploadApk handles APK file upload and parsing.
//
// 安全要点：
//   - 包名 / 版本名来自 APK 文件内容（攻击者可控），必须在拼接到磁盘路径前严格校验，
//     防止目录穿越和任意文件写入。
//   - 上传上限优先以数据库中 upload_max_size 为准，便于管理员热更新。
//   - 数据库写入（App / Version / 默认版本）放在事务中，失败时统一回滚 + 清理已落盘文件。
func (h *AppsHandler) UploadApk(c *gin.Context) {
	// 上传上限（优先读取 DB 中的 upload_max_size，未配置时回退到 cfg）。
	maxSize := currentMaxUploadSize(h.cfg)

	// 在解析 multipart 表单前用 MaxBytesReader 包装请求体，超限时提前中断连接，
	// 避免超大文件被完整接收后才拒绝，也防止占用过多内存 / 磁盘。
	// 额外留出 1 MiB 给 multipart 边界、表单字段等开销。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSize+(1<<20))

	file, err := c.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			maxMB := maxSize / (1024 * 1024)
			utils.BadRequest(c, fmt.Sprintf("文件大小超过限制（最大%dMB）", maxMB))
			return
		}
		utils.BadRequest(c, "请选择APK文件")
		return
	}

	// Validate file extension
	ext := filepath.Ext(file.Filename)
	if ext != ".apk" {
		utils.BadRequest(c, "只支持.apk文件")
		return
	}

	// Validate file size（MaxBytesReader 已拦截整体请求体，此处再按精确上限二次校验）
	if file.Size > maxSize {
		maxMB := maxSize / (1024 * 1024)
		utils.BadRequest(c, fmt.Sprintf("文件大小超过限制（最大%dMB）", maxMB))
		return
	}

	// Save uploaded file to a dedicated temp directory (与正式 apk/ 目录分开，
	// 崩溃残留不会混进包名目录；仍在 UPLOAD_DIR 下以保证 os.Rename 同文件系统)
	tmpDir := filepath.Join(h.cfg.UploadDir, utils.TmpSubDir)
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		utils.InternalError(c, "创建上传目录失败")
		return
	}
	tmpFile, err := os.CreateTemp(tmpDir, "upload_*.apk")
	if err != nil {
		utils.InternalError(c, "创建临时文件失败")
		return
	}
	tempPath := tmpFile.Name()
	tmpFile.Close() // 交给 SaveUploadedFile 写入

	if err := c.SaveUploadedFile(file, tempPath); err != nil {
		os.Remove(tempPath)
		utils.InternalError(c, "文件保存失败")
		return
	}

	// Parse APK — 验证文件合法性（必须成功解析出关键字段）
	apkInfo, err := services.ParseApk(tempPath)
	if err != nil {
		os.Remove(tempPath)
		utils.BadRequest(c, fmt.Sprintf("APK解析失败: %v", err))
		return
	}
	if apkInfo.PackageName == "" {
		os.Remove(tempPath)
		utils.BadRequest(c, "无法提取APK包名，文件可能不是合法的APK")
		return
	}
	// versionCode 解析失败会返回 0（不再伪造默认值）。拒绝入库，避免假值污染
	// 版本唯一性判断（多个解析失败的包都会是 0）。
	if apkInfo.VersionCode <= 0 {
		os.Remove(tempPath)
		utils.BadRequest(c, "无法解析APK版本号（versionCode），文件可能已加固或损坏")
		return
	}
	if apkInfo.VersionName == "" {
		os.Remove(tempPath)
		utils.BadRequest(c, "无法解析APK版本名（versionName），文件可能已加固或损坏")
		return
	}

	// === 安全校验：包名 / 版本名格式 ===
	// 防止攻击者通过精心构造的 APK 让 packageName / versionName 包含路径穿越字符
	if err := utils.ValidatePackageName(apkInfo.PackageName); err != nil {
		os.Remove(tempPath)
		utils.BadRequest(c, "包名不合法: "+err.Error())
		return
	}
	safeVersionName, err := utils.SanitizePathSegment(apkInfo.VersionName)
	if err != nil {
		os.Remove(tempPath)
		utils.BadRequest(c, "版本名不合法: "+err.Error())
		return
	}

	// 按包名串行化后续的落盘 + 事务，避免同包名并发上传的竞态
	unlock := lockPackageUpload(apkInfo.PackageName)
	defer unlock()

	// === 计算最终落盘路径并做越界校验 ===
	// 版本唯一性约束是 app_id + version_code，而 versionName 在不同 versionCode
	// 间可能重复（热修复、渠道包等）。文件名必须带上 versionCode，否则同名版本会互相覆盖，
	// 导致数据库记录指向的文件与实际内容、file_hash/file_size 不一致。
	versionFileBase := fmt.Sprintf("%s-%d", safeVersionName, apkInfo.VersionCode)
	apkRoot := filepath.Join(h.cfg.UploadDir, utils.ApkSubDir)
	apkDir := filepath.Join(apkRoot, apkInfo.PackageName)
	finalPath := filepath.Join(apkDir, fmt.Sprintf("%s.apk", versionFileBase))
	if _, perr := utils.EnsureInside(apkRoot, finalPath); perr != nil {
		os.Remove(tempPath)
		utils.BadRequest(c, "拒绝越界路径")
		return
	}

	if err := os.MkdirAll(apkDir, 0755); err != nil {
		os.Remove(tempPath)
		utils.InternalError(c, "创建应用目录失败")
		return
	}
	// 落盘前检查目标是否已存在，避免覆盖同 versionCode 的既有文件
	// （真正的重复会在事务内按 app_id + version_code 再次拒绝）。
	if _, serr := os.Stat(finalPath); serr == nil {
		os.Remove(tempPath)
		utils.BadRequest(c, fmt.Sprintf("该版本文件已存在（versionCode=%d）", apkInfo.VersionCode))
		return
	} else if !os.IsNotExist(serr) {
		os.Remove(tempPath)
		utils.InternalError(c, "检查目标文件失败")
		return
	}
	if err := os.Rename(tempPath, finalPath); err != nil {
		os.Remove(tempPath)
		utils.InternalError(c, "文件落盘失败")
		return
	}

	// 后续任何失败路径都需要清理 finalPath 和 iconPath
	iconPath := ""
	cleanupFiles := func() {
		if finalPath != "" {
			if rerr := os.Remove(finalPath); rerr != nil && !os.IsNotExist(rerr) {
				log.Printf("UploadApk cleanup: remove apk %q: %v", finalPath, rerr)
			}
		}
		if iconPath != "" {
			if rerr := os.Remove(iconPath); rerr != nil && !os.IsNotExist(rerr) {
				log.Printf("UploadApk cleanup: remove icon %q: %v", iconPath, rerr)
			}
		}
	}

	// Calculate SHA-256 hash
	fileHash, err := computeFileHash(finalPath)
	if err != nil {
		log.Printf("Warning: failed to compute file hash for %s: %v", finalPath, err)
		fileHash = ""
	}

	// Save icon（同样要保证落点位于 icons 子目录内）
	rawIconPath, ierr := services.SaveIcon(h.cfg.UploadDir, apkInfo.PackageName, versionFileBase, apkInfo.IconData)
	if ierr == nil && rawIconPath != "" {
		iconsRoot := filepath.Join(h.cfg.UploadDir, utils.IconSubDir)
		if _, perr := utils.EnsureInside(iconsRoot, rawIconPath); perr != nil {
			log.Printf("UploadApk: icon path escaped icons root: %v", perr)
			_ = os.Remove(rawIconPath)
			iconPath = ""
		} else {
			iconPath = rawIconPath
		}
	}

	// === 数据库操作放进事务，任一步失败统一回滚 ===
	var (
		app     models.App
		version models.AppVersion
	)
	txErr := database.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Where("package_name = ?", apkInfo.PackageName).First(&app)
		if result.Error != nil {
			app = models.App{
				PackageName: apkInfo.PackageName,
				Name:        apkInfo.AppName,
				Category:    c.PostForm("category"),
				IconPath:    iconPath,
			}
			if app.Name == "" {
				app.Name = apkInfo.PackageName
			}
			if app.Category == "" {
				app.Category = "其他"
			}
			if err := tx.Create(&app).Error; err != nil {
				return fmt.Errorf("创建应用失败: %w", err)
			}
		}

		// 同一 App 内 versionCode 唯一
		var existingVer models.AppVersion
		if tx.Where("app_id = ? AND version_code = ?", app.ID, apkInfo.VersionCode).First(&existingVer).Error == nil {
			return errVersionExists{code: apkInfo.VersionCode}
		}

		version = models.AppVersion{
			AppID:       app.ID,
			VersionName: safeVersionName,
			VersionCode: apkInfo.VersionCode,
			FileSize:    file.Size,
			FilePath:    finalPath,
			FileHash:    fileHash,
			IconPath:    iconPath,
			MinSDK:      apkInfo.MinSDK,
			TargetSDK:   apkInfo.TargetSDK,
			Permissions: encodePermissions(apkInfo.Permissions),
			ChangeLog:   c.PostForm("change_log"),
		}
		if err := tx.Create(&version).Error; err != nil {
			return fmt.Errorf("创建版本失败: %w", err)
		}

		// 首个版本自动设为默认版本
		var versionCount int64
		tx.Model(&models.AppVersion{}).Where("app_id = ?", app.ID).Count(&versionCount)
		if versionCount == 1 {
			if err := tx.Model(&app).Update("DefaultVerID", version.ID).Error; err != nil {
				return fmt.Errorf("设置默认版本失败: %w", err)
			}
		}

		// 应用还没图标时，把当前版本图标提升为应用图标
		if iconPath != "" && app.IconPath == "" {
			if err := tx.Model(&app).Update("icon_path", iconPath).Error; err != nil {
				return fmt.Errorf("更新应用图标失败: %w", err)
			}
		}
		return nil
	})

	if txErr != nil {
		cleanupFiles()
		if dup, ok := txErr.(errVersionExists); ok {
			utils.BadRequest(c, fmt.Sprintf("该版本已存在（versionCode=%d）", dup.code))
			return
		}
		log.Printf("UploadApk: transaction failed: %v", txErr)
		utils.InternalError(c, "保存失败: "+txErr.Error())
		return
	}

	utils.Success(c, gin.H{
		"app":     app,
		"version": version,
	})
}

// errVersionExists 用于在事务内传递"版本已存在"的业务错误，便于上层根据类型分支处理
type errVersionExists struct{ code int64 }

func (e errVersionExists) Error() string {
	return fmt.Sprintf("version already exists: %d", e.code)
}

// currentMaxUploadSize 返回当前生效的上传上限。
// 优先读取数据库 settings.upload_max_size，缺失或解析失败时回退到启动时的 cfg.MaxUploadSize。
func currentMaxUploadSize(cfg *config.Config) int64 {
	s := database.GetSetting(utils.SettingUploadMaxSize, "")
	if s != "" {
		if v, err := strconv.ParseInt(s, 10, 64); err == nil && v > 0 {
			return v
		}
	}
	return cfg.MaxUploadSize
}

// computeFileHash 计算文件的 SHA-256 哈希值
func computeFileHash(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// =============================================================================
// 应用管理 Handler（管理员专属）
// =============================================================================

// UpdateAppRequest 更新应用信息的请求体
type UpdateAppRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Category    *string `json:"category"`
}

func (h *AppsHandler) UpdateApp(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.BadRequest(c, "无效的应用ID")
		return
	}

	var app models.App
	if err := database.DB.First(&app, id).Error; err != nil {
		utils.NotFound(c, "应用不存在")
		return
	}

	var req UpdateAppRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "无效的请求参数")
		return
	}

	// handler 层显式校验：SQLite 不强制 varchar 长度，需在此挡住空名称/超长文本
	updates := map[string]interface{}{}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			utils.BadRequest(c, "应用名称不能为空")
			return
		}
		if len(name) > 255 {
			utils.BadRequest(c, "应用名称过长（最多 255 字符）")
			return
		}
		updates["name"] = name
	}
	if req.Description != nil {
		if len(*req.Description) > 2000 {
			utils.BadRequest(c, "应用描述过长（最多 2000 字符）")
			return
		}
		updates["description"] = *req.Description
	}
	if req.Category != nil {
		category := strings.TrimSpace(*req.Category)
		if len(category) > 64 {
			utils.BadRequest(c, "分类过长（最多 64 字符）")
			return
		}
		updates["category"] = category
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&app).Updates(updates).Error; err != nil {
			utils.InternalError(c, "更新应用失败")
			return
		}
		// 重新查询，返回更新后的最新数据而非更新前快照
		if err := database.DB.First(&app, id).Error; err != nil {
			utils.InternalError(c, "读取更新结果失败")
			return
		}
	}

	utils.Success(c, app)
}

// DeleteApp deletes an app and all its versions with associated files
func (h *AppsHandler) DeleteApp(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.BadRequest(c, "无效的应用ID")
		return
	}

	var app models.App
	if err := database.DB.First(&app, id).Error; err != nil {
		utils.NotFound(c, "应用不存在")
		return
	}

	// 先在事务内显式删除记录（版本再应用），提交成功后再删文件。
	// 若反过来先删文件，一旦 DB 删除失败，文件已丢而记录仍在，数据更不一致。
	// 文件删除失败只是磁盘空间泄漏，仅记录日志即可。
	var versions []models.AppVersion
	database.DB.Where("app_id = ?", app.ID).Find(&versions)

	txErr := database.DB.Transaction(func(tx *gorm.DB) error {
		// 先把默认版本指针置空，避免外键/约束在删版本时报错
		if err := tx.Model(&models.App{}).Where("id = ?", app.ID).Update("default_ver_id", nil).Error; err != nil {
			return err
		}
		if err := tx.Where("app_id = ?", app.ID).Delete(&models.AppVersion{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&models.App{}, app.ID).Error; err != nil {
			return err
		}
		return nil
	})
	if txErr != nil {
		log.Printf("Error: failed to delete app from DB (ID=%d): %v", app.ID, txErr)
		utils.InternalError(c, "删除应用失败")
		return
	}

	// 记录删除成功后再清理文件（best-effort）
	for _, v := range versions {
		if v.FilePath != "" {
			if err := os.Remove(v.FilePath); err != nil && !os.IsNotExist(err) {
				log.Printf("Warning: failed to delete APK file %s: %v", v.FilePath, err)
			}
		}
		if v.IconPath != "" {
			if err := os.Remove(v.IconPath); err != nil && !os.IsNotExist(err) {
				log.Printf("Warning: failed to delete icon file %s: %v", v.IconPath, err)
			}
		}
	}

	utils.Success(c, nil)
}

// SetDefaultVersion sets the default version for an app
func (h *AppsHandler) SetDefaultVersion(c *gin.Context) {
	appID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.BadRequest(c, "无效的应用ID")
		return
	}
	versionID, err := strconv.Atoi(c.Param("versionId"))
	if err != nil {
		utils.BadRequest(c, "无效的版本ID")
		return
	}

	var version models.AppVersion
	if err := database.DB.Where("id = ? AND app_id = ?", versionID, appID).First(&version).Error; err != nil {
		utils.NotFound(c, "版本不存在")
		return
	}

	if err := database.DB.Model(&models.App{}).Where("id = ?", appID).Update("DefaultVerID", versionID).Error; err != nil {
		utils.InternalError(c, "设置默认版本失败")
		return
	}
	utils.Success(c, nil)
}

// DeleteVersion deletes a specific version (cannot delete default or last version)
func (h *AppsHandler) DeleteVersion(c *gin.Context) {
	appID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.BadRequest(c, "无效的应用ID")
		return
	}
	versionID, err := strconv.Atoi(c.Param("versionId"))
	if err != nil {
		utils.BadRequest(c, "无效的版本ID")
		return
	}

	var version models.AppVersion
	if err := database.DB.Where("id = ? AND app_id = ?", versionID, appID).First(&version).Error; err != nil {
		utils.NotFound(c, "版本不存在")
		return
	}

	// Check if it's the default version
	var app models.App
	database.DB.First(&app, appID)
	if app.DefaultVerID != nil && *app.DefaultVerID == uint(versionID) {
		utils.BadRequest(c, "不能删除默认版本，请先设置其他版本为默认")
		return
	}

	// Check if it's the last version
	var count int64
	database.DB.Model(&models.AppVersion{}).Where("app_id = ?", appID).Count(&count)
	if count <= 1 {
		utils.BadRequest(c, "不能删除最后一个版本")
		return
	}

	// 先删数据库记录，成功后再删文件（文件删失败仅泄漏磁盘空间）
	if err := database.DB.Delete(&version).Error; err != nil {
		log.Printf("Error: failed to delete version from DB (ID=%d): %v", version.ID, err)
		utils.InternalError(c, "删除版本失败")
		return
	}

	if version.FilePath != "" {
		if err := os.Remove(version.FilePath); err != nil && !os.IsNotExist(err) {
			log.Printf("Warning: failed to delete APK file %s: %v", version.FilePath, err)
		}
	}
	if version.IconPath != "" {
		if err := os.Remove(version.IconPath); err != nil && !os.IsNotExist(err) {
			log.Printf("Warning: failed to delete icon file %s: %v", version.IconPath, err)
		}
	}

	utils.Success(c, nil)
}

// GetCategories returns list of unique categories
func (h *AppsHandler) GetCategories(c *gin.Context) {
	var categories []string
	database.DB.Model(&models.App{}).Distinct("category").Pluck("category", &categories)
	utils.Success(c, categories)
}

// escapeLike 转义 SQL LIKE 中的特殊字符（配合 ESCAPE '\'），
// 使搜索词中的 %、_、\ 作为字面量匹配。
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// encodePermissions 将权限列表序列化为 JSON 数组字符串，与模型默认值 '[]' 一致。
// 统一存 JSON（而非逗号分隔），前端用 JSON.parse 解析，避免两种格式并存。
func encodePermissions(perms []string) string {
	if len(perms) == 0 {
		return "[]"
	}
	b, err := json.Marshal(perms)
	if err != nil {
		return "[]"
	}
	return string(b)
}
