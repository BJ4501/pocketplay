package services

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
	"unicode/utf16"
)

// 本文件是测试专用的 AXML / APK 构造器：仓库里不能放真实 APK（体积、版权），
// 因此按 Android 的二进制格式手工拼出 AndroidManifest.xml 与 APK（ZIP），
// 用于给解析器建立可重复的回归测试。

type attrSpec struct {
	name     string // 属性名；混淆包场景可为空
	resID    uint32 // 属性资源 ID，0 表示不进资源映射表
	raw      string // 原始字符串值
	hasRaw   bool
	dataType uint8
	data     uint32
}

type elemSpec struct {
	name     string
	attrs    []attrSpec
	children []elemSpec
}

// strAttr 构造一个字符串属性（rawValue 形式，真实 AAPT 对 versionName 等即如此）
func strAttr(name string, resID uint32, value string) attrSpec {
	return attrSpec{name: name, resID: resID, raw: value, hasRaw: true, dataType: typeString}
}

// intAttr 构造一个十进制整数属性
func intAttr(name string, resID uint32, value uint32) attrSpec {
	return attrSpec{name: name, resID: resID, dataType: typeIntDec, data: value}
}

// refAttr 构造一个资源引用属性（如 android:icon="@mipmap/ic_launcher"）
func refAttr(name string, resID uint32, value uint32) attrSpec {
	return attrSpec{name: name, resID: resID, dataType: typeReference, data: value}
}

// stringPoolBuilder 负责收集字符串并保证「带资源 ID 的属性名排在最前」，
// 这样资源映射表（RES_XML_RESOURCE_MAP）的索引才能与字符串池对齐（与 AAPT 一致）。
type stringPoolBuilder struct {
	items  []string
	index  map[string]int
	resIDs []uint32
}

func newStringPool() *stringPoolBuilder {
	return &stringPoolBuilder{index: map[string]int{}}
}

// addAttrName 追加一个带资源 ID 的属性名，返回其池索引。
func (p *stringPoolBuilder) addAttrName(name string, resID uint32) int {
	idx := len(p.items)
	p.items = append(p.items, name)
	p.resIDs = append(p.resIDs, resID)
	return idx
}

// add 追加一个普通字符串（元素名、属性值等），重复字符串复用同一索引。
func (p *stringPoolBuilder) add(s string) int {
	if i, ok := p.index[s]; ok {
		return i
	}
	i := len(p.items)
	p.items = append(p.items, s)
	p.index[s] = i
	return i
}

// buildAXML 把元素树编码成二进制 AXML。utf8Pool 控制字符串池编码。
func buildAXML(root elemSpec, utf8Pool bool) []byte {
	pool := newStringPool()

	// 第一遍：把所有带资源 ID 的属性名按出现顺序放到池首部
	attrIdx := map[*attrSpec]int{}
	var collectAttrNames func(e *elemSpec)
	collectAttrNames = func(e *elemSpec) {
		for i := range e.attrs {
			a := &e.attrs[i]
			if a.resID != 0 {
				attrIdx[a] = pool.addAttrName(a.name, a.resID)
			}
		}
		for i := range e.children {
			collectAttrNames(&e.children[i])
		}
	}
	collectAttrNames(&root)
	resMapLen := len(pool.items)

	// 第二遍：元素名、无资源 ID 的属性名、属性值
	var collectRest func(e *elemSpec)
	collectRest = func(e *elemSpec) {
		pool.add(e.name)
		for i := range e.attrs {
			a := &e.attrs[i]
			if a.resID == 0 {
				attrIdx[a] = pool.add(a.name)
			}
			if a.hasRaw {
				pool.add(a.raw)
			}
			if a.dataType == typeString && !a.hasRaw {
				pool.add(a.raw)
			}
		}
		for i := range e.children {
			collectRest(&e.children[i])
		}
	}
	collectRest(&root)

	var body bytes.Buffer
	var writeElem func(e *elemSpec)
	writeElem = func(e *elemSpec) {
		body.Write(encodeStartElement(pool, e, attrIdx))
		for i := range e.children {
			writeElem(&e.children[i])
		}
		body.Write(encodeEndElement(pool, e))
	}
	writeElem(&root)

	var out bytes.Buffer
	out.Write(make([]byte, 8)) // 文档包装 chunk 头，稍后回填大小
	out.Write(encodeStringPool(pool.items, utf8Pool))
	out.Write(encodeResourceMap(pool.resIDs[:resMapLen]))
	out.Write(body.Bytes())

	data := out.Bytes()
	binary.LittleEndian.PutUint32(data[0:], resXMLType)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)))
	return data
}

