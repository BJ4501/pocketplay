// Package services 提供应用业务逻辑的实现。
// 本文件包含 APK 包解析功能，用于从 Android APK 文件中提取：
//   - 应用包名、版本号、权限等元信息（自研二进制 AXML 解析器）
//   - 应用名称（通过 resources.arsc 资源表解析 label 引用）
//   - 应用图标（通过 resources.arsc 解析图标资源，支持混淆 APK）
//
// 解析流程：
//  1. 从 APK（ZIP 格式）中读取 AndroidManifest.xml（二进制 AXML 格式）
//  2. 自研解析器提取包名、版本、权限等字段
//  3. 读取 resources.arsc 资源表，解析应用名称和图标引用
//  4. 从资源表中查找最佳图标文件，处理 .9.png 等特殊格式
package services

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"pocketplay-server/utils"

	"github.com/avast/apkparser" // 仅用于解析 resources.arsc 资源表
)

// debugAXML 控制调试日志输出。可通过环境变量 DEBUG_APK=true 开启。
// 默认关闭，生产环境不应输出调试信息。
var debugAXML = false

// SetDebugMode 设置 APK 解析调试日志开关（由 main.go 根据 config 调用）
func SetDebugMode(enabled bool) {
	debugAXML = enabled
}

// debugf 输出条件调试日志（仅在 debugAXML=true 时输出），统一走标准 log。
func debugf(format string, args ...interface{}) {
	if debugAXML {
		log.Printf("[APK-ICON] "+format, args...)
	}
}

// debugfAlways 历史上无条件输出到 stdout，绕过了 DEBUG_APK 开关，
// 会让每次上传都往容器日志刷 4-5 行。现改为同样受 DEBUG_APK 控制并走标准 log。
func debugfAlways(format string, args ...interface{}) {
	if debugAXML {
		log.Printf("[APK-ICON] "+format, args...)
	}
}

// ApkInfo 存储从 APK 中解析出的应用信息。
// 包含应用标识、版本、权限和图标等核心字段。
type ApkInfo struct {
	PackageName string   // 应用包名，如 "com.example.app"
	VersionName string   // 版本名称，如 "1.0.0"
	VersionCode int64    // 版本号（整数），如 1
	MinSDK      int      // 最低支持的 Android SDK 版本号
	TargetSDK   int      // 目标 Android SDK 版本号
	AppName     string   // 应用显示名称（label）
	Permissions []string // 声明的权限列表
	IconData    []byte   // 图标 PNG 数据
}

// ParseApk 解析指定路径的 APK 文件，返回 ApkInfo。
// 这是 APK 解析的主入口函数。
//
// 解析步骤：
//  1. 打开 APK（ZIP 格式）
//  2. 读取 AndroidManifest.xml 二进制文件
//  3. 自研解析器提取包名、版本、权限等字段
//  4. 读取 resources.arsc 资源表
//  5. 通过资源表解析应用名称（label 引用）
//  6. 通过资源表解析应用图标
func ParseApk(filePath string) (*ApkInfo, error) {
	debugfAlways("=== ParseApk: %s ===", filepath.Base(filePath))

	// 打开 APK（实际为 ZIP 压缩包）
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open APK: %w", err)
	}
	defer reader.Close()

	info := &ApkInfo{}

	// 第一步：从 ZIP 中读取 AndroidManifest.xml 的原始字节
	var manifestData []byte
	for _, file := range reader.File {
		if file.Name == "AndroidManifest.xml" {
			data, err := readZipFile(file)
			if err != nil {
				return nil, fmt.Errorf("failed to read manifest: %w", err)
			}
			manifestData = data
			break
		}
	}

	if manifestData == nil {
		return nil, fmt.Errorf("AndroidManifest.xml not found in APK")
	}

	// 第二步：使用自研二进制 XML 解析器提取包名、版本、权限等字段
	if err := extractManifestInfo(manifestData, info); err != nil {
		return nil, fmt.Errorf("failed to parse manifest: %w", err)
	}

	// 第三步：读取并解析 resources.arsc 资源表，用于后续的 label 解析
	var resourceTable *apkparser.ResourceTable
	for _, file := range reader.File {
		if file.Name == "resources.arsc" {
			arscData, arscErr := readZipFile(file)
			if arscErr == nil {
				resourceTable, _ = apkparser.ParseResourceTable(bytes.NewReader(arscData))
			}
			break
		}
	}

	// 第四步：通过资源表解析应用名称（label）
	// AndroidManifest.xml 中 <application> 的 android:label 通常是资源引用
	// 如 @string/app_name，需要通过 resources.arsc 解析出真实字符串
	if resourceTable != nil {
		rawLabel, labelResID := extractManifestLabelRef(manifestData)
		if rawLabel != "" {
			// label 直接写在 manifest 中（硬编码字符串）
			info.AppName = rawLabel
			debugfAlways("label resolved directly from manifest: %q", rawLabel)
		} else if labelResID != 0 {
			// label 是资源引用，通过资源表解析
			if label := resolveStringFromArsc(resourceTable, labelResID); label != "" {
				info.AppName = label
				debugfAlways("label resolved via resources.arsc: %q", label)
			}
		}
	}

	// 第五步：提取应用图标
	// 完全自研方案，通过 resources.arsc 解析图标引用，无需外部库回退
	info.IconData = extractIconFromZip(filePath)

	if len(info.IconData) > 0 {
		debugfAlways("=== ParseApk: icon extracted, %d bytes ===", len(info.IconData))
	} else {
		debugfAlways("=== ParseApk: NO icon found ===")
	}

	return info, nil
}

