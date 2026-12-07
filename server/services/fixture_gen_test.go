package services

import (
	"os"
	"testing"
)

// TestGenerateFixtureAPK 仅在设置 GEN_FIXTURE_APK 时运行，用于手工联调时生成一个可上传的 APK。
func TestGenerateFixtureAPK(t *testing.T) {
	out := os.Getenv("GEN_FIXTURE_APK")
	if out == "" {
		t.Skip("set GEN_FIXTURE_APK=/path/to/out.apk to generate")
	}
	root := standardManifest()
	if pkg := os.Getenv("GEN_FIXTURE_PACKAGE"); pkg != "" {
		root.attrs[0] = strAttr("package", 0, pkg)
	}
	if v := os.Getenv("GEN_FIXTURE_VERSION_NAME"); v != "" {
		root.attrs[2] = strAttr("versionName", attrIDVersionName, v)
	}
	apk := buildAPK(t, buildAXML(root, false), map[string][]byte{
		"res/mipmap-xxxhdpi/ic_launcher.png": squarePNG(t, 192),
	})
	data, err := os.ReadFile(apk)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, data, 0644); err != nil {
		t.Fatal(err)
	}
}
