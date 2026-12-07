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
	"path/filepath"
	"strings"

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
	debugf("=== ParseApk: %s ===", filepath.Base(filePath))

	// 打开 APK（实际为 ZIP 压缩包）。整个解析流程只打开一次 ZIP、
	// 只解析一次 AXML、只解析一次 resources.arsc。
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open APK: %w", err)
	}
	defer reader.Close()

	// 第一步：从 ZIP 中读取 AndroidManifest.xml 的原始字节
	manifestData, err := readManifestFromZip(&reader.Reader)
	if err != nil {
		return nil, err
	}

	// 第二步：解析成元素树，后续所有字段都从这一份结果里取
	doc, err := parseAXMLDoc(manifestData)
	if err != nil {
		return nil, fmt.Errorf("failed to parse manifest: %w", err)
	}

	info := &ApkInfo{}
	if err := fillManifestInfo(doc, info); err != nil {
		return nil, err
	}

	// 第三步：读取并解析 resources.arsc 资源表，用于 label 与图标解析
	var resourceTable *apkparser.ResourceTable
	for _, file := range reader.File {
		if file.Name == "resources.arsc" {
			arscData, arscErr := readZipFile(file)
			if arscErr != nil {
				debugf("cannot read resources.arsc: %v", arscErr)
				break
			}
			rt, perr := apkparser.ParseResourceTable(bytes.NewReader(arscData))
			if perr != nil {
				debugf("resources.arsc parse FAILED: %v", perr)
			} else {
				resourceTable = rt
			}
			break
		}
	}

	// 第四步：解析应用名称（label）
	// <application> 的 android:label 通常是 @string/app_name 这样的资源引用，
	// 需要通过 resources.arsc 解析出真实字符串
	rawLabel, labelResID := extractLabelRef(doc)
	if rawLabel != "" {
		info.AppName = rawLabel
		debugf("label resolved directly from manifest: %q", rawLabel)
	} else if labelResID != 0 && resourceTable != nil {
		if label := resolveStringFromArsc(resourceTable, labelResID); label != "" {
			info.AppName = label
			debugf("label resolved via resources.arsc: %q", label)
		}
	}

	// 第五步：提取应用图标
	info.IconData = extractIcon(&reader.Reader, resourceTable, doc)

	if len(info.IconData) > 0 {
		debugf("=== ParseApk: icon extracted, %d bytes ===", len(info.IconData))
	} else {
		debugf("=== ParseApk: NO icon found ===")
	}

	return info, nil
}