// extractIconFromZip 从 APK 中提取最佳图标文件。
//
// 解析策略（按优先级）：
//
//	阶段 1：解析 resources.arsc 资源表
//	阶段 2：从 manifest 中提取图标的资源 ID
//	阶段 3：通过资源表将资源 ID 解析为实际 ZIP 中的文件路径（类似 Android OS 的方式）
//	阶段 4：回退方案——启发式扫描，按文件名和尺寸匹配
func extractIconFromZip(filePath string) []byte {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		debugf("cannot open APK: %v", err)
		return nil
	}
	defer reader.Close()

	// --- 阶段 1：解析 resources.arsc 资源表 ---
	var arscData []byte
	for _, file := range reader.File {
		if file.Name == "resources.arsc" {
			arscData, err = readZipFile(file)
			if err != nil {
				debugf("cannot read resources.arsc: %v", err)
				break
			}
			debugf("resources.arsc loaded, %d bytes", len(arscData))
			break
		}
	}

	var resourceTable *apkparser.ResourceTable
	if arscData != nil {
		rt, perr := apkparser.ParseResourceTable(bytes.NewReader(arscData))
		if perr != nil {
			debugf("resources.arsc parse FAILED: %v", perr)
		} else {
			resourceTable = rt
			debugf("resources.arsc parsed OK")
		}
	}

	// --- 阶段 2：从 manifest 的 <application> 元素中提取 android:icon 引用 ---
	iconHint := ""
	var iconResID uint32
	if data, err := readManifestFromZip(reader); err == nil {
		iconHint, iconResID = extractManifestIconRef(data)
		debugf("manifest: iconHint=%q iconResID=0x%08X", iconHint, iconResID)
	}

	// --- 阶段 3：通过 resources.arsc 将资源 ID 解析为实际文件 ---
	if resourceTable != nil && iconResID != 0 {
		if data := resolveIconFromArsc(reader, resourceTable, iconResID); data != nil {
			debugf("icon resolved via resources.arsc: %d bytes", len(data))
			return data
		}
		debugf("resources.arsc resolution failed, trying fallback...")
	}

	// --- 阶段 4：回退方案——启发式扫描 ---
	return extractIconFromZipFallback(reader, iconHint)
}

// resolveIconFromArsc 使用 resources.arsc 资源表将图标资源 ID 解析为 APK ZIP 中的实际文件。
//
// 主策略（阶段 A）：通过 GetIconPng() 获取适配度最高的图标条目，
// 再用 GetValue().String() 获取 resources.arsc 中记录的文件路径。
// 这种方式对标准 APK 和文件名被混淆的 APK 均有效，因为 arsc 存储的是真实路径。
//
// 回退策略（阶段 B）：如果阶段 A 失败，通过资源类型 + 键名在 ZIP 中匹配文件。
func resolveIconFromArsc(reader *zip.ReadCloser, rt *apkparser.ResourceTable, resID uint32) []byte {
	// --- 阶段 A：使用 GetIconPng 获取最优图标条目 ---
	// GetIconPng 返回该资源 ID 下最大（通常是最高分辨率）的 PNG 配置
	iconEntry, err := rt.GetIconPng(resID)
	if err != nil {
		debugf("GetIconPng(0x%08X) error: %v", resID, err)
	} else if iconEntry != nil {
		resType := iconEntry.ResourceType
		resKey := iconEntry.Key
		debugf("GetIconPng: 0x%08X → type=%q key=%q", resID, resType, resKey)

		// 尝试从资源值中获取实际文件路径。
		// 对于 drawable/mipmap 资源，GetValue().String() 返回 APK 内的相对路径
		// 如 "res/mipmap-xxxhdpi/ic_launcher.png"——即使 APK 被混淆也能正常工作！
		val := iconEntry.GetValue()
		if val != nil {
			valType := val.Type()
			valStr, strErr := val.String()
			debugf("GetValue: type=0x%02x String=%q err=%v", valType, valStr, strErr)

			if strErr == nil && valStr != "" {
				// 字符串可能是直接文件路径，也可能是 "@mipmap/ic_launcher" 形式的引用
				if !strings.HasPrefix(valStr, "@") {
					// 直接文件路径——尝试从 ZIP 中读取
					debugf("direct path from arsc: %q", valStr)
					if data := readFileByPath(reader, valStr); data != nil {
						debugf("found via direct path: %q (%d bytes)", valStr, len(data))
						return data
					}
					debugf("direct path %q not found in ZIP, trying name matching", valStr)
				}
			}
		}
	}

	// --- 阶段 B：回退——通过资源类型 + 键名匹配文件 ---
	entry, err := rt.GetResourceEntry(resID)
	if err != nil {
		debugf("GetResourceEntry(0x%08X) error: %v", resID, err)
		return nil
	}

	resType := entry.ResourceType // 如 "mipmap"、"drawable"
	resKey := entry.Key           // 如 "ic_launcher"
	debugf("name matching: 0x%08X → type=%q key=%q", resID, resType, resKey)

	if resType == "" || resKey == "" {
		return nil
	}

	return resolveIconByKeyMatch(reader, resType, resKey)
}

// readFileByPath 在 ZIP 中按精确路径查找并读取文件内容。
// 路径会被规范化处理（转换为正斜杠、去除多余符号）。
func readFileByPath(reader *zip.ReadCloser, path string) []byte {
	cleanPath := filepath.ToSlash(filepath.Clean(path))
	for _, file := range reader.File {
		if filepath.ToSlash(filepath.Clean(file.Name)) == cleanPath {
			data, err := readZipFile(file)
			if err != nil {
				debugf("readFileByPath: error reading %q: %v", path, err)
				return nil
			}
			return data
		}
	}
	return nil
}

