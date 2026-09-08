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
)

// pkgNameRegex 安卓包名格式：以字母开头的若干段，用 . 分隔，每段允许字母数字下划线。
// 不允许出现路径分隔符、空格、点点等危险字符。
var pkgNameRegex = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z][a-zA-Z0-9_]*)+$`)

// versionSegmentRegex 文件名片段允许的字符集（用于 versionName 等参与拼路径的字段）
var versionSegmentRegex = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// ValidatePackageName 校验安卓包名格式，不合法时返回错误。
// 用于拒绝伪造或被精心构造的 APK 中包含路径穿越字符的 packageName。
func ValidatePackageName(name string) error {
	if name == "" {
		return errors.New("包名为空")
	}
	if len(name) > 255 {
		return errors.New("包名过长")
	}
	if !pkgNameRegex.MatchString(name) {
		return fmt.Errorf("非法包名格式: %q", name)
	}
	return nil
}

// SanitizePathSegment 校验单个路径片段是否安全（不含分隔符、不含 ..、不含控制字符）。
// 用于版本名、文件名等需要参与路径拼接的字符串。
func SanitizePathSegment(name string) (string, error) {
	if name == "" {
		return "", errors.New("路径片段为空")
	}
	if len(name) > 64 {
		return "", errors.New("路径片段过长")
	}
	if strings.Contains(name, "..") {
		return "", fmt.Errorf("非法路径片段（含 ..）: %q", name)
	}
	if !versionSegmentRegex.MatchString(name) {
		return "", fmt.Errorf("非法路径片段（只允许 A-Z a-z 0-9 . _ -）: %q", name)
	}
	return name, nil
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
