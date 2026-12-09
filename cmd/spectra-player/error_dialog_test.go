package main

import (
	"errors"
	"testing"

	"example.local/spectra-player/internal/i18n"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestErrorBodyWidthKeepsTextReadableWithinCanvas(t *testing.T) {
	for _, tt := range []struct {
		name         string
		canvas, text float32
		want         float32
	}{
		{"short text", 1180, 60, 240},
		{"medium text", 1180, 370, 370},
		{"long text", 1280, 1800, 560},
		{"small canvas", 400, 1800, 312},
		{"before layout", 0, 1800, 560},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := errorBodyWidth(tt.canvas, tt.text); got != tt.want {
				t.Fatalf("width = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestQueueErrorDialogDismissalAndKeyboard(t *testing.T) {
	a := test.NewApp()
	w := a.NewWindow("errors")
	w.Resize(fyne.NewSize(850, 500))
	q := newTestQueue(w, a.Preferences(), nil, nil, nil, i18n.New(i18n.German))
	q.showError("Datei nicht abspielbar: %w", errLocalFile)
	if q.errors.active == nil || w.Canvas().Overlays().Top() == nil {
		t.Fatal("expected a modal error")
	}
	if !q.errors.handleKey(&fyne.KeyEvent{Name: fyne.KeySpace}) || q.errors.active == nil {
		t.Fatal("Space without a focused button must not restart playback")
	}
	if !q.errors.handleKey(&fyne.KeyEvent{Name: fyne.KeyEscape}) || q.errors.active != nil || w.Canvas().Overlays().Top() != nil {
		t.Fatal("Escape should remove the modal and clear its reference")
	}
}

func TestSharedErrorsReplaceOtherSourcesButRespectTopOverlay(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("errors")
	loc := i18n.New(i18n.English)
	dialogs := &errorDialogs{window: w, tr: loc.T}
	q := newQueue(w, a.Preferences(), nil, nil, nil, loc, dialogs)
	e := newEffects(w, a.Preferences(), loc.T, nil, dialogs)
	q.showError("Datei nicht abspielbar: %w", errors.New("bad song"))
	first := dialogs.active
	e.showPackError(e.window, "/packs/broken.zip", errors.New("bad zip"))
	second := dialogs.active
	top := w.Canvas().Overlays().Top()
	if first == nil || second == nil || second == first || top != second.overlay {
		t.Fatal("pack error must replace the active file error")
	}
	cap := widget.NewPopUp(widget.NewLabel("above"), w.Canvas())
	cap.Show()
	event := &fyne.KeyEvent{Name: fyne.KeyEscape}
	if dialogs.handleKey(event) || dialogs.active != second {
		t.Fatal("error handler should not consume keys from an unrelated top overlay")
	}
	cap.Hide()
	if !dialogs.handleKey(event) || dialogs.active != nil || w.Canvas().Overlays().Top() != nil {
		t.Fatal("escape should dismiss the active error without leaving the prior one behind")
	}
}