// resolveIconByKeyMatch 在 APK ZIP 中按资源类型和键名匹配图标文件。
//
// 匹配规则：
//  1. 仅搜索 res/ 目录下的 .png 和 .webp 文件
//  2. 文件名基础部分（去掉扩展名和 .9 后缀）需与 resKey 一致
//  3. 优先选择普通 PNG，其次 .9.png（Nine-Patch）
//  4. 同类文件中选文件体积最大的（通常分辨率最高）
func resolveIconByKeyMatch(reader *zip.ReadCloser, resType, resKey string) []byte {
	// iconMatch 描述一个匹配到的图标候选文件
	type iconMatch struct {
		file   *zip.File
		size   int64 // 解压后大小
		is9png bool  // 是否为 .9.png 格式
	}
	var non9Matches []iconMatch      // 普通 PNG 匹配
	var ninePatchMatches []iconMatch // Nine-Patch 匹配

	for _, file := range reader.File {
		name := file.Name
		// 只在 res/ 目录下搜索
		if !strings.HasPrefix(name, "res/") {
			continue
		}
		// 只处理图片文件
		if !strings.HasSuffix(name, ".png") && !strings.HasSuffix(name, ".webp") {
			continue
		}

		base := filepath.Base(name)
		baseNoExt := strings.TrimSuffix(strings.TrimSuffix(base, ".png"), ".webp")
		baseClean := strings.TrimSuffix(baseNoExt, ".9") // 去掉 .9 后缀
		is9png := strings.HasSuffix(base, ".9.png") || strings.HasSuffix(name, ".9.png")

		// 类型匹配（目录名或前缀包含资源类型）
		isTypeMatch := strings.Contains(name, "/"+resType) || strings.Contains(name, resType+"-")
		// 键名匹配（文件名基础部分与键名一致）
		isKeyMatch := baseNoExt == resKey || baseClean == resKey

		if isKeyMatch {
			m := iconMatch{
				file:   file,
				size:   int64(file.UncompressedSize64),
				is9png: is9png,
			}

			if is9png {
				ninePatchMatches = append(ninePatchMatches, m)
				debugf("  NINE-PATCH: %q (size=%d) typeMatch=%v", name, file.UncompressedSize64, isTypeMatch)
			} else {
				non9Matches = append(non9Matches, m)
				debugf("  match: %q (size=%d) typeMatch=%v", name, file.UncompressedSize64, isTypeMatch)
			}
		}
	}

	// 优先选择普通 PNG 中体积最大的，其次选 Nine-Patch 中最大的
	var best *iconMatch
	if len(non9Matches) > 0 {
		best = &non9Matches[0]
		for i := range non9Matches {
			if non9Matches[i].size > best.size {
				best = &non9Matches[i]
			}
		}
	} else if len(ninePatchMatches) > 0 {
		best = &ninePatchMatches[0]
		for i := range ninePatchMatches {
			if ninePatchMatches[i].size > best.size {
				best = &ninePatchMatches[i]
			}
		}
	}

	if best == nil {
		debugf("no matching files for type=%q key=%q", resType, resKey)
		return nil
	}

	data, err := readZipFile(best.file)
	if err != nil {
		debugf("read error for %q: %v", best.file.Name, err)
		return nil
	}

	// .9.png 需要去除 1 像素边框
	if best.is9png {
		debugf("selected %q (9-patch, %d bytes) — stripping border", best.file.Name, len(data))
		return stripNinePatchBorder(data)
	}

	debugf("selected %q (%d bytes)", best.file.Name, len(data))
	return data
}

// stripNinePatchBorder 去除 Nine-Patch PNG 的 1 像素边框。
//
// Nine-Patch PNG（.9.png）四周有 1 像素的透明边框，包含拉伸标记和填充标记。
// 直接作为普通图片显示时，这些标记会呈现为黑色伪影。
// 本函数裁剪掉四个边缘各 1 像素，返回内层图像。
func stripNinePatchBorder(data []byte) []byte {
	// 解码 PNG
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		debugf("stripNinePatchBorder: decode error: %v, returning original", err)
		return data
	}

	bounds := img.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()

	// 图像太小（2x2 以下），无法裁剪
	if w <= 2 || h <= 2 {
		debugf("stripNinePatchBorder: image too small (%dx%d), returning original", w, h)
		return data
	}

	// 裁剪：四个边缘各去除 1 像素
	croppedBounds := bounds
	croppedBounds.Min.X += 1
	croppedBounds.Min.Y += 1
	croppedBounds.Max.X -= 1
	croppedBounds.Max.Y -= 1

	// 使用 SubImage 创建裁剪区域并重新编码为 PNG
	newImg, ok := img.(interface {
		SubImage(r image.Rectangle) image.Image
	})
	if ok {
		cropped := newImg.SubImage(croppedBounds)
		var buf bytes.Buffer
		if perr := png.Encode(&buf, cropped); perr == nil {
			debugf("stripNinePatchBorder: cropped %dx%d → %dx%d, %d bytes",
				w, h, croppedBounds.Dx(), croppedBounds.Dy(), buf.Len())
			return buf.Bytes()
		}
	}

	debugf("stripNinePatchBorder: SubImage not supported, returning original")
	return data
}

// extractIconFromZipFallback 是 resources.arsc 解析失败时的启发式回退方案。
//
// 从 APK ZIP 中扫描所有 res/ 下的图片文件，按以下优先级选择：
//
//	阶段 1：已知图标名称（ic_launcher 或 manifest 提示的名称）— 直接匹配
//	阶段 2：标准 Android 启动图标尺寸（48/72/96/144/192/256/512），选最大
//	阶段 3：任意正方形图片，选最大
//	阶段 4：最后手段——选体积最大的文件
func extractIconFromZipFallback(reader *zip.ReadCloser, iconHint string) []byte {
	debugf("fallback: scanning ZIP, hint=%q", iconHint)

	// Android 标准启动图标尺寸（像素）
	standardSizes := map[int]bool{
		48: true, 72: true, 96: true, 144: true, 192: true, 256: true, 512: true,
	}

	// iconCandidate 描述一个图标候选文件
	type iconCandidate struct {
		name       string
		file       *zip.File
		width      int
		height     int
		fileSize   int64
		isIcon     bool // 名称匹配到已知图标（ic_launcher 或 hint）
		isStandard bool // 尺寸是标准图标尺寸
	}
	var candidates []iconCandidate

	// 扫描 res/ 下的所有 PNG/WebP 文件
	for _, file := range reader.File {
		name := file.Name
		if !strings.HasPrefix(name, "res/") {
			continue
		}
		if !strings.HasSuffix(name, ".png") && !strings.HasSuffix(name, ".webp") {
			continue
		}
		// 跳过 .9.png（Nine-Patch 已在前置策略中处理）
		if strings.HasSuffix(name, ".9.png") {
			continue
		}

		isLauncher := strings.Contains(name, "ic_launcher")
		isFromHint := iconHint != "" && strings.Contains(name, iconHint)

		// 读取文件数据并获取图像尺寸
		rawData, rerr := readZipFile(file)
		if rerr != nil {
			continue
		}

		w, h := getImageDimensions(rawData, name)
		if w <= 0 || h <= 0 {
			continue
		}

		isStdSize := standardSizes[w] && w == h

		debugf("fallback: %q %dx%d (bytes=%d) square=%v launcher=%v stdSize=%v",
			name, w, h, file.UncompressedSize64, w == h, isLauncher, isStdSize)

		candidates = append(candidates, iconCandidate{
			name:       name,
			file:       file,
			width:      w,
			height:     h,
			fileSize:   int64(file.UncompressedSize64),
			isIcon:     isLauncher || isFromHint,
			isStandard: isStdSize,
		})
	}

	if len(candidates) == 0 {
		debugf("fallback: no icon candidates found")
		return nil
	}

	// 阶段 1：已知图标名称（ic_launcher / manifest 提示词）
	for _, c := range candidates {
		if c.isIcon {
			debugf("fallback: known icon %q (%dx%d)", c.name, c.width, c.height)
			data, _ := readZipFile(c.file)
			return data
		}
	}

	// 阶段 2：标准图标尺寸中选最大的（大概率是启动图标）
	bestStd := -1
	bestStdSize := 0
	for i, c := range candidates {
		if c.isStandard && c.width == c.height && c.width > bestStdSize {
			bestStdSize = c.width
			bestStd = i
		}
	}
	if bestStd >= 0 {
		c := candidates[bestStd]
		debugf("fallback: standard icon size %q (%dx%d, %d bytes)", c.name, c.width, c.height, c.fileSize)
		data, _ := readZipFile(c.file)
		return data
	}

	// 阶段 3：任意正方形图片中选最大的
	bestSquare := -1
	bestSquareSize := 0
	for i, c := range candidates {
		if c.width == c.height && c.width > bestSquareSize {
			bestSquareSize = c.width
			bestSquare = i
		}
	}
	if bestSquare >= 0 {
		c := candidates[bestSquare]
		debugf("fallback: largest square %q (%dx%d, %d bytes)", c.name, c.width, c.height, c.fileSize)
		data, _ := readZipFile(c.file)
		return data
	}

	// 阶段 4：最后手段——选体积最大的文件
	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.fileSize > best.fileSize {
			best = c
		}
	}

	debugf("fallback: largest file %q (%dx%d, %d bytes)", best.name, best.width, best.height, best.fileSize)
	data, _ := readZipFile(best.file)
	return data
}

