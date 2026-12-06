package i18n

import (
	"fmt"
	"testing"
)

func TestNewNormalizesLocale(t *testing.T) {
	for input, want := range map[string]string{
		"de": German, "DE-de": German, "de_AT.UTF-8": German,
		" de@euro ": German, "en_GB": English, "fr-FR": English, "C": English, "": English,
	} {
		if got := New(input).Language; got != want {
			t.Errorf("New(%q).Language = %q; want %q", input, got, want)
		}
	}
}

func TestTranslateAndFallback(t *testing.T) {
	if got := New(German).T("Sprache"); got != "Sprache" {
		t.Errorf("German source changed: %q", got)
	}
	if got := New(English).T("Sprache"); got != "Language" {
		t.Errorf("English translation missing: %q", got)
	}
	if got := New(English).T("unknown technical detail"); got != "unknown technical detail" {
		t.Errorf("Source fallback changed: %q", got)
	}
	if got := fmt.Sprintf(New(English).T("%d hinzugefügt · %d übersprungen"), 3, 5); got != "3 added · 5 skipped" {
		t.Errorf("Invalid translation placeholders: %q", got)
	}
}
