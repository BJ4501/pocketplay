package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"pocketplay-server/config"
	"pocketplay-server/database"
	"pocketplay-server/models"
	"pocketplay-server/utils"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

// loginFailureDelay 是登录失败的固定延迟时间，用于减缓在线密码爆破。
// 对所有失败路径（用户不存在 / 密码错误）统一延迟，避免时序探测出用户名是否存在。
const loginFailureDelay = 1 * time.Second

// 限流器条目的回收策略：每隔 limiterSweepInterval 清理一次闲置超过 limiterIdleTTL 的 IP，
// 避免长期运行时 map 随来源 IP 数无限增长。
const (
	limiterSweepInterval = 10 * time.Minute
	limiterIdleTTL       = time.Hour
)

// limiterEntry 是单个来源 IP 的令牌桶及其最近访问时间
type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// ipRateLimiter 为每个来源 IP 维护一个令牌桶，用于给登录接口限流，
// 弥补 time.Sleep 对并发爆破几乎无效的问题。
// 来源 IP 取自 c.ClientIP()，其可信度依赖 main.go 中的 SetTrustedProxies 配置。
type ipRateLimiter struct {
	mu        sync.Mutex
	entries   map[string]*limiterEntry
	r         rate.Limit
	b         int
	lastSweep time.Time
}

// newIPRateLimiter 创建限流器：r 为令牌补充速率，b 为突发上限。
func newIPRateLimiter(r rate.Limit, b int) *ipRateLimiter {
	return &ipRateLimiter{entries: make(map[string]*limiterEntry), r: r, b: b, lastSweep: time.Now()}
}

// allow 判断来自 ip 的本次请求是否放行，并顺带回收闲置条目。
func (l *ipRateLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	l.sweepLocked(now)

	entry, ok := l.entries[ip]
	if !ok {
		entry = &limiterEntry{limiter: rate.NewLimiter(l.r, l.b)}
		l.entries[ip] = entry
	}
	entry.lastSeen = now
	return entry.limiter.Allow()
}

// sweepLocked 删除闲置超过 limiterIdleTTL 的条目；调用方必须已持有 l.mu。
func (l *ipRateLimiter) sweepLocked(now time.Time) {
	if now.Sub(l.lastSweep) < limiterSweepInterval {
		return
	}
	for ip, entry := range l.entries {
		if now.Sub(entry.lastSeen) > limiterIdleTTL {
			delete(l.entries, ip)
		}
	}
	l.lastSweep = now
}

// loginLimiter：每个 IP 平均每 3 秒补充 1 个令牌、突发上限 5 次，
// 允许正常用户偶尔重试，同时显著拖慢爆破。
var loginLimiter = newIPRateLimiter(rate.Every(3*time.Second), 5)

type AuthHandler struct {
	cfg *config.Config
}

func NewAuthHandler(cfg *config.Config) *AuthHandler {
	return &AuthHandler{cfg: cfg}
}

// =============================================================================
// 认证相关 Handler
// =============================================================================

type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	// 基于来源 IP 的令牌桶限流，减缓在线爆破
	if !loginLimiter.allow(c.ClientIP()) {
		utils.Error(c, http.StatusTooManyRequests, "登录尝试过于频繁，请稍后再试")
		return
	}

	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "请输入用户名和密码")
		return
	}

	var user models.User
	if err := database.DB.Where("username = ?", req.Username).First(&user).Error; err != nil {
		time.Sleep(loginFailureDelay)
		utils.Unauthorized(c, "用户名或密码错误")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		time.Sleep(loginFailureDelay)
		utils.Unauthorized(c, "用户名或密码错误")
		return
	}

	token, err := h.issueToken(&user)
	if err != nil {
		utils.InternalError(c, "生成Token失败")
		return
	}

	utils.Success(c, gin.H{
		"token":    token,
		"user_id":  user.ID,
		"username": user.Username,
		"role":     user.Role,
	})
}

