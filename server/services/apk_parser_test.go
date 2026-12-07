package services

import (
	"os"
	"reflect"
	"testing"
)

func writeTestFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0644)
}

// standardManifest 构造一份典型的 AndroidManifest.xml 元素树。
func standardManifest() elemSpec {
	return elemSpec{
		name: "manifest",
		attrs: []attrSpec{
			strAttr("package", 0, "com.example.demo"),
			intAttr("versionCode", attrIDVersionCode, 10500),
			strAttr("versionName", attrIDVersionName, "1.2.3 (build 42)"),
		},
		children: []elemSpec{
			{
				name: "uses-sdk",
				attrs: []attrSpec{
					intAttr("minSdkVersion", attrIDMinSdkVersion, 24),
					intAttr("targetSdkVersion", attrIDTargetSdkVerson, 34),
				},
			},
			{
				name:  "uses-permission",
				attrs: []attrSpec{strAttr("name", attrIDName, "android.permission.INTERNET")},
			},
			{
				name:  "uses-permission",
				attrs: []attrSpec{strAttr("name", attrIDName, "com.example.demo.permission.PUSH")},
			},
			{
				// maxSdkVersion 低于 minSdkVersion，该权限永远不会被授予
				name: "uses-permission",
				attrs: []attrSpec{
					strAttr("name", attrIDName, "android.permission.WRITE_EXTERNAL_STORAGE"),
					intAttr("maxSdkVersion", attrIDMaxSdkVersion, 22),
				},
			},
			{
				// 重复申请，应当去重
				name:  "uses-permission",
				attrs: []attrSpec{strAttr("name", attrIDName, "android.permission.INTERNET")},
			},
			{
				// <permission> 是应用自己"声明"的权限，不属于申请，不应出现在结果中
				name:  "permission",
				attrs: []attrSpec{strAttr("name", attrIDName, "com.example.demo.permission.SELF")},
			},
			{
				name: "application",
				attrs: []attrSpec{
					strAttr("label", attrIDLabel, "示例应用"),
					refAttr("icon", attrIDIcon, 0x7F0D0001),
				},
			},
		},
	}
}

func TestParseApkStandard(t *testing.T) {
	manifest := buildAXML(standardManifest(), false)
	apk := buildAPK(t, manifest, map[string][]byte{
		"res/mipmap-xxxhdpi/ic_launcher.png": squarePNG(t, 192),
		"classes.dex":                        []byte("not a real dex"),
	})

	info, err := ParseApk(apk)
	if err != nil {
		t.Fatalf("ParseApk 失败: %v", err)
	}

	if info.PackageName != "com.example.demo" {
		t.Errorf("PackageName = %q, want %q", info.PackageName, "com.example.demo")
	}
	if info.VersionCode != 10500 {
		t.Errorf("VersionCode = %d, want 10500", info.VersionCode)
	}
	if info.VersionName != "1.2.3 (build 42)" {
		t.Errorf("VersionName = %q, want %q", info.VersionName, "1.2.3 (build 42)")
	}
	if info.MinSDK != 24 {
		t.Errorf("MinSDK = %d, want 24", info.MinSDK)
	}
	if info.TargetSDK != 34 {
		t.Errorf("TargetSDK = %d, want 34", info.TargetSDK)
	}
	if info.AppName != "示例应用" {
		t.Errorf("AppName = %q, want %q", info.AppName, "示例应用")
	}

	// 只统计 <uses-permission>：<permission> 声明不算，重复项去重，
	// maxSdkVersion(22) < minSdkVersion(24) 的权限永远不会生效因此被忽略，
	// 自定义权限保留完整名称。
	want := []string{"INTERNET", "com.example.demo.permission.PUSH"}
	if !reflect.DeepEqual(info.Permissions, want) {
		t.Errorf("Permissions = %v, want %v", info.Permissions, want)
	}

	if len(info.IconData) == 0 {
		t.Error("IconData 为空，应从 res/mipmap-xxxhdpi/ic_launcher.png 提取到图标")
	}
}

// TestParseApkUTF8Pool 覆盖 UTF-8 编码的字符串池（历史实现会因少读一个长度前缀而错位）。
func TestParseApkUTF8Pool(t *testing.T) {
	manifest := buildAXML(standardManifest(), true)
	apk := buildAPK(t, manifest, nil)

	info, err := ParseApk(apk)
	if err != nil {
		t.Fatalf("ParseApk 失败: %v", err)
	}
	if info.PackageName != "com.example.demo" {
		t.Errorf("PackageName = %q, want %q", info.PackageName, "com.example.demo")
	}
	if info.VersionName != "1.2.3 (build 42)" {
		t.Errorf("VersionName = %q, want %q", info.VersionName, "1.2.3 (build 42)")
	}
	if info.AppName != "示例应用" {
		t.Errorf("AppName = %q, want %q", info.AppName, "示例应用")
	}
}

