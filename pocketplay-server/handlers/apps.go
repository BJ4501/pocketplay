package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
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

// versionBrief 是列表接口返回的精简版本信息，只含列表页真正会用到的字段。
type versionBrief struct {
	ID          uint   `json:"id"`
	AppID       uint   `json:"app_id"`
	VersionName string `json:"version_name"`
	VersionCode int64  `json:"version_code"`
	FileSize    int64  `json:"file_size"`
}

// appSummary 是列表接口的返回元素：应用字段 + 版本数量 + 展示用版本。
// 列表页只需要默认版本（缺失时取 versionCode 最大的版本）的名称和体积，
// 返回全部版本（含 permissions、change_log 长文本）会明显浪费带宽与内存。
type appSummary struct {
	models.App
	VersionCount   int           `json:"version_count"`
	DisplayVersion *versionBrief `json:"display_version"`
}

// ListApps returns a page of apps with only the version info the list view needs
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
	query := database.DB.Model(&models.App{})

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

	summaries, err := summarizeApps(apps)
	if err != nil {
		utils.InternalError(c, "获取版本信息失败")
		return
	}

	utils.Success(c, gin.H{
		"apps":      summaries,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// summarizeApps 为一页应用补上版本数量与展示版本。
// 只查询精简列（不含 permissions / change_log），一次查询覆盖整页应用。
func summarizeApps(apps []models.App) ([]appSummary, error) {
	summaries := make([]appSummary, len(apps))
	for i, app := range apps {
		summaries[i] = appSummary{App: app}
	}
	if len(apps) == 0 {
		return summaries, nil
	}

	ids := make([]uint, 0, len(apps))
	for _, app := range apps {
		ids = append(ids, app.ID)
	}

	var briefs []versionBrief
	if err := database.DB.Model(&models.AppVersion{}).
		Select("id", "app_id", "version_name", "version_code", "file_size").
		Where("app_id IN ?", ids).
		Order("version_code desc").
		Scan(&briefs).Error; err != nil {
		return nil, err
	}

	byApp := make(map[uint][]versionBrief, len(apps))
	for _, b := range briefs {
		byApp[b.AppID] = append(byApp[b.AppID], b)
	}

	for i := range summaries {
		list := byApp[summaries[i].ID]
		summaries[i].VersionCount = len(list)
		for j := range list {
			// 优先默认版本，缺失时用 versionCode 最大的（已按倒序排列）
			if summaries[i].DefaultVerID != nil && list[j].ID == *summaries[i].DefaultVerID {
				summaries[i].DisplayVersion = &list[j]
				break
			}
			if summaries[i].DisplayVersion == nil {
				summaries[i].DisplayVersion = &list[j]
			}
		}
	}
	return summaries, nil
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
	// CreateTemp 建出来是 0600，改成与其他上传文件一致的 0644，
	// 方便宿主机直接访问挂载卷里的 APK
	_ = tmpFile.Chmod(0644)

	// 边写盘边算 SHA-256：落盘后再整读一遍文件对 1 GiB 的包意味着多一整轮磁盘 IO
	fileHash, err := saveAndHash(file, tmpFile)
	tmpFile.Close()
	if err != nil {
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

	// === 业务校验：包名格式；版本名归一化 ===
	// 落盘路径只由 ID 与 versionCode 决定，这两个字段不再参与路径拼接，
	// 因此校验只需保证数据本身合理：包名符合 Java 包名规则，版本名去掉
	// 控制字符与路径分隔符后非空（`1.0.0 (build 42)` 这类版本名不再被拒收）。
	if err := utils.ValidatePackageName(apkInfo.PackageName); err != nil {
		os.Remove(tempPath)
		utils.BadRequest(c, "包名不合法: "+err.Error())
		return
	}
	versionName, err := utils.NormalizeVersionName(apkInfo.VersionName)
	if err != nil {
		os.Remove(tempPath)
		utils.BadRequest(c, "版本名不合法: "+err.Error())
		return
	}

	// 按包名串行化后续的落盘 + 事务，避免同包名并发上传的竞态
	unlock := lockPackageUpload(apkInfo.PackageName)
	defer unlock()

	// 落盘路径在事务内才能确定（依赖 app.ID），失败时需要清理这两个文件
	var apkAbsPath, iconAbsPath string
	cleanupFiles := func() {
		for _, p := range []string{apkAbsPath, iconAbsPath} {
			if p == "" {
				continue
			}
			if rerr := os.Remove(p); rerr != nil && !os.IsNotExist(rerr) {
				log.Printf("UploadApk cleanup: remove %q: %v", p, rerr)
			}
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

		// === 落盘：路径只由 app.ID + versionCode 决定 ===
		// 不再拼接 APK 内的包名/版本名，路径与不可信字段彻底解耦；
		// 数据库只保存相对 UPLOAD_DIR 的路径，数据目录整体迁移后依然可用。
		apkRelPath := utils.ApkRelPath(app.ID, apkInfo.VersionCode)
		absPath, perr := utils.ResolveStoragePath(h.cfg.UploadDir, utils.ApkSubDir, apkRelPath)
		if perr != nil {
			return fmt.Errorf("拒绝越界路径: %w", perr)
		}
		if err := os.MkdirAll(filepath.Dir(absPath), 0755); err != nil {
			return fmt.Errorf("创建应用目录失败: %w", err)
		}
		// 目标已存在说明有残留文件（DB 里并无该版本），直接覆盖会丢失原文件，
		// 这里保守地报错，由管理员确认后再处理。
		if _, serr := os.Stat(absPath); serr == nil {
			return fmt.Errorf("目标文件已存在: %s", apkRelPath)
		} else if !os.IsNotExist(serr) {
			return fmt.Errorf("检查目标文件失败: %w", serr)
		}
		if err := os.Rename(tempPath, absPath); err != nil {
			return fmt.Errorf("文件落盘失败: %w", err)
		}
		apkAbsPath = absPath

		// 图标同样按 ID 落盘，返回相对路径
		iconRelPath, ierr := services.SaveIcon(h.cfg.UploadDir, app.ID, apkInfo.VersionCode, apkInfo.IconData)
		if ierr != nil {
			log.Printf("UploadApk: save icon failed: %v", ierr)
			iconRelPath = ""
		} else if iconRelPath != "" {
			iconAbsPath, _ = utils.ResolveStoragePath(h.cfg.UploadDir, utils.IconSubDir, iconRelPath)
		}

		version = models.AppVersion{
			AppID:       app.ID,
			VersionName: versionName,
			VersionCode: apkInfo.VersionCode,
			FileSize:    file.Size,
			FilePath:    apkRelPath,
			FileHash:    fileHash,
			IconPath:    iconRelPath,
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
		if iconRelPath != "" && app.IconPath == "" {
			if err := tx.Model(&app).Update("icon_path", iconRelPath).Error; err != nil {
				return fmt.Errorf("更新应用图标失败: %w", err)
			}
			app.IconPath = iconRelPath
		}
		return nil
	})

	if txErr != nil {
		os.Remove(tempPath)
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

// saveAndHash 把上传的 multipart 文件写入 dst，同时用 io.TeeReader 顺带算出
// SHA-256，避免落盘后为了算哈希再把整个文件读一遍。
func saveAndHash(file *multipart.FileHeader, dst io.Writer) (string, error) {
	src, err := file.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()

	h := sha256.New()
	if _, err := io.Copy(dst, io.TeeReader(src, h)); err != nil {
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
		h.removeStoredFile(utils.ApkSubDir, v.FilePath)
		h.removeStoredFile(utils.IconSubDir, v.IconPath)
	}
	// 该应用的整个存储目录此时应已为空，顺手回收（非空则忽略）
	h.removeEmptyAppDirs(app.ID)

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

	h.removeStoredFile(utils.ApkSubDir, version.FilePath)
	h.removeStoredFile(utils.IconSubDir, version.IconPath)

	utils.Success(c, nil)
}

// removeStoredFile 按数据库中的相对路径删除文件（best-effort）。
// 删除失败只是磁盘空间泄漏，记录日志即可，不影响接口结果。
func (h *AppsHandler) removeStoredFile(subDir, relPath string) {
	if relPath == "" {
		return
	}
	absPath, err := utils.ResolveStoragePath(h.cfg.UploadDir, subDir, relPath)
	if err != nil {
		log.Printf("Warning: illegal stored path %q: %v", relPath, err)
		return
	}
	if err := os.Remove(absPath); err != nil && !os.IsNotExist(err) {
		log.Printf("Warning: failed to delete file %s: %v", absPath, err)
	}
}

// removeEmptyAppDirs 删除应用对应的 apk/<id>、icons/<id> 目录（仅在为空时成功）
func (h *AppsHandler) removeEmptyAppDirs(appID uint) {
	id := strconv.FormatUint(uint64(appID), 10)
	for _, sub := range []string{utils.ApkSubDir, utils.IconSubDir} {
		_ = os.Remove(filepath.Join(h.cfg.UploadDir, sub, id))
	}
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