// issueToken 按用户当前状态（含 TokenVersion）签发 JWT。
func (h *AuthHandler) issueToken(user *models.User) (string, error) {
	subject := utils.TokenSubject{
		UserID:       user.ID,
		Username:     user.Username,
		Role:         user.Role,
		TokenVersion: user.TokenVersion,
	}
	return utils.GenerateToken(subject, h.cfg.JWTSecret, h.cfg.TokenExpireHours)
}

// GetCurrentUser 返回当前登录用户的最新信息。
func (h *AuthHandler) GetCurrentUser(c *gin.Context) {
	userID, _ := c.Get("user_id")

	// 查库返回最新用户信息，而不是回显 token 里的 claims。
	// 用户被删除或降级后，前端调用本接口即可拿到真实状态（被删则 401）。
	var user models.User
	if err := database.DB.First(&user, userID).Error; err != nil {
		utils.Unauthorized(c, "用户不存在或已被删除")
		return
	}

	utils.Success(c, gin.H{
		"user_id":  user.ID,
		"username": user.Username,
		"role":     user.Role,
	})
}

type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required,min=6"`
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	userID, _ := c.Get("user_id")

	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "新密码至少6位")
		return
	}

	var user models.User
	if err := database.DB.First(&user, userID).Error; err != nil {
		utils.NotFound(c, "用户不存在")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.OldPassword)); err != nil {
		utils.BadRequest(c, "旧密码错误")
		return
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		utils.InternalError(c, "密码加密失败")
		return
	}

	// 自增 TokenVersion：此前签发的所有 token（含可能已泄露的）立即失效
	user.Password = string(hashed)
	user.TokenVersion++
	if err := database.DB.Save(&user).Error; err != nil {
		utils.InternalError(c, "保存新密码失败")
		return
	}

	// 当前会话的旧 token 也已失效，返回新 token 供前端替换，避免改完密码被踢下线
	token, err := h.issueToken(&user)
	if err != nil {
		utils.InternalError(c, "生成Token失败")
		return
	}
	utils.Success(c, gin.H{"token": token})
}

// =============================================================================
// 文件服务 Handler（APK 下载 + 图标）
// =============================================================================

// sanitizeFilename 清理文件名中的特殊字符，防止 Content-Disposition 头注入
func sanitizeFilename(name string) string {
	return strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r == '\n' || r == '\r' || r == ';' {
			return -1
		}
		return r
	}, name)
}

// contentDisposition 生成同时带 ASCII 回退 filename 与 RFC 5987 filename* 的
// attachment 头，保证含中文/非 ASCII 的文件名在各浏览器都能正确显示。
func contentDisposition(name string) string {
	name = sanitizeFilename(name)
	// ASCII 回退：非 ASCII 字符替换为下划线
	ascii := strings.Map(func(r rune) rune {
		if r > 127 {
			return '_'
		}
		return r
	}, name)
	return fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", ascii, url.PathEscape(name))
}

// downloadFileName 组装对用户友好的下载文件名：<包名>-<版本名>.apk。
// 磁盘上的文件名只由 ID 构成（与 APK 内字段解耦），因此这里按数据库字段还原。
func downloadFileName(version *models.AppVersion) string {
	var app models.App
	pkg := ""
	if database.DB.Select("package_name").First(&app, version.AppID).Error == nil {
		pkg = app.PackageName
	}
	name := strings.TrimSpace(version.VersionName)
	switch {
	case pkg != "" && name != "":
		return fmt.Sprintf("%s-%s.apk", pkg, name)
	case pkg != "":
		return fmt.Sprintf("%s-%d.apk", pkg, version.VersionCode)
	default:
		return fmt.Sprintf("app-%d.apk", version.ID)
	}
}