func encodeStringPool(items []string, utf8Pool bool) []byte {
	var data bytes.Buffer
	offsets := make([]uint32, len(items))
	for i, s := range items {
		offsets[i] = uint32(data.Len())
		if utf8Pool {
			units := utf16.Encode([]rune(s))
			data.WriteByte(byte(len(units)))
			raw := []byte(s)
			data.WriteByte(byte(len(raw)))
			data.Write(raw)
			data.WriteByte(0)
		} else {
			units := utf16.Encode([]rune(s))
			_ = binary.Write(&data, binary.LittleEndian, uint16(len(units)))
			for _, u := range units {
				_ = binary.Write(&data, binary.LittleEndian, u)
			}
			_ = binary.Write(&data, binary.LittleEndian, uint16(0))
		}
	}
	for data.Len()%4 != 0 {
		data.WriteByte(0)
	}

	headerAndOffsets := 28 + 4*len(items)
	size := headerAndOffsets + data.Len()

	var flags uint32
	if utf8Pool {
		flags = 1 << 8
	}

	var out bytes.Buffer
	putU32(&out, resStringPoolType)
	putU32(&out, uint32(size))
	putU32(&out, uint32(len(items)))
	putU32(&out, 0) // styleCount
	putU32(&out, flags)
	putU32(&out, uint32(headerAndOffsets)) // stringsStart
	putU32(&out, 0)                        // stylesStart
	for _, off := range offsets {
		putU32(&out, off)
	}
	out.Write(data.Bytes())
	return out.Bytes()
}

func encodeResourceMap(resIDs []uint32) []byte {
	var out bytes.Buffer
	putU32(&out, resXMLResourceMap)
	putU32(&out, uint32(8+4*len(resIDs)))
	for _, id := range resIDs {
		putU32(&out, id)
	}
	return out.Bytes()
}

func encodeStartElement(pool *stringPoolBuilder, e *elemSpec, attrIdx map[*attrSpec]int) []byte {
	var out bytes.Buffer
	putU32(&out, resXMLStartElement)
	putU32(&out, uint32(36+20*len(e.attrs)))
	putU32(&out, 1)                   // lineNumber
	putU32(&out, nilResStringPoolRef) // comment
	putU32(&out, nilResStringPoolRef) // ns
	putU32(&out, uint32(pool.add(e.name)))
	putU16(&out, 20) // attrStart（相对 +16）
	putU16(&out, 20) // attrSize
	putU16(&out, uint16(len(e.attrs)))
	putU16(&out, 0) // idIndex
	putU16(&out, 0) // classIndex
	putU16(&out, 0) // styleIndex

	for i := range e.attrs {
		a := &e.attrs[i]
		putU32(&out, nilResStringPoolRef) // ns
		putU32(&out, uint32(attrIdx[a]))
		if a.hasRaw {
			putU32(&out, uint32(pool.add(a.raw)))
		} else {
			putU32(&out, nilResStringPoolRef)
		}
		putU16(&out, 8) // typedValue.size
		out.WriteByte(0)
		out.WriteByte(a.dataType)
		data := a.data
		if a.dataType == typeString && a.hasRaw {
			data = uint32(pool.add(a.raw))
		}
		putU32(&out, data)
	}
	return out.Bytes()
}

func encodeEndElement(pool *stringPoolBuilder, e *elemSpec) []byte {
	var out bytes.Buffer
	putU32(&out, resXMLEndElement)
	putU32(&out, 24)
	putU32(&out, 1)
	putU32(&out, nilResStringPoolRef)
	putU32(&out, nilResStringPoolRef)
	putU32(&out, uint32(pool.add(e.name)))
	return out.Bytes()
}

func putU32(buf *bytes.Buffer, v uint32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	buf.Write(b[:])
}

func putU16(buf *bytes.Buffer, v uint16) {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], v)
	buf.Write(b[:])
}

// buildAPK 把 manifest 与若干附加文件打包成一个最小可用的 APK（ZIP），
// 返回磁盘路径。
func buildAPK(t *testing.T, manifest []byte, extra map[string][]byte) string {
	t.Helper()

	path := t.TempDir() + "/test.apk"
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	write := func(name string, data []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("创建 ZIP 条目 %s 失败: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("写入 ZIP 条目 %s 失败: %v", name, err)
		}
	}

	if manifest != nil {
		write("AndroidManifest.xml", manifest)
	}
	for name, data := range extra {
		write(name, data)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("关闭 ZIP 失败: %v", err)
	}
	if err := writeTestFile(path, buf.Bytes()); err != nil {
		t.Fatalf("写入 APK 失败: %v", err)
	}
	return path
}

// squarePNG 生成一张纯色方形 PNG，用于图标提取测试。
func squarePNG(t *testing.T, size int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, color.RGBA{R: 0x22, G: 0x66, B: 0xEE, A: 0xFF})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码 PNG 失败: %v", err)
	}
	return buf.Bytes()
}
