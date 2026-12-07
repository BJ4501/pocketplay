// Package services
//
// axml.go 是二进制 AndroidManifest.xml（AXML）的解析层：把整份文档**一次**解析成
// 字符串池 + 属性资源 ID 映射 + 元素树，所有字段提取都从同一份结果读取，
// 不再为每个字段重新扫描一遍 chunk。
//
// AXML 由若干 chunk 组成，每个 chunk 以 8 字节头开始（type u16 + headerSize u16 + size u32）。
// 下面的常量把 type 与 headerSize 合成一个 uint32 一次读出。
package services

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	resXMLType         = 0x00080003 // 文档包装 chunk
	resStringPoolType  = 0x001C0001 // 字符串池
	resXMLResourceMap  = 0x00080180 // 属性名索引 → 属性资源 ID 映射
	resXMLStartElement = 0x00100102 // 元素开始
	resXMLEndElement   = 0x00100103 // 元素结束

	// TypedValue 数据类型常量（参照 Android ResourceTypes.h）
	typeReference = 0x01 // 资源引用
	typeString    = 0x03 // 字符串
	typeIntDec    = 0x10 // 十进制整数
	typeIntHex    = 0x11 // 十六进制整数
	typeIntBool   = 0x12 // 布尔值

	// nilResStringPoolRef 是字符串池中 "无原始字符串值" 的哨兵值
	nilResStringPoolRef = 0xFFFFFFFF
)

// Android 框架属性的资源 ID。系统本身就是按资源 ID 而非属性名读取这些属性的，
// 经过资源混淆（AndResGuard、部分加固）的 APK 属性名字符串可能为空或被改名，
// 因此优先按 ID 匹配，名字只作为回退。
const (
	attrIDLabel           = 0x01010001
	attrIDIcon            = 0x01010002
	attrIDName            = 0x01010003
	attrIDMinSdkVersion   = 0x0101020C
	attrIDVersionCode     = 0x0101021B
	attrIDVersionName     = 0x0101021C
	attrIDTargetSdkVerson = 0x01010270
	attrIDMaxSdkVersion   = 0x01010271
)

// axmlAttr 是元素上的一个属性。
type axmlAttr struct {
	Name     string // 属性名（混淆包可能为空）
	ResID    uint32 // 属性资源 ID（来自 RES_XML_RESOURCE_MAP，无映射时为 0）
	RawValue string // 原始字符串值
	HasRaw   bool   // 是否存在原始字符串值
	DataType uint8  // typedValue 数据类型
	Data     uint32 // typedValue 数据
}

// axmlElement 是 XML 元素树中的一个节点。
type axmlElement struct {
	Name     string
	Attrs    []axmlAttr
	Children []*axmlElement
}

// axmlDoc 是一份解析完成的 AXML 文档。
type axmlDoc struct {
	strings []string
	root    *axmlElement
}

// parseAXMLDoc 解析二进制 AXML，返回字符串池与元素树。
func parseAXMLDoc(data []byte) (*axmlDoc, error) {
	if len(data) < 8 {
		return nil, fmt.Errorf("AXML data too short")
	}

	doc := &axmlDoc{}
	var resMap []uint32
	var stack []*axmlElement

	pos := 0
	// 顶层是文档包装 chunk，跳过其 8 字节头进入内部 chunk 序列
	if readU32(data, 0) == resXMLType {
		pos = 8
	}

	for pos+8 <= len(data) {
		chunkType := readU32(data, pos)
		chunkSize := int(readU32(data, pos+4))
		if chunkSize < 8 || pos+chunkSize > len(data) {
			break
		}

		switch chunkType {
		case resStringPoolType:
			strs, err := parseStringPool(data[pos : pos+chunkSize])
			if err != nil {
				return nil, fmt.Errorf("failed to parse string pool: %w", err)
			}
			doc.strings = strs

		case resXMLResourceMap:
			count := (chunkSize - 8) / 4
			resMap = make([]uint32, count)
			for i := 0; i < count; i++ {
				resMap[i] = readU32(data, pos+8+i*4)
			}

		case resXMLStartElement:
			el := doc.parseStartElement(data, pos, chunkSize, resMap)
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, el)
			} else if doc.root == nil {
				doc.root = el
			}
			stack = append(stack, el)

		case resXMLEndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}

		pos += chunkSize
		// chunk 必须 4 字节对齐
		if pos%4 != 0 {
			pos += 4 - pos%4
		}
	}

	if len(doc.strings) == 0 {
		return nil, fmt.Errorf("no string pool found in AXML")
	}
	if doc.root == nil {
		return nil, fmt.Errorf("no root element found in AXML")
	}
	return doc, nil
}