// readManifestFromZip 从已打开的 ZIP 中读取 AndroidManifest.xml。
func readManifestFromZip(reader *zip.ReadCloser) ([]byte, error) {
	for _, file := range reader.File {
		if file.Name == "AndroidManifest.xml" {
			return readZipFile(file)
		}
	}
	return nil, fmt.Errorf("AndroidManifest.xml not found")
}

// extractManifestIconRef 从 AndroidManifest.xml 的 <application> 元素中提取 android:icon 值。
//
// 返回值说明：
//   - hint: 图标资源名称部分，如 "@mipmap/ic_launcher" 中的 "ic_launcher"，或空
//   - resID: 图标的资源 ID（如 0x7F0D0001），或 0 表示不是资源引用
//
// 解析逻辑：
//  1. 先检查 rawValue（属性原始字符串值），如 "@mipmap/ic_launcher"
//  2. 再检查 typedValue 的字符串类型
//  3. 再检查 typedValue 的引用类型（Resource ID）
//  4. 最后检查 intHex 类型（某些 APK 的资源 ID 以此形式存储）
func extractManifestIconRef(data []byte) (hint string, resID uint32) {
	axml, err := parseAXML(data)
	if err != nil {
		debugf("extractManifestIconRef: parse error: %v", err)
		return "", 0
	}

	// 遍历 XML 查找 <application> 元素的 icon 属性
	pos := 0
	for pos+8 <= len(data) {
		chunkType := readU32(data, pos)
		chunkSize := int(readU32(data, pos+4))

		if chunkSize == 0 || pos+chunkSize > len(data) {
			break
		}

		// 跳过文档包装 chunk (0x00080003)
		if chunkType == resXMLType && pos == 0 {
			pos = 8
			continue
		}

		if chunkType == resXMLStartElement {
			elemNameIdx := int(readU32(data, pos+20))
			var elemName string
			if elemNameIdx >= 0 && elemNameIdx < len(axml.strings) {
				elemName = axml.strings[elemNameIdx]
			}

			if elemName == "application" {
				attrStartOff := int(readU16LE(data, pos+24))
				attrSize := int(readU16LE(data, pos+26))
				attrCount := int(readU16LE(data, pos+28))
				attrBase := pos + 16 + attrStartOff

				for i := 0; i < attrCount; i++ {
					attrPos := attrBase + i*attrSize
					if attrPos+20 > pos+chunkSize {
						break
					}
					attrNameIdx := int(readU32(data, attrPos+4))
					rawValue := readU32(data, attrPos+8)
					dataType := data[attrPos+15]
					valueData := readU32(data, attrPos+16)

					var attName string
					if attrNameIdx >= 0 && attrNameIdx < len(axml.strings) {
						attName = axml.strings[attrNameIdx]
					}

					if attName == "icon" {
						// 优先尝试 rawValue（如 "@mipmap/ic_launcher" 的原始字符串表示）
						if rawValue != nilResStringPoolRef && int(rawValue) < len(axml.strings) {
							ref := axml.strings[rawValue]
							debugf("extractManifestIconRef: found icon=%q (rawValue)", ref)
							if idx := strings.LastIndex(ref, "/"); idx >= 0 {
								return ref[idx+1:], 0
							}
							return ref, 0
						}
						// 尝试 typedValue 的字符串类型
						if dataType == typeString && int(valueData) < len(axml.strings) {
							ref := axml.strings[valueData]
							debugf("extractManifestIconRef: found icon=%q (typed string)", ref)
							if idx := strings.LastIndex(ref, "/"); idx >= 0 {
								return ref[idx+1:], 0
							}
							return ref, 0
						}
						// 引用类型——返回资源 ID（如 0x7F0D0001）
						if dataType == typeReference {
							debugf("extractManifestIconRef: found icon resource ID 0x%08X (reference)", valueData)
							return "", valueData
						}
						// intHex 类型——某些 APK 以此形式存储资源 ID
						if dataType == typeIntHex && valueData != 0 {
							debugf("extractManifestIconRef: found icon resource ID 0x%08X (intHex)", valueData)
							return "", valueData
						}
						debugf("extractManifestIconRef: icon attr dataType=0x%02x valueData=0x%08x rawValue=0x%08x - no hint, no resID",
							dataType, valueData, rawValue)
						return "", 0
					}
				}
			}
		}

		pos += chunkSize
		if pos%4 != 0 {
			pos += 4 - pos%4
		}
	}

	debugf("extractManifestIconRef: no icon found on application element")
	return "", 0
}

