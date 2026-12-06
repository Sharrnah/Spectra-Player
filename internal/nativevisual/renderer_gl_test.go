//go:build nativevisual_gl

package nativevisual

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/spectrapack"
	"github.com/go-gl/glfw/v3.4/glfw"
)

func TestUpdatedPacksOnOpenGL(t *testing.T) {
	tests := []struct{ env, capture string }{
		{"SPECTRA_TEST_PACK", ""},
		{"SPECTRA_TEST_PHASEFIELD", "Stellar Engine"},
		{"SPECTRA_TEST_WINTERLICHT", "Zuckerwerk"},
		{"SPECTRA_TEST_WUNDERKAMMER", "Abendflug"},
	}
	if os.Getenv(tests[0].env) == "" {
		t.Skip("set exact test packs to exercise their frame output")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := glfw.Init(); err != nil {
		t.Fatal(err)
	}
	defer glfw.Terminate()
	var count atomic.Uint64
	engine := player.New()
	defer engine.Close()
	if err := engine.Load(filepath.Join("..", "player", "testdata", "Orbit-Test.mp3")); err != nil {
		t.Fatal(err)
	}
	pcm := make([][2]float64, 1600)
	var lastTick uint64
	r, err := New(func() player.Snapshot {
		tick := count.Load()
		if tick != lastTick {
			engine.Stream(pcm)
			lastTick = tick
		}
		return engine.Snapshot()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var scope uint64
	for _, spec := range tests {
		pack, err := spectrapack.Open(os.Getenv(spec.env))
		if err != nil || pack.Skipped != 0 {
			t.Fatalf("%s: %v, %d skipped", spec.env, err, pack.Skipped)
		}
		for _, effect := range pack.Effects {
			t.Run(pack.Name+"/"+effect.Name, func(t *testing.T) {
				scope++
				count.Store(scope)
				r.SetShader(scope, effect.Name, effect.Source, effect.SimulationPNG)
				timer := time.NewTimer(15 * time.Second)
				defer timer.Stop()
				for {
					select {
					case err := <-r.Errors():
						t.Fatal(err)
					case frame := <-r.Frames():
						if frame.Pack != scope {
							continue
						}
						if pixel := frame.Image.RGBAAt(Width/2, Height/2); pixel.A != 255 {
							t.Fatalf("frame was not rendered: %v", pixel)
						}
						if output := os.Getenv("SPECTRA_TEST_CAPTURE_DIR"); output != "" && effect.Name == spec.capture {
							file, err := os.Create(filepath.Join(output, pack.Name+".png"))
							if err != nil {
								t.Fatal(err)
							}
							if err := png.Encode(file, frame.Image); err != nil {
								_ = file.Close()
								t.Fatal(err)
							}
							if err := file.Close(); err != nil {
								t.Fatal(err)
							}
						}
						return
					case <-timer.C:
						t.Fatal("no frame from selected effect")
					}
				}
			})
		}
	}
}

func TestNativeStartupAndPackFailure(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := glfw.Init(); err != nil {
		t.Fatal(err)
	}
	defer glfw.Terminate()

	var position atomic.Uint64
	r, err := New(func() player.Snapshot {
		return player.Snapshot{VisualTime: float64(position.Load()), Features: player.Features{Bass: 0.8, Mid: 0.6, High: 0.4}}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	waitFrame := func(scope uint64) Frame {
		t.Helper()
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		for {
			select {
			case frame := <-r.Frames():
				if frame.Pack == scope {
					return frame
				}
			case err := <-r.Errors():
				t.Fatal(err)
			case <-timer.C:
				t.Fatalf("no frame for pack %d", scope)
			}
		}
	}
	waitFailure := func(pack uint64, active string) {
		t.Helper()
		select {
		case err := <-r.Errors():
			if fail, ok := err.(*EffectError); !ok || fail.Pack != pack || fail.Active != active {
				t.Fatalf("expected failure in pack %d, active %q: %#v", pack, active, err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no shader failure reported")
		}
	}

	select {
	case frame := <-r.Frames():
		t.Fatalf("unsolicited startup frame from pack %d", frame.Pack)
	case err := <-r.Errors():
		t.Fatal(err)
	case <-time.After(150 * time.Millisecond):
	}
	const red = "#version 330 core\nout vec4 color;\nvoid main(){color=vec4(1,0,0,1);}"
	const blue = "#version 330 core\nout vec4 color;\nvoid main(){color=vec4(0,0,1,1);}"
	r.SetShader(1, "red", red, nil)
	first := waitFrame(1)
	if got := first.Image.RGBAAt(10, 10); got != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("first pack frame mixed another shader: %v", got)
	}
	r.SetShader(1, "invalid", "invalid", nil)
	waitFailure(1, "red")
	position.Store(1)
	if got := waitFrame(1).Image.RGBAAt(10, 10); got.R != 255 {
		t.Fatalf("same-pack fallback changed active shader: %v", got)
	}

	r.SetShader(2, "invalid", "invalid", nil)
	waitFailure(2, "")
	position.Store(2)
	select {
	case frame := <-r.Frames():
		t.Fatalf("previous pack rendered after failure in a new pack: %d", frame.Pack)
	case <-time.After(150 * time.Millisecond):
	}
	r.SetShader(2, "blue", blue, nil)
	if got := waitFrame(2).Image.RGBAAt(10, 10); got != (color.RGBA{B: 255, A: 255}) {
		t.Fatalf("pack switch mixed an old shader: %v", got)
	}

	r.SetTransition(Dissolve)
	r.SetShaderWithPackTransition(3, "red", red, nil)
	if got := waitFrame(3).Image.RGBAAt(10, 10); got != (color.RGBA{B: 255, A: 255}) {
		t.Fatalf("cross-pack transition should initially blend from the outgoing visual: %v", got)
	}
	sawBlend, sawTarget := false, false
	deadline := time.Now().Add(2 * time.Second)
	for !sawTarget && time.Now().Before(deadline) {
		got := waitFrame(3).Image.RGBAAt(10, 10)
		sawBlend = sawBlend || (got.R > 0 && got.B > 0)
		sawTarget = got == (color.RGBA{R: 255, A: 255})
	}
	if !sawBlend || !sawTarget {
		t.Fatalf("cross-pack transition did not blend and settle: mixed %v, target %v", sawBlend, sawTarget)
	}

	r.SetShaderWithPackTransition(4, "invalid", "invalid", nil)
	waitFailure(4, "")
	position.Store(3)
	select {
	case frame := <-r.Frames():
		t.Fatalf("previous pack leaked on a failed cross-pack transition: %d", frame.Pack)
	case <-time.After(150 * time.Millisecond):
	}

	r.ShowLevels()
	bars := waitFrame(0)
	if got, bg := bars.Image.RGBAAt(400, 250), bars.Image.RGBAAt(10, 10); got == bg || got.B <= got.R {
		t.Fatalf("expected neutral audio bar against dark background: %v on %v", got, bg)
	}
}
