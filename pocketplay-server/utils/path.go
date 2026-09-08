// Package utils
//
// path.go 提供文件路径安全工具，用于：
//   - 校验来源不可信的字符串（APK 内的 packageName / versionName）
//   - 生成与解析存储路径（数据库只保存相对 UPLOAD_DIR 的路径）
//   - 检测文件路径是否在指定的安全根目录内，防御目录穿越（path traversal）
package utils

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// pkgSegmentRegex 安卓包名的单段格式：Java 标识符规则——首字符是字母、下划线或 $，
// 其余可以是字母、数字、下划线或 $。不允许路径分隔符、空格等危险字符。
var pkgSegmentRegex = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

// maxVersionNameLen 归一化后允许的版本名最大长度（按字符数计，兼容中文）
const maxVersionNameLen = 64

// ValidatePackageName 校验安卓包名格式，不合法时返回错误。
//
// 存储路径已不再使用包名（见 ApkRelPath），因此这里只做业务校验：
// 要求至少两段、每段符合 Java 标识符规则。相比过去"每段必须以字母开头"，
// 现在允许下划线/$ 开头，避免合法 APK（如 com._foo.bar）被误拒。
func ValidatePackageName(name string) error {
	if name == "" {
		return errors.New("包名为空")
	}
	if len(name) > 255 {
		return errors.New("包名过长")
	}
	segments := strings.Split(name, ".")
	if len(segments) < 2 {
		return fmt.Errorf("非法包名格式（至少两段）: %q", name)
	}
	for _, seg := range segments {
		if !pkgSegmentRegex.MatchString(seg) {
			return fmt.Errorf("非法包名格式: %q", name)
		}
	}
	return nil
}

// NormalizeVersionName 把 APK 内的 versionName 归一化成可安全展示与存储的字符串。
//
// 真实世界的版本名形态很多：`1.0.0 (build 123)`、`v2.1-beta+42`、中文说明等，
// 过去只允许 `A-Za-z0-9._-` 会直接拒收这些合法 APK。由于存储路径已经不再
// 依赖版本名，这里只需去掉控制字符与路径分隔符、压缩空白，而不是拒绝上传。
func NormalizeVersionName(name string) (string, error) {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == '/' || r == '\\':
			// 版本名会出现在下载文件名里，路径分隔符统一替换掉
			b.WriteRune('_')
		case r < 0x20 || r == 0x7F:
			// 控制字符（含换行）丢弃，防止污染日志与响应头
		default:
			b.WriteRune(r)
		}
	}

	normalized := strings.Join(strings.Fields(b.String()), " ")
	if normalized == "" {
		return "", errors.New("版本名为空")
	}
	if utf8.RuneCountInString(normalized) > maxVersionNameLen {
		return "", fmt.Errorf("版本名过长（最多 %d 个字符）", maxVersionNameLen)
	}
	return normalized, nil
}

// =============================================================================
// 存储路径（数据库只保存相对 UPLOAD_DIR 的路径）
// =============================================================================
//
// 路径片段全部来自数据库主键与 versionCode（整数），不含任何 APK 内的可控字符串，
// 因此数据目录可以整体迁移、UPLOAD_DIR 可以随意更改，历史记录依然能定位到文件。
// 统一使用 "/" 作为分隔符，保证同一个数据库在不同操作系统上都能解析。

// ApkRelPath 返回 APK 相对 UPLOAD_DIR 的存储路径：apk/<appID>/<versionCode>.apk
func ApkRelPath(appID uint, versionCode int64) string {
	return path.Join(ApkSubDir, strconv.FormatUint(uint64(appID), 10),
		strconv.FormatInt(versionCode, 10)+".apk")
}

// IconRelPath 返回图标相对 UPLOAD_DIR 的存储路径：icons/<appID>/<versionCode><ext>
func IconRelPath(appID uint, versionCode int64, ext string) string {
	return path.Join(IconSubDir, strconv.FormatUint(uint64(appID), 10),
		strconv.FormatInt(versionCode, 10)+ext)
}

// ResolveStoragePath 把数据库中的相对路径还原为可访问的绝对路径，
// 并强制校验它落在 <uploadDir>/<subDir> 之内，杜绝数据被异常写入后的任意文件读写。
func ResolveStoragePath(uploadDir, subDir, relPath string) (string, error) {
	if relPath == "" {
		return "", errors.New("存储路径为空")
	}
	if filepath.IsAbs(relPath) {
		return "", fmt.Errorf("存储路径必须是相对路径: %q", relPath)
	}
	root := filepath.Join(uploadDir, subDir)
	return EnsureInside(root, filepath.Join(uploadDir, filepath.FromSlash(relPath)))
}

// EnsureInside 检查 target 是否位于 baseDir 之内（递归子目录均算），
// 用于在 c.File / os.Open / os.Remove 等高危操作前防御目录穿越。
//
// 返回 target 的绝对路径（已经过 filepath.Clean 规范化）。
// 若 target 落在 baseDir 之外，则返回错误。
//
// 注意 baseDir 必须是一个真实存在的目录；本函数不会自动创建。
func EnsureInside(baseDir, target string) (string, error) {
	if baseDir == "" || target == "" {
		return "", errors.New("baseDir/target 不能为空")
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", fmt.Errorf("解析 baseDir 失败: %w", err)
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", fmt.Errorf("解析 target 失败: %w", err)
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return "", fmt.Errorf("计算相对路径失败: %w", err)
	}
	// 相对路径以 .. 开头说明 target 在 baseDir 之外
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("路径越界: %s 不在 %s 之内", absTarget, absBase)
	}
	return absTarget, nil
}