// extractManifestLabelRef 从 AndroidManifest.xml 的 <application> 元素中提取 android:label 值。
//
// 返回值说明：
//   - rawLabel: 直接写在 manifest 中的应用名称（非资源引用），如 "My App"，或空
//   - resID:    label 的资源引用 ID（如 @string/app_name 对应的 0x7F0D0001），或 0
//
// 解析逻辑：
//  1. 先检查 typedValue 的引用类型（如 @string/app_name 对应的 Resource ID）
//  2. 再检查 rawValue——如果是纯字符串（不以 "@" 开头），直接作为应用名
//  3. 最后检查 typedValue 的直接字符串类型
func extractManifestLabelRef(data []byte) (rawLabel string, resID uint32) {
	axml, err := parseAXML(data)
	if err != nil {
		debugf("extractManifestLabelRef: parse error: %v", err)
		return "", 0
	}

	pos := 0
	for pos+8 <= len(data) {
		chunkType := readU32(data, pos)
		chunkSize := int(readU32(data, pos+4))

		if chunkSize == 0 || pos+chunkSize > len(data) {
			break
		}

		if chunkType == resXMLType && pos == 0 {
			pos = 8
			continue
		}

		if chunkType == resXMLStartElement {
			elemNameIdx := int(readU32(data, pos+20))
			var elemName string
			if elemNameIdx >= 0 && elemNameIdx < len(axml.strings) {
				elemName = axml.strings[elemNameIdx]
			}

			if elemName == "application" {
				attrStartOff := int(readU16LE(data, pos+24))
				attrSize := int(readU16LE(data, pos+26))
				attrCount := int(readU16LE(data, pos+28))
				attrBase := pos + 16 + attrStartOff

				for i := 0; i < attrCount; i++ {
					attrPos := attrBase + i*attrSize
					if attrPos+20 > pos+chunkSize {
						break
					}
					attrNameIdx := int(readU32(data, attrPos+4))
					rawValue := readU32(data, attrPos+8)
					dataType := data[attrPos+15]
					valueData := readU32(data, attrPos+16)

					var attName string
					if attrNameIdx >= 0 && attrNameIdx < len(axml.strings) {
						attName = axml.strings[attrNameIdx]
					}

					if attName == "label" {
						// 优先检查引用类型（如 @string/app_name 对应的资源 ID）
						if dataType == typeReference || dataType == typeIntHex {
							if valueData != 0 {
								debugf("extractManifestLabelRef: found label resource ID 0x%08X (dataType=0x%02x)", valueData, dataType)
								return "", valueData
							}
						}

						// 检查 rawValue——如果是纯字符串（不以 "@" 开头），直接作为应用名
						if rawValue != nilResStringPoolRef && int(rawValue) < len(axml.strings) {
							label := axml.strings[rawValue]
							if !strings.HasPrefix(label, "@") {
								debugf("extractManifestLabelRef: found label=%q (rawValue)", label)
								return label, 0
							}
							debugf("extractManifestLabelRef: rawValue is reference %q, falling through to typedValue", label)
						}

						// 检查 typedValue 的直接字符串类型
						if dataType == typeString {
							if int(valueData) < len(axml.strings) {
								label := axml.strings[valueData]
								debugf("extractManifestLabelRef: found label=%q (typed string)", label)
								return label, 0
							}
						}

						debugf("extractManifestLabelRef: label attr dataType=0x%02x valueData=0x%08x rawValue=0x%08x", dataType, valueData, rawValue)
						return "", 0
					}
				}
			}
		}

		pos += chunkSize
		if pos%4 != 0 {
			pos += 4 - pos%4
		}
	}

	debugf("extractManifestLabelRef: no label found on application element")
	return "", 0
}

// resolveStringFromArsc 使用 resources.arsc 资源表将字符串资源 ID
// （如 @string/app_name 对应的 0x7F0D0001）解析为实际字符串值。
//
// 支持嵌套引用递归解析：如果资源值本身又是一个引用（如 "@<hex>"），
// 则通过 RawData() 获取下一级资源 ID 并递归解析。
func resolveStringFromArsc(rt *apkparser.ResourceTable, resID uint32) string {
	entry, err := rt.GetResourceEntry(resID)
	if err != nil {
		debugf("resolveStringFromArsc: GetResourceEntry(0x%08X) error: %v", resID, err)
		return ""
	}
	val := entry.GetValue()
	if val == nil {
		debugf("resolveStringFromArsc: no value for 0x%08X", resID)
		return ""
	}
	s, err := val.String()
	if err != nil {
		debugf("resolveStringFromArsc: String() error for 0x%08X: %v", resID, err)
		return ""
	}
	// 如果 String() 返回的是引用格式（如 "@7f0d0001"），需要跟随嵌套引用
	if strings.HasPrefix(s, "@") {
		rawID := val.RawData() // 获取下一级资源 ID
		if rawID != 0 {
			debugf("resolveStringFromArsc: following nested reference 0x%08X -> 0x%08X", resID, rawID)
			return resolveStringFromArsc(rt, rawID)
		}
		return ""
	}
	return s
}

const typeReference = 0x01

// =============================================================================
// 工具函数：图像尺寸读取、ZIP 文件读取
// =============================================================================

// getImageDimensions 从 PNG 或 WebP 原始字节中读取图像宽高，不解码完整图像。
// 返回 (width, height)，解析失败返回 (0, 0)。
func getImageDimensions(data []byte, filename string) (int, int) {
	if len(data) < 24 {
		return 0, 0
	}

	// PNG 格式：前 8 字节为签名，之后是 IHDR 块
	//   [0:8]   = PNG 签名
	//   [8:12]  = IHDR 块长度（固定为 13）
	//   [12:16] = "IHDR"
	//   [16:20] = 宽度（大端序）
	//   [20:24] = 高度（大端序）
	if strings.HasSuffix(filename, ".png") && len(data) >= 24 {
		w := int(uint32(data[16])<<24 | uint32(data[17])<<16 | uint32(data[18])<<8 | uint32(data[19]))
		h := int(uint32(data[20])<<24 | uint32(data[21])<<16 | uint32(data[22])<<8 | uint32(data[23]))
		return w, h
	}

	// WebP 格式：头部为 "RIFF" + 大小 + "WEBP"，后续块类型决定编码方式
	if strings.HasSuffix(filename, ".webp") && len(data) >= 30 {
		if string(data[12:16]) == "VP8 " && len(data) >= 30 {
			// 有损 WebP（VP8）：宽高在字节 26-29
			w := int(data[26]) | (int(data[27])&0x3F)<<8
			h := int(data[28]) | (int(data[29])&0x3F)<<8
			return w, h
		}
		if string(data[12:16]) == "VP8X" && len(data) >= 30 {
			// 扩展 WebP（VP8X）：width-1（24 位 LE）在字节 24-26，height-1 在 27-29
			w := int(data[24]) | int(data[25])<<8 | int(data[26])<<16 + 1
			h := int(data[27]) | int(data[28])<<8 | int(data[29])<<16 + 1
			return w, h
		}
		if string(data[12:16]) == "VP8L" && len(data) >= 25 {
			// 无损 WebP（VP8L）：1 字节签名 + 28 位宽高编码
			//   byte[21]: bits 0-7  of width+height
			//   byte[22]: bits 8-15
			//   byte[23]: bits 16-23
			//   byte[24]: bits 24-27
			bits := uint32(data[21]) | uint32(data[22])<<8 | uint32(data[23])<<16 | uint32(data[24])<<24
			w := int(bits&0x3FFF) + 1
			h := int((bits>>14)&0x3FFF) + 1
			return w, h
		}
	}

	return 0, 0
}