// parseStartElement 解析一个 RES_XML_START_ELEMENT chunk。
//
// chunk 布局（8 字节 chunk 头之后）：
//
//	+8:  lineNumber (uint32)
//	+12: comment    (uint32)
//	+16: ns         (uint32)
//	+20: name       (uint32)   元素名在字符串池中的索引
//	+24: attrStart  (uint16)   属性数组相对 +16 的偏移（通常 20）
//	+26: attrSize   (uint16)   单个属性的大小（通常 20）
//	+28: attrCount  (uint16)
//
// 每个属性 20 字节：ns(4) name(4) rawValue(4) typedValue{size(2) res0(1) dataType(1) data(4)}
func (d *axmlDoc) parseStartElement(data []byte, pos, chunkSize int, resMap []uint32) *axmlElement {
	el := &axmlElement{Name: d.str(int(readU32(data, pos+20)))}

	attrStart := int(readU16LE(data, pos+24))
	attrSize := int(readU16LE(data, pos+26))
	attrCount := int(readU16LE(data, pos+28))
	if attrSize < 20 {
		attrSize = 20
	}

	base := pos + 16 + attrStart
	for i := 0; i < attrCount; i++ {
		attrPos := base + i*attrSize
		if attrPos+20 > pos+chunkSize {
			break
		}
		nameIdx := int(readU32(data, attrPos+4))
		rawIdx := readU32(data, attrPos+8)

		attr := axmlAttr{
			Name:     d.str(nameIdx),
			DataType: data[attrPos+15],
			Data:     readU32(data, attrPos+16),
		}
		if nameIdx >= 0 && nameIdx < len(resMap) {
			attr.ResID = resMap[nameIdx]
		}
		if rawIdx != nilResStringPoolRef && int(rawIdx) < len(d.strings) {
			attr.RawValue = d.strings[rawIdx]
			attr.HasRaw = true
		}
		el.Attrs = append(el.Attrs, attr)
	}
	return el
}

// str 按索引安全读取字符串池。
func (d *axmlDoc) str(idx int) string {
	if idx < 0 || idx >= len(d.strings) {
		return ""
	}
	return d.strings[idx]
}

// manifest 返回根 <manifest> 元素（根不是 manifest 时返回 nil）。
func (d *axmlDoc) manifest() *axmlElement {
	if d.root != nil && d.root.Name == "manifest" {
		return d.root
	}
	return d.root
}

