package main

import (
	"slices"
	"testing"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/videomedia"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestVisualPlaybackMenuFollowsActivePicture(t *testing.T) {
	tr := func(s string) string { return s }
	for _, tc := range []struct {
		name                      string
		video, picture, hasTracks bool
		want                      []string
	}{
		{name: "music", want: []string{"Vollbild", "|", "Effekt-Packs"}},
		{name: "video with both selectors", video: true, picture: true, hasTracks: true,
			want: []string{"Vollbild", "Zum Shader wechseln", "Tonspur", "Untertitel"}},
		{name: "video with no choices", video: true, picture: true,
			want: []string{"Vollbild", "Zum Shader wechseln"}},
		{name: "shaders with video soundtrack", video: true, hasTracks: true,
			want: []string{"Vollbild", "Zum Videobild wechseln", "Tonspur", "|", "Effekt-Packs"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := visualPlaybackItems([]*fyne.MenuItem{fyne.NewMenuItem("Vollbild", nil)}, tc.video, tc.picture, tr, func() {},
				func() *fyne.MenuItem {
					if !tc.video {
						t.Fatal("looked up audio tracks for music")
					}
					if tc.hasTracks {
						return fyne.NewMenuItem("Tonspur", nil)
					}
					return nil
				}, func() *fyne.MenuItem {
					if !tc.picture {
						t.Fatal("looked up subtitles when video is hidden")
					}
					if tc.hasTracks {
						return fyne.NewMenuItem("Untertitel", nil)
					}
					return nil
				}, func() []*fyne.MenuItem {
					if tc.picture {
						t.Fatal("built shader controls for video")
					}
					return []*fyne.MenuItem{fyne.NewMenuItem("Effekt-Packs", nil)}
				})
			var got []string
			for _, item := range items {
				if item.IsSeparator {
					got = append(got, "|")
				} else {
					got = append(got, item.Label)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("menu = %v; want %v", got, tc.want)
			}
		})
	}
}

func TestAudioTrackMenuSelectsExactStream(t *testing.T) {
	tr := func(s string) string { return s }
	chosen := -1
	choose := func(i int) { chosen = i }
	tracks := []videomedia.AudioTrack{{Index: 2, Title: "Original"}, {Index: 7, Language: "deu"}}
	if menu := audioTrackMenu(tracks[:1], 2, tr, choose); menu != nil {
		t.Fatal("one track should not add a selector")
	}
	menu := audioTrackMenu(tracks, 7, tr, choose)
	rows := menu.ChildMenu.Items
	if len(rows) != 2 || rows[0].Checked || !rows[1].Checked || rows[0].Label == rows[1].Label {
		t.Fatal("bad audio track menu labels/selection")
	}
	rows[0].Action()
	if chosen != 2 {
		t.Fatalf("selected ordinal instead of stream id: %d", chosen)
	}
}

func TestVisualPlaybackContextSwitchesPicture(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	tr := func(s string) string { return s }
	visuals := newVisualOutput(a, tr)
	t.Cleanup(visuals.closeWindow)
	showingVideo := true
	visuals.contextMenu = func(_ fyne.Window, fullscreen *fyne.MenuItem) *fyne.Menu {
		return fyne.NewMenu("Visuals", visualPlaybackItems([]*fyne.MenuItem{fullscreen}, true, showingVideo, tr,
			func() { showingVideo = !showingVideo },
			func() *fyne.MenuItem { return fyne.NewMenuItem("Tonspur", nil) },
			func() *fyne.MenuItem { return fyne.NewMenuItem("Untertitel", nil) },
			func() []*fyne.MenuItem { return []*fyne.MenuItem{fyne.NewMenuItem("Effekt-Packs", nil)} })...)
	}
	visuals.openWindow()
	canvas := visuals.window.Canvas()
	surface := canvas.Content().(*visualContext)
	open := func() *widget.PopUpMenu {
		t.Helper()
		test.TapSecondaryAt(surface, fyne.NewPos(30, 30))
		popup, ok := canvas.Focused().(*widget.PopUpMenu)
		if !ok {
			t.Fatal("right click did not open visual choices")
		}
		return popup
	}
	popup := open()
	// Fullscreen, picture toggle, soundtrack and subtitles; no shader controls.
	if len(popup.Items) != 4 {
		t.Fatalf("video popup has %d items", len(popup.Items))
	}
	toggle := popup.Items[1]
	test.TapCanvas(canvas, a.Driver().AbsolutePositionForObject(toggle).Add(fyne.NewPos(8, 8)))
	if showingVideo || canvas.Overlays().Top() != nil {
		t.Fatal("switch command did not leave video mode")
	}
	popup = open()
	// Fullscreen, picture toggle, soundtrack, separator, and shader controls.
	if len(popup.Items) != 5 {
		t.Fatalf("shader popup has %d items", len(popup.Items))
	}
}

func TestVisualWindowActionsFollowPicture(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	tr := i18n.New("en").T
	for _, tc := range []struct {
		video              bool
		window, fullscreen string
	}{
		{false, "Open visuals window", "Open visuals fullscreen"},
		{true, "Open video in a separate window", "Open video fullscreen"},
		{false, "Open visuals window", "Open visuals fullscreen"},
	} {
		var action string
		window, fullscreen := visualWindowItems(tc.video, tr, fyne.KeyModifierControl,
			func() { action = "window" }, func() { action = "fullscreen" })
		if useWindowMaximize {
			tc.fullscreen = "Open visuals maximized"
			if tc.video {
				tc.fullscreen = "Open video maximized"
			}
		}
		if window.Label != tc.window || fullscreen.Label != tc.fullscreen {
			t.Fatalf("unexpected menu labels: %q, %q", window.Label, fullscreen.Label)
		}
		shortcut, ok := window.Shortcut.(*desktop.CustomShortcut)
		if !ok || shortcut.KeyName != fyne.KeyF || shortcut.Modifier != fyne.KeyModifierControl|fyne.KeyModifierShift {
			t.Fatalf("open-window shortcut changed: %v", window.Shortcut)
		}
		window.Action()
		if action != "window" {
			t.Fatal("window action changed")
		}
		fullscreen.Action()
		if action != "fullscreen" {
			t.Fatal("fullscreen action changed")
		}
	}
}

func TestPlayerVisualsMenuOpensDetachedWindowInFullscreen(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)
	output := newVisualOutput(a, func(s string) string { return s })
	main := a.NewWindow("Player")
	t.Cleanup(main.Close)
	t.Cleanup(output.closeWindow)
	main.Resize(fyne.NewSize(800, 450))
	c := main.Canvas()
	open, fullscreen := visualWindowItems(true, output.tr, fyne.KeyModifierControl, output.openWindow, output.openFullscreen)
	surface := newVisualControls(main, output.main.content, func() *fyne.Menu {
		return fyne.NewMenu("Visuals", open, fullscreen)
	})
	main.SetContent(surface)
	surface.TappedSecondary(&fyne.PointEvent{AbsolutePosition: fyne.NewPos(100, 100)})
	popup, ok := c.Focused().(*widget.PopUpMenu)
	if !ok {
		t.Fatal("player visuals context menu did not open")
	}
	target := a.Driver().AbsolutePositionForObject(popup.Items[1]).Add(fyne.NewPos(8, 8))
	test.TapCanvas(c, target)
	if output.window == nil || !output.window.FullScreen() || c.Overlays().Top() != nil {
		t.Fatal("menu click must open fullscreen in the detached window and dismiss the player menu")
	}
}
