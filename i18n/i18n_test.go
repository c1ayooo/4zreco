package i18n

import "testing"

func TestNormalizeLocale(t *testing.T) {
	cases := map[string]string{
		"":         "zh-CN",
		"zh":       "zh-CN",
		"zh-CN":    "zh-CN",
		"zh_TW":    "zh-CN",
		"en":       "en",
		"en-US":    "en",
		"ru":       "ru",
		"ru-RU":    "ru",
		"ja":       "ja",
		"ja-JP":    "ja",
		"ko":       "ko",
		"ko-KR":    "ko",
		"fr":       "",
		"de-DE":    "",
	}
	for in, want := range cases {
		if got := NormalizeLocale(in); got != want {
			t.Errorf("NormalizeLocale(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTFallbackChain(t *testing.T) {
	// 已有键：直接命中
	if got := T("zh-CN", "common.save"); got != "保存" {
		t.Errorf("zh save = %q", got)
	}
	// en 键存在：英文命中
	if got := T("en", "common.save"); got != "Save" {
		t.Errorf("en save = %q", got)
	}
	// 未知 locale 归一到默认 zh-CN（NormalizeLocale 对未识别语言返回 zh-CN）
	if got := T("xx", "common.notFound"); got != "未找到" {
		t.Errorf("unknown locale fallback zh-CN = %q", got)
	}
	// 全缺 → 键名本身
	if got := T("zh-CN", "no.such.key"); got != "no.such.key" {
		t.Errorf("missing key = %q", got)
	}
}

func TestTInterpolation(t *testing.T) {
	// {name} 命名占位
	got := T("en", "auth.login.remaining", "n", 3)
	if got != "3 attempts left" {
		t.Errorf("named interp = %q", got)
	}
	// zh 插值
	got = T("zh-CN", "auth.login.remaining", "n", 1)
	if got != "剩余 1 次" {
		t.Errorf("zh interp = %q", got)
	}
}

func TestAllLocalesHaveSameKeys(t *testing.T) {
	if err := load(); err != nil {
		t.Fatal(err)
	}
	base := dicts["zh-CN"]
	for _, loc := range []string{"en", "ru", "ja", "ko"} {
		m := dicts[loc]
		for k := range base {
			if _, ok := m[k]; !ok {
				t.Errorf("locale %s missing key %s", loc, k)
			}
		}
		for k := range m {
			if _, ok := base[k]; !ok {
				t.Errorf("locale %s has extra key %s", loc, k)
			}
		}
	}
}