// child 返回首个指定名称的子元素。
func (e *axmlElement) child(name string) *axmlElement {
	if e == nil {
		return nil
	}
	for _, c := range e.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// findAttr 先按资源 ID 匹配（混淆包的属性名可能丢失），再按属性名回退。
func (e *axmlElement) findAttr(resID uint32, name string) (axmlAttr, bool) {
	if e == nil {
		return axmlAttr{}, false
	}
	if resID != 0 {
		for _, a := range e.Attrs {
			if a.ResID == resID {
				return a, true
			}
		}
	}
	if name != "" {
		for _, a := range e.Attrs {
			if a.Name == name {
				return a, true
			}
		}
	}
	return axmlAttr{}, false
}

// attrString 读取属性的字符串值，不存在时返回空串。
func (d *axmlDoc) attrString(e *axmlElement, resID uint32, name string) string {
	a, ok := e.findAttr(resID, name)
	if !ok {
		return ""
	}
	return d.value(a)
}

// attrInt 读取属性的整数值。
func (d *axmlDoc) attrInt(e *axmlElement, resID uint32, name string) (int64, bool) {
	a, ok := e.findAttr(resID, name)
	if !ok {
		return 0, false
	}
	switch a.DataType {
	case typeIntDec, typeIntHex:
		return int64(int32(a.Data)), true
	}
	// 少数包把数字写成字符串（如 android:minSdkVersion="21"）
	if s := d.value(a); s != "" {
		if v, err := strconv.ParseInt(strings.TrimSpace(s), 0, 64); err == nil {
			return v, true
		}
	}
	return 0, false
}

// value 把属性解释为字符串：优先原始字符串，其次按 typedValue 类型转换。
func (d *axmlDoc) value(a axmlAttr) string {
	if a.HasRaw {
		return a.RawValue
	}
	switch a.DataType {
	case typeString:
		return d.str(int(a.Data))
	case typeIntDec, typeIntHex:
		return strconv.FormatInt(int64(int32(a.Data)), 10)
	case typeIntBool:
		if a.Data != 0 {
			return "true"
		}
		return "false"
	}
	return ""
}

// =============================================================================
// 字符串池
// =============================================================================

// readU32 从字节切片中以小端序读取 uint32 值。
func readU32(data []byte, offset int) uint32 {
	if offset < 0 || offset+4 > len(data) {
		return 0
	}
	return uint32(data[offset]) |
		uint32(data[offset+1])<<8 |
		uint32(data[offset+2])<<16 |
		uint32(data[offset+3])<<24
}

// readU16LE 从字节切片中以小端序读取 uint16 值。
func readU16LE(data []byte, offset int) uint16 {
	if offset < 0 || offset+2 > len(data) {
		return 0
	}
	return uint16(data[offset]) | uint16(data[offset+1])<<8
}

// parseStringPool 解析字符串池 chunk。
//
// 布局（chunk 头之后）：
//
//	+8:  stringCount  (uint32)
//	+12: styleCount   (uint32)
//	+16: flags        (uint32) — bit 8 = 1 表示 UTF-8，否则 UTF-16LE
//	+20: stringsStart (uint32) — 字符串数据区相对 chunk 起始的偏移
//	+24: stylesStart  (uint32)
//	之后是 stringCount 个 uint32 偏移，再之后是字符串数据。
//
// 每条字符串都带长度前缀：UTF-8 是「UTF-16 长度 + 字节长度」两个前缀，
// UTF-16 是一个 uint16 长度；长度超过一个单位能表示的范围时用高位标记扩展成双倍宽度。
func parseStringPool(data []byte) ([]string, error) {
	if len(data) < 28 {
		return nil, fmt.Errorf("string pool chunk too short")
	}

	stringCount := int(readU32(data, 8))
	styleCount := int(readU32(data, 12))
	flags := readU32(data, 16)
	stringsStart := int(readU32(data, 20))
	isUTF8 := (flags & (1 << 8)) != 0

	if stringCount < 0 || stringCount > len(data)/4 {
		return nil, fmt.Errorf("string pool count out of range: %d", stringCount)
	}

	offsets := make([]int, 0, stringCount)
	pos := 28
	for i := 0; i < stringCount; i++ {
		if pos+4 > len(data) {
			break
		}
		offsets = append(offsets, int(readU32(data, pos)))
		pos += 4
	}
	_ = styleCount

	result := make([]string, stringCount)
	for i, off := range offsets {
		strOffset := stringsStart + off
		if strOffset < 0 || strOffset >= len(data) {
			continue
		}
		if isUTF8 {
			result[i] = readUTF8PoolString(data, strOffset)
		} else {
			result[i] = readUTF16PoolString(data, strOffset)
		}
	}
	return result, nil
}

// readUTF8PoolString 读取 UTF-8 字符串池条目：
// [UTF-16 长度前缀][字节长度前缀][字节数据][0x00]
func readUTF8PoolString(data []byte, offset int) string {
	_, offset = readUTF8Len(data, offset) // UTF-16 字符数，仅用于跳过
	byteLen, offset := readUTF8Len(data, offset)
	if offset < 0 || byteLen < 0 {
		return ""
	}
	end := offset + byteLen
	if end > len(data) {
		end = len(data)
	}
	if offset > end {
		return ""
	}
	return strings.TrimRight(string(data[offset:end]), "\x00")
}

// readUTF8Len 读取 UTF-8 池的长度前缀：高位为 1 时占 2 字节（15 位长度）。
func readUTF8Len(data []byte, offset int) (int, int) {
	if offset < 0 || offset >= len(data) {
		return -1, -1
	}
	b0 := data[offset]
	if b0&0x80 == 0 {
		return int(b0), offset + 1
	}
	if offset+1 >= len(data) {
		return -1, -1
	}
	return int(b0&0x7F)<<8 | int(data[offset+1]), offset + 2
}

// readUTF16PoolString 读取 UTF-16LE 字符串池条目：
// [uint16 字符数（高位为 1 时占 2 个 uint16）][UTF-16LE 数据][0x0000]
func readUTF16PoolString(data []byte, offset int) string {
	if offset+2 > len(data) {
		return ""
	}
	charCount := int(readU16LE(data, offset))
	offset += 2
	if charCount&0x8000 != 0 {
		if offset+2 > len(data) {
			return ""
		}
		charCount = (charCount&0x7FFF)<<16 | int(readU16LE(data, offset))
		offset += 2
	}
	end := offset + charCount*2
	if end > len(data) {
		end = len(data)
	}
	if offset > end {
		return ""
	}
	return decodeUTF16LE(data[offset:end])
}

// decodeUTF16LE 将 UTF-16LE 编码的字节切片解码为 Go 字符串，遇到 NUL 停止。
func decodeUTF16LE(data []byte) string {
	if len(data) < 2 {
		return ""
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		u := readU16LE(data, i)
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	return decodeUTF16Units(units)
}

// decodeUTF16Units 处理代理对，正确还原 BMP 之外的字符（如 emoji）。
func decodeUTF16Units(units []uint16) string {
	var sb strings.Builder
	for i := 0; i < len(units); i++ {
		u := units[i]
		if u >= 0xD800 && u <= 0xDBFF && i+1 < len(units) {
			low := units[i+1]
			if low >= 0xDC00 && low <= 0xDFFF {
				sb.WriteRune(rune(0x10000 + (uint32(u-0xD800) << 10) + uint32(low-0xDC00)))
				i++
				continue
			}
		}
		sb.WriteRune(rune(u))
	}
	return sb.String()
}
