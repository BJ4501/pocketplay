package utils

// 存储子目录常量
const (
	ApkSubDir  = "apk"
	IconSubDir = "icons"
	TmpSubDir  = "tmp" // 上传中转临时目录，与正式的 apk/ 分开，避免残留混入包名目录
)

// 用户角色常量
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// 访问模式取值常量。
// 与文档保持一致，前后端及数据库存储均使用 login_required。
const (
	AccessModePublic        = "public"
	AccessModeLoginRequired = "login_required"
)

// Setting 键名常量
const (
	SettingAccessMode    = "access_mode"
	SettingSiteName      = "site_name"
	SettingUploadMaxSize = "upload_max_size"
	SettingJWTSecret     = "jwt_secret"
	SettingStorageLayout = "storage_layout" // 存储布局版本，见 database/storage_migrate.go
)

// Setting 默认值常量
const (
	DefaultAccessMode    = AccessModePublic
	DefaultSiteName      = "PocketPlay"
	DefaultUploadMaxSize = "1073741824" // 1 GiB
)
