package utils

import "testing"

func TestValidatePackageName(t *testing.T) {
	valid := []string{
		"com.example.app",
		"com.example",
		"com._internal.app", // 下划线开头的段是合法 Java 标识符
		"a.b.c1.d2",
	}
	for _, name := range valid {
		if err := ValidatePackageName(name); err != nil {
			t.Errorf("ValidatePackageName(%q) = %v, 应当通过", name, err)
		}
	}

	invalid := []string{
		"",
		"single",           // 至少两段
		"com..example",     // 空段
		"com/example/app",  // 路径分隔符
		"com.example.app/", // 尾部分隔符
		"../../etc/passwd",
		"com.exam ple.app", // 空格
	}
	for _, name := range invalid {
		if err := ValidatePackageName(name); err == nil {
			t.Errorf("ValidatePackageName(%q) 应当返回错误", name)
		}
	}
}

func TestNormalizeVersionName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"1.0.0", "1.0.0"},
		{"1.0.0 (build 123)", "1.0.0 (build 123)"}, // 括号与空格不再被拒收
		{"v2.1-beta+42", "v2.1-beta+42"},
		{"  1.0  正式版  ", "1.0 正式版"},  // 首尾空白去掉、内部空白压缩
		{"1.0\n\r", "1.0"},           // 控制字符丢弃
		{"1.0/../2.0", "1.0_.._2.0"}, // 路径分隔符替换
	}
	for _, tc := range cases {
		got, err := NormalizeVersionName(tc.in)
		if err != nil {
			t.Errorf("NormalizeVersionName(%q) = %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeVersionName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if _, err := NormalizeVersionName("   "); err == nil {
		t.Error("空白版本名应当返回错误")
	}
	long := make([]rune, maxVersionNameLen+1)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := NormalizeVersionName(string(long)); err == nil {
		t.Error("超长版本名应当返回错误")
	}
}