// ServeFile 通过版本 ID 提供 APK 文件下载。
// 即便 FilePath 来自数据库（理论上可信），也强制做一次根目录前缀校验，
// 与图标接口对齐，杜绝数据被异常写入后导致的任意文件读取风险。
func ServeFile(c *gin.Context) {
	versionID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.BadRequest(c, "无效的版本ID")
		return
	}

	cfg := c.MustGet("config").(*config.Config)

	var version models.AppVersion
	if err := database.DB.First(&version, versionID).Error; err != nil {
		utils.NotFound(c, "版本不存在")
		return
	}

	safePath, perr := utils.ResolveStoragePath(cfg.UploadDir, utils.ApkSubDir, version.FilePath)
	if perr != nil {
		log.Printf("ServeFile: illegal path %q: %v", version.FilePath, perr)
		utils.BadRequest(c, "非法文件路径")
		return
	}

	if _, err := os.Stat(safePath); os.IsNotExist(err) {
		utils.NotFound(c, "文件不存在")
		return
	}

	// 原子自增下载计数，避免并发下的 lost update（不属于安全问题但顺手修一下）
	database.DB.Model(&models.AppVersion{}).
		Where("id = ?", version.ID).
		UpdateColumn("downloads", gorm.Expr("downloads + 1"))

	// 磁盘文件名现在只是 <versionCode>.apk，对用户没有意义，
	// 下载名按"包名-版本名"组装（缺失时回退到磁盘文件名）。
	c.Header("Content-Disposition", contentDisposition(downloadFileName(&version)))
	c.Header("Content-Type", "application/vnd.android.package-archive")
	c.File(safePath)
}

// ServeAppIcon 提供应用默认图标（从 App 的 icon_path 字段获取）
func ServeAppIcon(c *gin.Context) {
	appID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.BadRequest(c, "无效的应用ID")
		return
	}

	cfg := c.MustGet("config").(*config.Config)

	var app models.App
	if err := database.DB.First(&app, appID).Error; err != nil {
		utils.NotFound(c, "应用不存在")
		return
	}

	if app.IconPath == "" {
		// 无图标时返回 404，由前端用应用名首字母兜底（默认图标文件并不存在）
		utils.NotFound(c, "无图标")
		return
	}

	safePath, perr := utils.ResolveStoragePath(cfg.UploadDir, utils.IconSubDir, app.IconPath)
	if perr != nil {
		log.Printf("ServeAppIcon: illegal path %q: %v", app.IconPath, perr)
		utils.BadRequest(c, "非法图标路径")
		return
	}

	c.File(safePath)
}

// ServeVersionIcon 提供指定版本图标
func ServeVersionIcon(c *gin.Context) {
	versionID, err := strconv.Atoi(c.Param("versionId"))
	if err != nil {
		utils.BadRequest(c, "无效的版本ID")
		return
	}

	cfg := c.MustGet("config").(*config.Config)

	var version models.AppVersion
	if err := database.DB.First(&version, versionID).Error; err != nil {
		utils.NotFound(c, "版本不存在")
		return
	}

	if version.IconPath == "" {
		utils.NotFound(c, "无图标")
		return
	}

	safePath, perr := utils.ResolveStoragePath(cfg.UploadDir, utils.IconSubDir, version.IconPath)
	if perr != nil {
		log.Printf("ServeVersionIcon: illegal path %q: %v", version.IconPath, perr)
		utils.BadRequest(c, "非法图标路径")
		return
	}

	c.File(safePath)
}

// =============================================================================
// 系统设置 Handler
// =============================================================================

// GetPublicSettings 返回公开的系统配置（无需认证）
func GetPublicSettings(c *gin.Context) {
	accessMode := database.GetSetting(utils.SettingAccessMode, utils.DefaultAccessMode)
	siteName := database.GetSetting(utils.SettingSiteName, utils.DefaultSiteName)
	uploadMaxStr := database.GetSetting(utils.SettingUploadMaxSize, utils.DefaultUploadMaxSize)
	uploadMax, _ := strconv.ParseInt(uploadMaxStr, 10, 64)

	utils.Success(c, gin.H{
		"site_name":       siteName,
		"access_mode":     accessMode,
		"upload_max_size": uploadMax,
	})
}

// UpdateSettings 更新系统配置（管理员专属）
type UpdateSettingsRequest struct {
	SiteName      *string `json:"site_name"`
	AccessMode    *string `json:"access_mode"`
	UploadMaxSize *int64  `json:"upload_max_size"` // 单位字节
}