// TestParseApkObfuscatedAttrNames 模拟资源混淆：属性名字符串被清空，
// 解析必须依靠 RES_XML_RESOURCE_MAP 里的属性资源 ID。
func TestParseApkObfuscatedAttrNames(t *testing.T) {
	root := standardManifest()
	var stripNames func(e *elemSpec)
	stripNames = func(e *elemSpec) {
		for i := range e.attrs {
			if e.attrs[i].resID != 0 {
				e.attrs[i].name = ""
			}
		}
		for i := range e.children {
			stripNames(&e.children[i])
		}
	}
	stripNames(&root)

	apk := buildAPK(t, buildAXML(root, false), nil)
	info, err := ParseApk(apk)
	if err != nil {
		t.Fatalf("ParseApk 失败: %v", err)
	}

	if info.VersionCode != 10500 {
		t.Errorf("VersionCode = %d, want 10500", info.VersionCode)
	}
	if info.VersionName != "1.2.3 (build 42)" {
		t.Errorf("VersionName = %q, want %q", info.VersionName, "1.2.3 (build 42)")
	}
	if info.MinSDK != 24 || info.TargetSDK != 34 {
		t.Errorf("SDK = %d/%d, want 24/34", info.MinSDK, info.TargetSDK)
	}
	want := []string{"INTERNET", "com.example.demo.permission.PUSH"}
	if !reflect.DeepEqual(info.Permissions, want) {
		t.Errorf("Permissions = %v, want %v", info.Permissions, want)
	}
}

// TestParseApkMissingVersion 解析不出版本信息时必须返回零值，
// 绝不能伪造 versionCode=1 / versionName="1.0" 这类假默认值。
func TestParseApkMissingVersion(t *testing.T) {
	root := elemSpec{
		name:  "manifest",
		attrs: []attrSpec{strAttr("package", 0, "com.example.noversion")},
	}
	apk := buildAPK(t, buildAXML(root, false), nil)

	info, err := ParseApk(apk)
	if err != nil {
		t.Fatalf("ParseApk 失败: %v", err)
	}
	if info.VersionCode != 0 {
		t.Errorf("VersionCode = %d, want 0", info.VersionCode)
	}
	if info.VersionName != "" {
		t.Errorf("VersionName = %q, want 空", info.VersionName)
	}
	if info.MinSDK != 0 || info.TargetSDK != 0 {
		t.Errorf("SDK = %d/%d, want 0/0", info.MinSDK, info.TargetSDK)
	}
	if len(info.Permissions) != 0 {
		t.Errorf("Permissions = %v, want 空", info.Permissions)
	}
}

// TestParseApkPackageNameFallback 包名属性缺失时回退到字符串池启发式匹配。
func TestParseApkPackageNameFallback(t *testing.T) {
	root := elemSpec{
		name:  "manifest",
		attrs: []attrSpec{intAttr("versionCode", attrIDVersionCode, 3)},
		children: []elemSpec{
			{
				name:  "uses-permission",
				attrs: []attrSpec{strAttr("name", attrIDName, "com.fallback.example.app")},
			},
		},
	}
	apk := buildAPK(t, buildAXML(root, false), nil)

	info, err := ParseApk(apk)
	if err != nil {
		t.Fatalf("ParseApk 失败: %v", err)
	}
	if info.PackageName != "com.fallback.example.app" {
		t.Errorf("PackageName = %q, want %q", info.PackageName, "com.fallback.example.app")
	}
}

func TestParseApkWithoutManifest(t *testing.T) {
	apk := buildAPK(t, nil, map[string][]byte{"classes.dex": []byte("x")})
	if _, err := ParseApk(apk); err == nil {
		t.Fatal("缺少 AndroidManifest.xml 时应返回错误")
	}
}

func TestParseApkNotZip(t *testing.T) {
	path := t.TempDir() + "/broken.apk"
	if err := writeTestFile(path, []byte("这不是一个 ZIP 文件")); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
	if _, err := ParseApk(path); err == nil {
		t.Fatal("非 ZIP 文件应返回错误")
	}
}

// TestIconFallbackPrefersLauncher 无 resources.arsc 时，回退扫描应认出 ic_launcher。
func TestIconFallbackPrefersLauncher(t *testing.T) {
	icon := squarePNG(t, 192)
	apk := buildAPK(t, buildAXML(standardManifest(), false), map[string][]byte{
		"res/drawable/banner.png":            squarePNG(t, 512),
		"res/mipmap-xxxhdpi/ic_launcher.png": icon,
	})

	info, err := ParseApk(apk)
	if err != nil {
		t.Fatalf("ParseApk 失败: %v", err)
	}
	if len(info.IconData) != len(icon) {
		t.Errorf("提取到的图标字节数 = %d, want %d（应选中 ic_launcher）", len(info.IconData), len(icon))
	}
}