// extractIcon 从已打开的 APK 中提取最佳图标文件。
//
// 解析策略（按优先级）：
//
//	阶段 1：从已解析的 manifest 中取 <application> 的 android:icon 引用
//	阶段 2：通过资源表将资源 ID 解析为实际 ZIP 中的文件路径（类似 Android OS 的方式）
//	阶段 3：回退方案——启发式扫描，按文件名和尺寸匹配
func extractIcon(reader *zip.Reader, resourceTable *apkparser.ResourceTable, doc *axmlDoc) []byte {
	// --- 阶段 1：从 <application> 元素中提取 android:icon 引用 ---
	iconHint, iconResID := extractIconRef(doc)
	debugf("manifest: iconHint=%q iconResID=0x%08X", iconHint, iconResID)

	// --- 阶段 2：通过 resources.arsc 将资源 ID 解析为实际文件 ---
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
func resolveIconFromArsc(reader *zip.Reader, rt *apkparser.ResourceTable, resID uint32) []byte {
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
func readFileByPath(reader *zip.Reader, path string) []byte {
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
func resolveIconByKeyMatch(reader *zip.Reader, resType, resKey string) []byte {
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
func extractIconFromZipFallback(reader *zip.Reader, iconHint string) []byte {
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
func readManifestFromZip(reader *zip.Reader) ([]byte, error) {
	for _, file := range reader.File {
		if file.Name == "AndroidManifest.xml" {
			return readZipFile(file)
		}
	}
	return nil, fmt.Errorf("AndroidManifest.xml not found")
}

// extractIconRef 从已解析的 manifest 中取 <application> 的 android:icon。
//
// 返回值：
//   - hint:  图标资源名，如 "@mipmap/ic_launcher" 中的 "ic_launcher"，或空
//   - resID: 图标的资源 ID（如 0x7F0D0001），或 0 表示不是资源引用
func extractIconRef(doc *axmlDoc) (hint string, resID uint32) {
	app := doc.manifest().child("application")
	attr, ok := app.findAttr(attrIDIcon, "icon")
	if !ok {
		debugf("extractIconRef: no icon on application element")
		return "", 0
	}

	// 资源引用：直接返回资源 ID，交给 resources.arsc 解析
	if attr.DataType == typeReference || (attr.DataType == typeIntHex && attr.Data != 0) {
		debugf("extractIconRef: icon resource ID 0x%08X", attr.Data)
		return "", attr.Data
	}

	// 字符串形式（如 "@mipmap/ic_launcher"），取最后一段作为文件名提示
	if ref := doc.value(attr); ref != "" {
		if idx := strings.LastIndex(ref, "/"); idx >= 0 {
			ref = ref[idx+1:]
		}
		debugf("extractIconRef: icon hint=%q", ref)
		return ref, 0
	}
	return "", 0
}

// extractLabelRef 从已解析的 manifest 中取 <application> 的 android:label。
//
// 返回值：
//   - rawLabel: 直接写在 manifest 里的应用名，或空
//   - resID:    label 的资源引用 ID（如 @string/app_name），或 0
func extractLabelRef(doc *axmlDoc) (rawLabel string, resID uint32) {
	app := doc.manifest().child("application")
	attr, ok := app.findAttr(attrIDLabel, "label")
	if !ok {
		debugf("extractLabelRef: no label on application element")
		return "", 0
	}

	if attr.DataType == typeReference || attr.DataType == typeIntHex {
		if attr.Data != 0 {
			debugf("extractLabelRef: label resource ID 0x%08X", attr.Data)
			return "", attr.Data
		}
	}

	label := doc.value(attr)
	if label != "" && !strings.HasPrefix(label, "@") {
		return label, 0
	}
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
// Manifest 字段提取（全部基于同一份已解析的元素树）
// =============================================================================

// fillManifestInfo 从元素树中提取 APK 核心元信息：包名、版本、SDK 版本、权限。
// 解析不出来的字段保持零值，由调用方决定是否拒绝该 APK——绝不用假默认值填充。
func fillManifestInfo(doc *axmlDoc, info *ApkInfo) error {
	info.PackageName = extractPackageName(doc)
	if info.PackageName == "" {
		return fmt.Errorf("could not extract package name")
	}

	manifest := doc.manifest()
	if v, ok := doc.attrInt(manifest, attrIDVersionCode, "versionCode"); ok && v > 0 {
		info.VersionCode = v
	}
	info.VersionName = doc.attrString(manifest, attrIDVersionName, "versionName")

	if usesSdk := manifest.child("uses-sdk"); usesSdk != nil {
		if v, ok := doc.attrInt(usesSdk, attrIDMinSdkVersion, "minSdkVersion"); ok && v > 0 {
			info.MinSDK = int(v)
		}
		if v, ok := doc.attrInt(usesSdk, attrIDTargetSdkVerson, "targetSdkVersion"); ok && v > 0 {
			info.TargetSDK = int(v)
		}
	}

	info.Permissions = extractPermissions(doc, info.MinSDK)
	return nil
}

// extractPackageName 提取应用包名：优先 <manifest package="...">，
// 失败时在字符串池中按包名特征启发式匹配（应对属性名被混淆的 APK）。
func extractPackageName(doc *axmlDoc) string {
	if pkg := doc.attrString(doc.manifest(), 0, "package"); pkg != "" {
		return pkg
	}

	// 回退：包含 "."、长度 > 5、不以 "android." 开头、至少 3 段、每段非纯数字
	for _, s := range doc.strings {
		if !strings.Contains(s, ".") || len(s) <= 5 || strings.HasPrefix(s, "android.") {
			continue
		}
		parts := strings.Split(s, ".")
		if len(parts) < 3 {
			continue
		}
		valid := true
		for _, part := range parts {
			if len(part) == 0 || !isAlphaNumeric(part) || isAllDigits(part) {
				valid = false
				break
			}
		}
		if valid {
			return s
		}
	}
	return ""
}

// extractPermissions 提取应用**申请**的权限。
//
// 按 manifest 的元素结构解析，只取 <manifest> 下的 <uses-permission> 与
// <uses-permission-sdk-23>，因此：
//   - 不会把 <permission> 声明（应用自己定义、供他人申请的权限）混进来；
//   - 自定义权限（如 com.xxx.permission.PUSH）能被提取，且保留完整名称；
//   - 带 maxSdkVersion 且上限低于应用 minSdkVersion 的权限在任何目标系统上
//     都不会被授予，直接忽略。
//
// android.permission.* 前缀会被去掉，只留权限短名，与前端展示保持一致。
func extractPermissions(doc *axmlDoc, minSDK int) []string {
	manifest := doc.manifest()
	if manifest == nil {
		return nil
	}

	perms := []string{}
	seen := map[string]bool{}
	for _, el := range manifest.Children {
		if el.Name != "uses-permission" && el.Name != "uses-permission-sdk-23" {
			continue
		}
		name := doc.attrString(el, attrIDName, "name")
		if name == "" {
			continue
		}
		if maxSDK, ok := doc.attrInt(el, attrIDMaxSdkVersion, "maxSdkVersion"); ok &&
			minSDK > 0 && maxSDK > 0 && maxSDK < int64(minSDK) {
			debugf("extractPermissions: skip %q (maxSdkVersion=%d < minSdkVersion=%d)", name, maxSDK, minSDK)
			continue
		}
		display := strings.TrimPrefix(name, "android.permission.")
		if display == "" || seen[display] {
			continue
		}
		seen[display] = true
		perms = append(perms, display)
	}
	return perms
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