// uploadMaxSizeUpperBound 允许设置的上传上限的硬性最大值（10 GiB），防止误填导致磁盘耗尽
const uploadMaxSizeUpperBound int64 = 10 * 1024 * 1024 * 1024

// maxSiteNameLen 站点名称最大字符数（settings.value 列上限为 500 字节，留足余量）
const maxSiteNameLen = 64

// normalizeSettingsRequest 校验并就地归一化设置请求（站点名称去除首尾空白）。
// 返回空串表示全部合法，否则返回面向用户的错误提示。
func normalizeSettingsRequest(req *UpdateSettingsRequest) string {
	if req.SiteName != nil {
		name := strings.TrimSpace(*req.SiteName)
		if name == "" {
			return "站点名称不能为空"
		}
		if utf8.RuneCountInString(name) > maxSiteNameLen {
			return fmt.Sprintf("站点名称过长（最多 %d 个字符）", maxSiteNameLen)
		}
		req.SiteName = &name
	}

	if req.AccessMode != nil &&
		*req.AccessMode != utils.AccessModePublic && *req.AccessMode != utils.AccessModeLoginRequired {
		return "访问模式只能是 public 或 login_required"
	}

	if req.UploadMaxSize != nil &&
		(*req.UploadMaxSize <= 0 || *req.UploadMaxSize > uploadMaxSizeUpperBound) {
		return "上传上限必须在 1 字节 ~ 10 GiB 之间"
	}
	return ""
}

func UpdateSettings(c *gin.Context) {
	var req UpdateSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "无效的请求参数")
		return
	}

	// 先校验所有字段，全部合法后再写入，避免"部分成功"（如 site_name 已写、access_mode 校验失败）
	if msg := normalizeSettingsRequest(&req); msg != "" {
		utils.BadRequest(c, msg)
		return
	}

	if req.SiteName != nil {
		if err := database.SetSetting(utils.SettingSiteName, *req.SiteName); err != nil {
			utils.InternalError(c, "保存站点名称失败")
			return
		}
	}
	if req.AccessMode != nil {
		if err := database.SetSetting(utils.SettingAccessMode, *req.AccessMode); err != nil {
			utils.InternalError(c, "保存访问模式失败")
			return
		}
	}
	if req.UploadMaxSize != nil {
		if err := database.SetSetting(utils.SettingUploadMaxSize, strconv.FormatInt(*req.UploadMaxSize, 10)); err != nil {
			utils.InternalError(c, "保存上传上限失败")
			return
		}
	}

	uploadMaxStr := database.GetSetting(utils.SettingUploadMaxSize, utils.DefaultUploadMaxSize)
	uploadMax, _ := strconv.ParseInt(uploadMaxStr, 10, 64)

	utils.Success(c, gin.H{
		"site_name":       database.GetSetting(utils.SettingSiteName, utils.DefaultSiteName),
		"access_mode":     database.GetSetting(utils.SettingAccessMode, utils.DefaultAccessMode),
		"upload_max_size": uploadMax,
	})
}

// =============================================================================
// 用户管理 Handler（管理员专属）
// =============================================================================

func ListUsers(c *gin.Context) {
	var users []models.User
	if err := database.DB.Order("created_at desc").Find(&users).Error; err != nil {
		utils.InternalError(c, "获取用户列表失败")
		return
	}
	utils.Success(c, users)
}

type CreateUserRequest struct {
	Username string `json:"username" binding:"required,min=3"`
	Password string `json:"password" binding:"required,min=6"`
	Role     string `json:"role"`
}

func CreateUser(c *gin.Context) {
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "用户名至少3位，密码至少6位")
		return
	}

	if req.Role == "" {
		req.Role = utils.RoleUser
	}
	if req.Role != utils.RoleAdmin && req.Role != utils.RoleUser {
		utils.BadRequest(c, "角色只能是 admin 或 user")
		return
	}

	// 检查用户名是否已存在
	var existing models.User
	if database.DB.Where("username = ?", req.Username).First(&existing).Error == nil {
		utils.BadRequest(c, "用户名已存在")
		return
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		utils.InternalError(c, "密码加密失败")
		return
	}

	user := models.User{
		Username: req.Username,
		Password: string(hashed),
		Role:     req.Role,
	}
	if err := database.DB.Create(&user).Error; err != nil {
		utils.InternalError(c, "创建用户失败")
		return
	}

	utils.Success(c, user)
}

