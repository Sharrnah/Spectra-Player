//go:build nativevisual_gl

package nativevisual

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/spectrapack"
	"github.com/go-gl/glfw/v3.4/glfw"
)

func qualityTestRenderer(t *testing.T) *Renderer {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	if err := glfw.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(glfw.Terminate)
	r, err := New(func() player.Snapshot {
		return player.Snapshot{VisualTime: 3.25, Features: player.Features{Bass: .6, Mid: .45, High: .35}}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}
func qualityFrame(t *testing.T, r *Renderer, pack uint64, q Quality) *image.RGBA {
	t.Helper()
	limit := time.NewTimer(20 * time.Second)
	defer limit.Stop()
	for {
		select {
		case f := <-r.Frames():
			if f.Pack != pack {
				t.Fatalf("unexpected frame from pack %d", f.Pack)
			}
			if f.Image.Bounds().Size() == q.size() {
				return f.Image
			}
		case err := <-r.Errors():
			t.Fatal(err)
		case <-limit.C:
			t.Fatalf("no frame for pack %d at %dp", pack, q)
		}
	}
}

// An alternating single-pixel stripe cannot survive an upscale of an 800px
// image; the position checks also ensure iResolution and the readback orientation agree.
func TestGPUQualityChangesOnPausedScene(t *testing.T) {
	r := qualityTestRenderer(t)
	r.SetQuality(QHD)
	select {
	case <-r.Frames():
		t.Fatal("quality must not start a fallback effect")
	case <-time.After(100 * time.Millisecond):
	}
	const probe = "#version 330 core\nuniform vec2 iResolution; out vec4 c; void main(){c=vec4(gl_FragCoord.xy/iResolution,mod(floor(gl_FragCoord.x),2.),1.);}"
	r.SetShader(7, "probe", probe, nil)
	for _, q := range []Quality{QHD, HD, FullHD, Standard} {
		r.SetQuality(q)
		im := qualityFrame(t, r, 7, q)
		x, y := im.Bounds().Dx()/4, im.Bounds().Dy()/4
		c, d := im.RGBAAt(x, y), im.RGBAAt(x+1, y)
		if c.R < 63 || c.R > 65 || c.G < 190 || c.G > 192 || c.B != 0 || d.B != 255 || c.A != 255 {
			t.Fatalf("%dp: normalized position / one-pixel detail incorrect: %v %v", q, c, d)
		}
		t.Logf("%dp: %v, native 1px detail and orientation verified", q, im.Bounds().Size())
	}
	r.SetShaderWithPackTransition(8, "second", probe, nil)
	qualityFrame(t, r, 8, Standard)
	r.SetQuality(FullHD)
	qualityFrame(t, r, 8, FullHD)
	r.ShowLevels()
	qualityFrame(t, r, 0, FullHD)
}

func TestCaptureRealPackQuality(t *testing.T) {
	path := os.Getenv("SPECTRA_QUALITY_PACK")
	if path == "" {
		t.Skip("set SPECTRA_QUALITY_PACK to render a real Frostfenster pack")
	}
	p, err := spectrapack.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	r := qualityTestRenderer(t)
	for _, e := range p.Effects {
		if !strings.Contains(strings.ToLower(e.Name), "frostfenster") {
			continue
		}
		r.SetShader(21, e.Name, e.Source, e.SimulationPNG)
		for _, q := range []Quality{Standard, FullHD, QHD} {
			r.SetQuality(q)
			im := qualityFrame(t, r, 21, q)
			if out := os.Getenv("SPECTRA_QUALITY_CAPTURE_DIR"); out != "" {
				f, err := os.Create(filepath.Join(out, fmt.Sprintf("frostfenster-%dp.png", q)))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, im)
				closeErr := f.Close()
				if err != nil {
					t.Fatal(err)
				}
				if closeErr != nil {
					t.Fatal(closeErr)
				}
			}
		}
		return
	}
	t.Fatal("pack missing Frostfenster")
}
