package i18n

import (
	"reflect"
	"regexp"
	"testing"
)

func TestCJKLocales(t *testing.T) {
	for input, want := range map[string]string{
		"ja-JP": Japanese, "ja_JP.UTF-8": Japanese,
		"ko_KR.utf8": Korean,
		"zh":         ChineseSimplified, "zh_CN.UTF-8": ChineseSimplified,
		"zh-SG": ChineseSimplified, "ZH-Hans": ChineseSimplified,
		"zh_TW": ChineseTraditional, "zh-HK": ChineseTraditional,
		"zh-MO": ChineseTraditional, "zh-Hant": ChineseTraditional,
		"zh-Hans-HK": ChineseSimplified, "zh-Hant-CN": ChineseTraditional,
		"zh-x-tw": ChineseSimplified,
	} {
		if got := New(input).Language; got != want {
			t.Errorf("New(%q).Language = %q; want %q", input, got, want)
		}
	}
}

func TestCJKTranslationCoverageAndFormatVerbs(t *testing.T) {
	formatVerb := regexp.MustCompile(`%[dsqw]`)
	for _, loc := range []struct {
		code string
		dict map[string]string
	}{
		{Japanese, japanese},
		{Korean, korean},
		{ChineseSimplified, chineseSimplified},
		{ChineseTraditional, chineseTraditional},
	} {
		for key := range english {
			if loc.dict[key] == "" {
				t.Errorf("%s is missing %q", loc.code, key)
			}
		}
		for key, translation := range loc.dict {
			if !reflect.DeepEqual(formatVerb.FindAllString(key, -1), formatVerb.FindAllString(translation, -1)) {
				t.Errorf("%s changes format arguments for %q: %q", loc.code, key, translation)
			}
		}
		if got := New(loc.code).T("unknown technical detail"); got != "unknown technical detail" {
			t.Errorf("%s changed unknown source: %q", loc.code, got)
		}
	}
}

func TestChineseVariantsHaveDifferentUI(t *testing.T) {
	keys := []string{"Datei", "Sprache", "Datei öffnen", "Warteschlange", "Songtexte"}
	for _, key := range keys {
		if New(ChineseSimplified).T(key) == New(ChineseTraditional).T(key) {
			t.Errorf("expected different translations for %q", key)
		}
	}
}