// UpdateUserRole 修改指定用户的角色（管理员专属）
type UpdateUserRoleRequest struct {
	Role string `json:"role" binding:"required"`
}

func UpdateUserRole(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.BadRequest(c, "无效的用户ID")
		return
	}

	var req UpdateUserRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "请提供角色")
		return
	}
	if req.Role != utils.RoleAdmin && req.Role != utils.RoleUser {
		utils.BadRequest(c, "角色只能是 admin 或 user")
		return
	}

	var target models.User
	if err := database.DB.First(&target, id).Error; err != nil {
		utils.NotFound(c, "用户不存在")
		return
	}

	// 防止管理员把自己降级，避免误操作后失去管理权限
	currentUserID, _ := c.Get("user_id")
	if uint(id) == currentUserID.(uint) && req.Role != utils.RoleAdmin {
		utils.BadRequest(c, "不能修改自己的管理员角色")
		return
	}

	// 防止降级最后一个管理员，避免系统失管
	if target.Role == utils.RoleAdmin && req.Role != utils.RoleAdmin {
		var adminCount int64
		database.DB.Model(&models.User{}).Where("role = ?", utils.RoleAdmin).Count(&adminCount)
		if adminCount <= 1 {
			utils.BadRequest(c, "不能降级最后一个管理员")
			return
		}
	}

	target.Role = req.Role
	if err := database.DB.Save(&target).Error; err != nil {
		utils.InternalError(c, "修改角色失败")
		return
	}
	utils.Success(c, target)
}

func DeleteUser(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		utils.BadRequest(c, "无效的用户ID")
		return
	}

	// 防止删除自己
	currentUserID, _ := c.Get("user_id")
	if uint(id) == currentUserID.(uint) {
		utils.BadRequest(c, "不能删除自己")
		return
	}

	// 防止删除最后一个管理员，避免系统失管
	var target models.User
	if err := database.DB.First(&target, id).Error; err != nil {
		utils.NotFound(c, "用户不存在")
		return
	}
	if target.Role == utils.RoleAdmin {
		var adminCount int64
		database.DB.Model(&models.User{}).Where("role = ?", utils.RoleAdmin).Count(&adminCount)
		if adminCount <= 1 {
			utils.BadRequest(c, "不能删除最后一个管理员")
			return
		}
	}

	if err := database.DB.Delete(&models.User{}, id).Error; err != nil {
		utils.InternalError(c, "删除用户失败")
		return
	}
	utils.Success(c, nil)
}

// =============================================================================
// 种子数据
// =============================================================================

// SeedAdmin 创建默认管理员账号。
// 密码优先取环境变量 ADMIN_PASSWORD；未设置时随机生成并仅在首次启动日志打印一次，
// 避免硬编码 admin123 这类弱默认密码长期存在。
func SeedAdmin(cfg *config.Config) {
	var count int64
	database.DB.Model(&models.User{}).Count(&count)
	if count != 0 {
		return
	}

	password := os.Getenv("ADMIN_PASSWORD")
	generated := false
	if password == "" {
		buf := make([]byte, 9)
		if _, err := rand.Read(buf); err != nil {
			log.Fatalf("Failed to generate admin password: %v", err)
		}
		password = hex.EncodeToString(buf)
		generated = true
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("Failed to hash admin password: %v", err)
	}
	if err := database.DB.Create(&models.User{
		Username: "admin",
		Password: string(hashed),
		Role:     utils.RoleAdmin,
	}).Error; err != nil {
		log.Fatalf("Failed to create default admin: %v", err)
	}

	if generated {
		log.Printf("Default admin user created: admin / %s （随机生成，请立即登录并修改）", password)
	} else {
		log.Println("Default admin user created: admin （密码取自 ADMIN_PASSWORD） — 请及时修改")
	}
}