// maxZipEntrySize 限制单个 ZIP 条目解压后的最大读取字节数（64 MiB），
// 防御 zip bomb：恶意 APK 可放一个压缩率极高的 AndroidManifest.xml / resources.arsc，
// 解压后达数 GB 直接 OOM。AndroidManifest 与资源表远小于此上限。
const maxZipEntrySize = 64 << 20

// readZipFile 读取 ZIP 中单个文件的全部内容（带解压后大小上限）。
func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	// 多读 1 字节用于判断是否超限
	data, err := io.ReadAll(io.LimitReader(rc, maxZipEntrySize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxZipEntrySize {
		return nil, fmt.Errorf("zip entry %q exceeds size limit (%d bytes)", f.Name, maxZipEntrySize)
	}
	return data, nil
}

// =============================================================================
// Manifest 信息提取（自研二进制 AXML 解析器）
// =============================================================================

// extractManifestInfo 从二进制 AndroidManifest.xml 中提取 APK 核心元信息。
// 包括：包名、版本号/版本名、SDK 版本、权限列表。
func extractManifestInfo(data []byte, info *ApkInfo) error {
	info.PackageName = extractPackageName(data)
	info.VersionCode = extractVersionCode(data)
	info.VersionName = extractVersionName(data)
	info.MinSDK = extractMinSDK(data)
	info.TargetSDK = extractTargetSDK(data)
	info.Permissions = extractPermissions(data)

	if info.PackageName == "" {
		return fmt.Errorf("could not extract package name")
	}

	return nil
}

// =============================================================================
// 二进制 AXML 解析底层：chunk 类型、字符串池、元素属性
//
// AXML（Android Binary XML）由多个 chunk 组成，每个 chunk 有类型标识和大小头。
//
// 常见 chunk 类型：
//
//	0x00080003 - RES_XML_TYPE：文档包装 chunk
//	0x00080180 - RES_XML_RESOURCE_MAP：资源 ID 映射
//	0x001C0001 - RES_STRING_POOL_TYPE：字符串池
//	0x00100100 - RES_XML_START_NAMESPACE：命名空间开始
//	0x00100101 - RES_XML_END_NAMESPACE：命名空间结束
//	0x00100102 - RES_XML_START_ELEMENT：元素开始
//	0x00100103 - RES_XML_END_ELEMENT：元素结束
//	0x00100104 - RES_XML_CDATA：文本节点
//
// =============================================================================
const (
	resXMLType         = 0x00080003 // 文档包装 chunk
	resStringPoolType  = 0x001C0001 // 字符串池 chunk
	resXMLStartElement = 0x00100102 // XML 元素开始 chunk

	// TypedValue 数据类型常量（参照 Android ResourceTypes.h）
	typeNull    = 0x00 // null
	typeString  = 0x03 // 字符串
	typeIntDec  = 0x10 // 十进制整数
	typeIntHex  = 0x11 // 十六进制整数
	typeIntBool = 0x12 // 布尔值

	// nilResStringPoolRef 是字符串池中 "无原始字符串值" 的哨兵值
	nilResStringPoolRef = 0xFFFFFFFF
)

// parsedAXML 存储解析后的 AXML 关键数据。
type parsedAXML struct {
	strings    []string // 字符串池中的所有字符串
	poolOffset int      // 字符串池在整个数据中的偏移量
}

// readU32 从字节切片中以小端序读取 uint32 值。
func readU32(data []byte, offset int) uint32 {
	if offset+4 > len(data) {
		return 0
	}
	return uint32(data[offset]) |
		uint32(data[offset+1])<<8 |
		uint32(data[offset+2])<<16 |
		uint32(data[offset+3])<<24
}

// readU16LE 从字节切片中以小端序读取 uint16 值。
func readU16LE(data []byte, offset int) uint16 {
	if offset+2 > len(data) {
		return 0
	}
	return uint16(data[offset]) | uint16(data[offset+1])<<8
}

// parseAXML 解析二进制 AXML 数据，提取字符串池。
// 字符串池是 AXML 的核心——XML 中所有元素名、属性名、属性值都通过索引引用池中的字符串。
func parseAXML(data []byte) (*parsedAXML, error) {
	if len(data) < 8 {
		return nil, fmt.Errorf("AXML data too short")
	}

	result := &parsedAXML{}

	// 查找字符串池 chunk——可能位于文档包装 chunk 内部的偏移 8 处
	pos := 0
	for pos+8 <= len(data) {
		chunkType := readU32(data, pos)
		chunkSize := int(readU32(data, pos+4))

		if chunkSize == 0 || pos+chunkSize > len(data) {
			break
		}

		// 位置 0 的 RES_XML_TYPE 是文档包装 chunk，跳过其头部进入内部
		if chunkType == resXMLType && pos == 0 {
			pos = 8
			continue
		}

		// 找到字符串池 chunk
		if chunkType == resStringPoolType {
			poolStrs, err := parseStringPool(data[pos : pos+chunkSize])
			if err != nil {
				return nil, fmt.Errorf("failed to parse string pool: %w", err)
			}
			result.strings = poolStrs
			result.poolOffset = pos
			break
		}

		pos += chunkSize
		// chunk 必须 4 字节对齐
		if pos%4 != 0 {
			pos += 4 - pos%4
		}
	}

	if len(result.strings) == 0 {
		return nil, fmt.Errorf("no string pool found in AXML")
	}

	return result, nil
}

// parseStringPool 解析字符串池 chunk。
//
// 字符串池 chunk 布局（chunk header 之后）：
//
//	+8:  stringCount  (uint32) — 字符串数量
//	+12: styleCount   (uint32) — 样式数量
//	+16: flags        (uint32) — bit 8=1 表示 UTF-8 编码，否则 UTF-16LE
//	+20: stringsStart (uint32) — 字符串数据区相对于 chunk 起始的偏移
//	+24: stylesStart  (uint32) — 样式数据区相对于 chunk 起始的偏移
//	之后是 stringCount 个 uint32 偏移数组
//	再之后是实际的字符串数据
func parseStringPool(data []byte) ([]string, error) {
	if len(data) < 28 {
		return nil, fmt.Errorf("string pool chunk too short")
	}

	chunkSize := int(readU32(data, 4))
	if chunkSize > len(data) {
		chunkSize = len(data)
	}

	pos := 8
	stringCount := readU32(data, pos) // 字符串数量
	pos += 4
	styleCount := readU32(data, pos) // 样式数量
	pos += 4
	flags := readU32(data, pos) // 编码标志
	pos += 4
	stringsStart := readU32(data, pos) // 字符串数据起始偏移
	pos += 4
	stylesStart := readU32(data, pos) // 样式数据起始偏移
	_ = stylesStart
	pos += 4

	// bit 8 为 1 表示 UTF-8 编码，否则为 UTF-16LE
	isUTF8 := (flags & (1 << 8)) != 0

	// 读取字符串偏移数组（每个 uint32 指向一个字符串在数据区的位置）
	offsets := make([]uint32, stringCount)
	for i := uint32(0); i < stringCount; i++ {
		if pos+4 > len(data) {
			break
		}
		offsets[i] = readU32(data, pos)
		pos += 4
	}

	// 跳过样式偏移（如存在）
	if styleCount > 0 {
		pos += int(styleCount) * 4
	}

	// 读取每个字符串——偏移量相对于 stringsStart
	base := int(stringsStart)
	strList := make([]string, stringCount)
	for i := uint32(0); i < stringCount; i++ {
		strOffset := base + int(offsets[i])
		if strOffset < 0 || strOffset >= len(data) {
			continue
		}

		if isUTF8 {
			// UTF-8 编码字符串：前缀为 1 或 2 字节长度
			if strOffset >= len(data) {
				continue
			}
			b0 := data[strOffset]
			var strStart int
			var byteLen int
			if b0&0x80 == 0 {
				// 单字节长度（高位为 0，字节数 <= 127）
				byteLen = int(b0)
				strStart = strOffset + 1
			} else {
				// 双字节长度（高位为 1，紧接着一个字节组成 15 位长度）
				if strOffset+1 >= len(data) {
					continue
				}
				b1 := data[strOffset+1]
				byteLen = int(b0&0x7F)<<8 | int(b1)
				strStart = strOffset + 2
			}

			if byteLen == 0 {
				strList[i] = ""
				continue
			}
			strEnd := strStart + byteLen
			if strEnd > len(data) {
				strEnd = len(data)
			}
			s := string(data[strStart:strEnd])
			s = strings.TrimRight(s, "\x00") // 去除尾部 null 字符
			strList[i] = s
		} else {
			// UTF-16LE 编码字符串
			if strOffset+2 > len(data) {
				continue
			}
			charCount := int(readU16LE(data, strOffset)) // 字符数（非字节数）
			strStart := strOffset + 2
			byteCount := charCount * 2 // 每个字符 2 字节
			strEnd := strStart + byteCount
			if strEnd > len(data) {
				strEnd = len(data)
			}
			s := decodeUTF16LE(data[strStart:strEnd])
			strList[i] = s
		}
	}

	return strList, nil
}

// extractManifestAttribute 遍历 AXML 中的所有 XML 元素，查找指定属性名的值。
//
// ResXMLTreeElement（StartElement）chunk 布局（8 字节 ResChunkHeader 之后）：
//
//	ResXMLTreeNode (8 字节):
//	  +8:  lineNum (uint32)    行号
//	  +12: comment (uint32)    注释索引
//	ResXMLTreeAttrExt (20 字节):
//	  +16: ns (uint32)         命名空间索引
//	  +20: name (uint32)       元素名索引
//	  +24: attrStart (uint16)  属性数组起始偏移（相对于 +16）
//	  +26: attrSize (uint16)   每个属性的大小（通常 20 字节）
//	  +28: attrCount (uint16)  属性数量
//	  +30: idAttr (uint16)     id 属性索引
//	  +32: classAttr (uint16)  class 属性索引
//	  +34: styleAttr (uint16)  style 属性索引
//	属性数组起始位置: pos + 16 + attrStart（通常是 pos+36）
//
// 每个 ResXMLTreeAttribute (20 字节):
//
//	+0:  ns (uint32)              命名空间索引
//	+4:  name (uint32)            属性名索引
//	+8:  rawValue (uint32)        原始字符串值索引（~0 表示无）
//	+12: typedValue.Size (uint16) 固定为 8
//	+14: typedValue.Reserved0 (uint8) 固定为 0
//	+15: typedValue.DataType (uint8)  — 0x03=字符串, 0x10=十进制, 0x11=十六进制, 0x12=布尔
//	+16: typedValue.Data (uint32)    类型化数据值
func extractManifestAttribute(axml *parsedAXML, data []byte, attrName string) string {
	pos := 0
	for pos+8 <= len(data) {
		chunkType := readU32(data, pos)
		chunkSize := int(readU32(data, pos+4))

		if chunkSize == 0 || pos+chunkSize > len(data) {
			break
		}

		// 跳过位置 0 的文档包装 chunk
		if chunkType == resXMLType && pos == 0 {
			pos = 8
			continue
		}

		if chunkType == resXMLStartElement {
			attrStartOff := int(readU16LE(data, pos+24))
			attrSize := int(readU16LE(data, pos+26))
			attrCount := int(readU16LE(data, pos+28))

			// 属性数组在 chunk 内的绝对起始位置
			attrBase := pos + 16 + attrStartOff

			for i := 0; i < attrCount; i++ {
				attrPos := attrBase + i*attrSize
				if attrPos+20 > pos+chunkSize {
					break
				}

				attrNameIdx := int(readU32(data, attrPos+4))
				rawValue := readU32(data, attrPos+8)
				dataType := data[attrPos+15]
				valueData := readU32(data, attrPos+16)

				var attName string
				if attrNameIdx >= 0 && attrNameIdx < len(axml.strings) {
					attName = axml.strings[attrNameIdx]
				}

				if attName == attrName {
					// 优先使用 rawValue（属性的原始字符串表示）
					if rawValue != nilResStringPoolRef && int(rawValue) < len(axml.strings) {
						return axml.strings[rawValue]
					}

					// 否则根据 typedValue 的类型解释值
					switch dataType {
					case typeString:
						if int(valueData) < len(axml.strings) {
							return axml.strings[valueData]
						}
					case typeIntDec, typeIntHex:
						return fmt.Sprintf("%d", int32(valueData))
					case typeIntBool:
						if valueData != 0 {
							return "true"
						}
						return "false"
					default:
						// 回退：尝试将 valueData 作为字符串池索引
						if int(valueData) < len(axml.strings) {
							return axml.strings[valueData]
						}
						return fmt.Sprintf("%d", int32(valueData))
					}
				}
			}
		}

		pos += chunkSize
		if pos%4 != 0 {
			pos += 4 - pos%4
		}
	}

	return ""
}

// decodeUTF16LE 将 UTF-16LE 编码的字节切片解码为 Go 字符串。
// 遇到 null 字符（\x00\x00）时停止。
func decodeUTF16LE(data []byte) string {
	if len(data) < 2 {
		return ""
	}
	runes := make([]rune, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		r := rune(readU16LE(data, i))
		if r == 0 {
			break
		}
		runes = append(runes, r)
	}
	return string(runes)
}

// =============================================================================
// 具体字段提取函数
// =============================================================================

// extractPackageName 提取应用包名。
// 优先从 manifest 的 package 属性获取，失败时从字符串池启发式匹配。
func extractPackageName(data []byte) string {
	axml, err := parseAXML(data)
	if err != nil {
		return ""
	}
	// 主策略：从 manifest 元素的 package 属性获取
	if pkg := extractManifestAttribute(axml, data, "package"); pkg != "" {
		return pkg
	}
	// 回退策略：扫描字符串池，匹配包名格式（如 com.example.app）
	// 要求：包含 "."、长度 > 5、不以 "android." 开头、至少 3 段、每段由字母数字组成
	for _, s := range axml.strings {
		if strings.Contains(s, ".") && len(s) > 5 && !strings.HasPrefix(s, "android.") {
			parts := strings.Split(s, ".")
			if len(parts) < 3 {
				continue
			}
			valid := true
			for _, p := range parts {
				if len(p) == 0 || !isAlphaNumeric(p) {
					valid = false
					break
				}
				if isAllDigits(p) { // 纯数字段不合法
					valid = false
					break
				}
			}
			if valid {
				return s
			}
		}
	}
	return ""
}

// isAllDigits 判断字符串是否全为数字。
func isAllDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// isAlphaNumeric 判断字符串是否仅由字母、数字和下划线组成。
func isAlphaNumeric(s string) bool {
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}

// extractVersionCode 提取版本号（整数）。解析失败返回 0（零值），
// 不再伪造默认值——由 handler 层拒绝 versionCode==0 的上传，避免解析失败的包以假值入库。
func extractVersionCode(data []byte) int64 {
	axml, _ := parseAXML(data)
	if axml == nil {
		return 0
	}
	if vc := extractManifestAttribute(axml, data, "versionCode"); vc != "" {
		if v, err := strconv.ParseInt(vc, 10, 64); err == nil {
			return v
		}
	}
	return 0
}

// extractVersionName 提取版本名称（字符串）。解析失败返回空字符串（零值），不再伪造 "1.0"。
func extractVersionName(data []byte) string {
	axml, _ := parseAXML(data)
	if axml == nil {
		return ""
	}
	if vn := extractManifestAttribute(axml, data, "versionName"); vn != "" {
		return vn
	}
	return ""
}

// extractMinSDK 提取最低 SDK 版本号。解析失败返回 0（零值），不再伪造 21。
func extractMinSDK(data []byte) int {
	axml, _ := parseAXML(data)
	if axml == nil {
		return 0
	}
	if ms := extractManifestAttribute(axml, data, "minSdkVersion"); ms != "" {
		if v, err := strconv.Atoi(ms); err == nil {
			return v
		}
	}
	return 0
}

// extractTargetSDK 提取目标 SDK 版本号。解析失败返回 0（零值），不再伪造 33。
func extractTargetSDK(data []byte) int {
	axml, _ := parseAXML(data)
	if axml == nil {
		return 0
	}
	if ts := extractManifestAttribute(axml, data, "targetSdkVersion"); ts != "" {
		if v, err := strconv.Atoi(ts); err == nil {
			return v
		}
	}
	return 0
}

// extractPermissions 从字符串池中提取所有 android.permission.* 权限声明。
// 返回去掉 "android.permission." 前缀的权限名称列表。
func extractPermissions(data []byte) []string {
	axml, _ := parseAXML(data)
	if axml == nil {
		return nil
	}
	perms := []string{}
	for _, s := range axml.strings {
		if strings.HasPrefix(s, "android.permission.") {
			perm := strings.TrimPrefix(s, "android.permission.")
			perms = append(perms, perm)
		}
	}
	return perms
}

// =============================================================================
// 图标持久化
// =============================================================================

// SaveIcon 将提取的图标 PNG 数据保存到磁盘。
//
// 文件路径格式：<uploadDir>/icons/<packageName>/<versionName>.png
// 返回值为图标文件的完整绝对路径（供 ServeIcon/DB 存储使用）。
func SaveIcon(uploadDir string, packageName string, versionName string, iconData []byte) (string, error) {
	if len(iconData) == 0 {
		return "", nil
	}

	iconDir := filepath.Join(uploadDir, utils.IconSubDir, packageName)
	if err := os.MkdirAll(iconDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create icon directory: %w", err)
	}

	// 按实际图片格式决定扩展名（阶段 B/回退可能是 webp），
	// 让下载/图标接口的 c.File 能返回正确的 Content-Type。
	iconPath := filepath.Join(iconDir, versionName+detectImageExt(iconData))
	if err := os.WriteFile(iconPath, iconData, 0644); err != nil {
		return "", fmt.Errorf("failed to write icon: %w", err)
	}

	// 返回完整绝对路径，不再硬编码相对路径
	return iconPath, nil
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
