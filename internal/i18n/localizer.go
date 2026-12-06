// Package i18n translates the player UI from German source text.
package i18n

import (
	"strings"

	"fyne.io/fyne/v2/lang"
)

const (
	German             = "de"
	English            = "en"
	Japanese           = "ja"
	Korean             = "ko"
	ChineseSimplified  = "zh-Hans"
	ChineseTraditional = "zh-Hant"
)

// LanguageOption uses the language's own name so users can find it even when
// the rest of the interface is in a language they don't understand.
type LanguageOption struct {
	Code string
	Name string
}

func Languages() []LanguageOption {
	return []LanguageOption{
		{German, "Deutsch"},
		{English, "English"},
		{Japanese, "日本語"},
		{Korean, "한국어"},
		{ChineseSimplified, "简体中文"},
		{ChineseTraditional, "繁體中文"},
	}
}

type Localizer struct {
	Language string
}

// Detect chooses the default language from the operating system.
func Detect() string {
	return New(string(lang.SystemLocale())).Language
}

func New(locale string) Localizer {
	base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(locale)), ".")
	base, _, _ = strings.Cut(base, "@")
	parts := strings.Split(strings.ReplaceAll(base, "_", "-"), "-")
	switch parts[0] {
	case German, English, Japanese, Korean:
		return Localizer{Language: parts[0]}
	case "zh":
		// Prefer an explicit script to the territory. Untagged Chinese and
		// territories without a Traditional convention default to Simplified.
		for _, subtag := range parts[1:] {
			switch subtag {
			case "hans":
				return Localizer{Language: ChineseSimplified}
			case "hant":
				return Localizer{Language: ChineseTraditional}
			}
			if len(subtag) <= 1 { // Starts a BCP 47 extension or private-use sequence.
				break
			}
		}
		for _, subtag := range parts[1:] {
			if len(subtag) <= 1 {
				break
			}
			switch subtag {
			case "tw", "hk", "mo":
				return Localizer{Language: ChineseTraditional}
			}
		}
		return Localizer{Language: ChineseSimplified}
	default:
		return Localizer{Language: English}
	}
}

// T leaves German and unknown messages unchanged, including technical details.
func (l Localizer) T(german string) string {
	var catalog map[string]string
	switch l.Language {
	case English:
		catalog = english
	case Japanese:
		catalog = japanese
	case Korean:
		catalog = korean
	case ChineseSimplified:
		catalog = chineseSimplified
	case ChineseTraditional:
		catalog = chineseTraditional
	default:
		return german
	}
	if translated, ok := catalog[german]; ok {
		return translated
	}
	if translated, ok := english[german]; ok {
		return translated
	}
	return german
}
