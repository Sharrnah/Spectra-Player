package nativevisual

import (
	"fmt"
	"image"
	"math"
	"math/rand/v2"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"example.local/spectra-player/internal/audiolink"
	"example.local/spectra-player/internal/player"
	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"
)

const Width, Height = 800, 450

// EffectError describes a rejected shader. Active is nonempty only when a
// previous effect in the same pack is still visible.
type EffectError struct {
	Pack              uint64
	Requested, Active string
	Cause             error
}

func (e *EffectError) Error() string { return fmt.Sprintf("%s: %v", e.Requested, e.Cause) }
func (e *EffectError) Unwrap() error { return e.Cause }

// Frame carries the pack that produced it so a buffered frame cannot be
// presented after the user has switched packs.
type Frame struct {
	Pack  uint64
	Image *image.RGBA
}

type Renderer struct {
	suspended  atomic.Bool
	context    *glfw.Window
	frames     chan Frame
	errors     chan error
	stop       chan struct{}
	done       chan struct{}
	once       sync.Once
	gain       atomic.Uint64
	preset     atomic.Pointer[effect]
	transition atomic.Uint32
	quality    atomic.Uint32
}

// New requires an initialized GLFW runtime, and must run on the GLFW main thread.
func New(snapshot func() player.Snapshot) (*Renderer, error) {
	glfw.DefaultWindowHints()
	defer glfw.DefaultWindowHints()
	glfw.WindowHint(glfw.Visible, glfw.False)
	glfw.WindowHint(glfw.ContextVersionMajor, 3)
	glfw.WindowHint(glfw.ContextVersionMinor, 3)
	glfw.WindowHint(glfw.OpenGLProfile, glfw.OpenGLCoreProfile)
	glfw.WindowHint(glfw.OpenGLForwardCompatible, glfw.True)
	context, err := glfw.CreateWindow(32, 32, "Spectra offscreen", nil, nil)
	if err != nil {
		return nil, err
	}

	r := &Renderer{context: context, frames: make(chan Frame, 1), errors: make(chan error, 1), stop: make(chan struct{}), done: make(chan struct{})}
	r.SetGain(1.25)
	go r.loop(snapshot)
	return r, nil
}

func (r *Renderer) SetSuspended(s bool) { r.suspended.Store(s) }

func (r *Renderer) Frames() <-chan Frame           { return r.frames }
func (r *Renderer) Errors() <-chan error           { return r.errors }
func (r *Renderer) SetGain(g float64)              { r.gain.Store(math.Float64bits(g)) }
func (r *Renderer) SetTransition(style Transition) { r.transition.Store(uint32(style)) }

func (r *Renderer) SetQuality(q Quality) { r.quality.Store(uint32(q.Validated())) }

// ShowLevels must be called explicitly after establishing that no pack is
// configured. New never queues a provisional shader.
func (r *Renderer) ShowLevels() { r.preset.Store(&audioLevels) }

func (r *Renderer) SetShader(pack uint64, name, source string, simulationPNG []byte) {
	r.preset.Store(&effect{pack: pack, name: name, shader: source, simulationPNG: simulationPNG})
}

// SetShaderWithPackTransition permits dissolving from the last rendered pack
// only after the new shader compiles. The no-pack meter is never a fade source.
func (r *Renderer) SetShaderWithPackTransition(pack uint64, name, source string, simulationPNG []byte) {
	r.preset.Store(&effect{pack: pack, name: name, shader: source, simulationPNG: simulationPNG, crossPack: true})
}

// Close must run on the same thread that created the context.
func (r *Renderer) Close() {
	r.once.Do(func() {
		close(r.stop)
		<-r.done
		r.context.Destroy()
	})
}

func (r *Renderer) loop(snapshot func() player.Snapshot) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(r.done)

	r.context.MakeContextCurrent()
	defer glfw.DetachCurrentContext()

	if err := gl.Init(); err != nil {
		r.errors <- err
		return
	}
	var selected, active *effect
	var scene *scene
	defer func() {
		if scene != nil {
			scene.close()
		}
	}()

	tick := time.NewTicker(time.Second / 30)
	defer tick.Stop()
	var previous player.Snapshot
	var lastGain float64
	var lastFrame *image.RGBA
	var fade dissolve
	lastTransition := Cut
	applied := Standard
	lastRequest := Standard
	first := true
	for {
		select {
		case <-r.stop:
			return
		case <-tick.C:
		}
		if r.suspended.Load() {
			first = true
			continue
		}
		state := snapshot()
		gain := math.Float64frombits(r.gain.Load())
		if requested := r.preset.Load(); requested != nil && requested != selected {
			selected = requested
			samePack := active != nil && active.pack == requested.pack
			crossPack := requested.crossPack && active != nil && active.pack != 0 && requested.pack != 0
			if !samePack && !crossPack && scene != nil {
				scene.close()
				scene, active, lastFrame, fade = nil, nil, nil, dissolve{}
			}
			next, err := newSceneAt(*requested, applied)
			if r.preset.Load() != requested {
				if next != nil {
					next.close()
				}
				continue
			}
			if err != nil {
				if crossPack && !samePack && scene != nil {
					scene.close()
					scene, active, lastFrame, fade = nil, nil, nil, dissolve{}
				}
				if requested.pack == 0 {
					r.reportError(err)
				} else {
					var activeName string
					if active != nil {
						activeName = active.name
					}
					r.reportError(&EffectError{Pack: requested.pack, Requested: requested.name, Active: activeName, Cause: err})
				}
			} else {
				if scene != nil {
					scene.close()
				}
				scene, active = next, requested
				if lastFrame != nil && (samePack || crossPack) {
					lastTransition = Transition(r.transition.Load()).resolve(lastTransition, rand.IntN)
					fade = dissolve{from: lastFrame, style: lastTransition}
				}
				first = true
			}
		}
		if scene == nil {
			continue
		}
		// Resize the target, not the shader: uniforms, simulation textures and
		// the audio clock survive. Never blend images of two different sizes.
		if q := Quality(r.quality.Load()).Validated(); q != lastRequest {
			lastRequest = q
			if err := scene.resize(q.size()); err != nil {
				r.reportError(&QualityError{Requested: q, Active: applied, Cause: err})
			} else {
				applied, lastFrame, fade, first = q, nil, dissolve{}, true
			}
		}
		if !first && fade.from == nil && state == previous && gain == lastGain {
			continue
		}
		first, previous, lastGain = false, state, gain
		frame := scene.render(state, gain)
		now := time.Now()
		if fade.from != nil && fade.started.IsZero() {
			fade.started = now
		}
		fade.blend(frame, now)
		lastFrame = frame
		select {
		case <-r.frames:
		default:
		}
		select {
		case r.frames <- Frame{Pack: active.pack, Image: frame}:
		case <-r.stop:
			return
		}
	}
}

func (r *Renderer) reportError(err error) {
	// Keep the newest failure if the UI has not yet drained the previous one.
	select {
	case r.errors <- err:
	default:
		select {
		case <-r.errors:
		default:
		}
		select {
		case r.errors <- err:
		default:
		}
	}
}

type scene struct {
	program, vao, fbo, buffer                         uint32
	size                                              image.Point
	flipRow                                           []byte
	uniforms                                          map[string]int32
	historyUniform, historyFraction, historyAvailable int32
	packShader                                        bool
	dftTexture                                        uint32
	dftSampler                                        int32
	simulationTexture                                 uint32
	simulationSampler                                 int32
}

func newScene(preset effect) (*scene, error) { return newSceneAt(preset, Standard) }

func newSceneAt(preset effect, quality Quality) (*scene, error) {
	const vertex = `#version 330 core
const vec2 p[3]=vec2[](vec2(-1,-1),vec2(3,-1),vec2(-1,3));
void main(){gl_Position=vec4(p[gl_VertexID],0,1);}`
	fragment := strings.NewReplacer(
		"#version 300 es", "#version 330 core",
		"precision highp float;", "",
		"precision highp int;", "",
	).Replace(preset.shader)
	v, err := compile(gl.VERTEX_SHADER, vertex)
	if err != nil {
		return nil, err
	}
	defer gl.DeleteShader(v)
	f, err := compile(gl.FRAGMENT_SHADER, fragment)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", preset.name, err)
	}
	defer gl.DeleteShader(f)

	s := &scene{packShader: preset.pack != 0, program: gl.CreateProgram(), uniforms: make(map[string]int32)}
	gl.AttachShader(s.program, v)
	gl.AttachShader(s.program, f)
	gl.LinkProgram(s.program)
	var linked int32
	gl.GetProgramiv(s.program, gl.LINK_STATUS, &linked)
	if linked == gl.FALSE {
		var n int32
		gl.GetProgramiv(s.program, gl.INFO_LOG_LENGTH, &n)
		log := strings.Repeat("\x00", max(1, int(n)))
		gl.GetProgramInfoLog(s.program, n, nil, gl.Str(log))
		s.close()
		return nil, fmt.Errorf("OpenGL program link error: %s", strings.TrimRight(log, "\x00"))
	}

	for _, n := range []string{"iResolution", "iTime", "iBeat", "iBeatPhase", "iBeatCount", "iBass", "iMid", "iHigh", "svjReactivity", "wkSustainLevel", "wkTrailLevels"} {
		s.uniforms[n] = gl.GetUniformLocation(s.program, gl.Str(n+"\x00"))
	}
	gl.GenVertexArrays(1, &s.vao)
	if err := s.resize(quality.size()); err != nil {
		s.close()
		return nil, err
	}
	gl.BindVertexArray(s.vao)
	gl.UseProgram(s.program)
	s.historyUniform = gl.GetUniformLocation(s.program, gl.Str("svjBandHistory[0]\x00"))
	s.historyFraction = gl.GetUniformLocation(s.program, gl.Str("svjBandHistoryFraction\x00"))
	s.historyAvailable = gl.GetUniformLocation(s.program, gl.Str("svjAudioLink\x00"))
	s.dftSampler = gl.GetUniformLocation(s.program, gl.Str("svjDFT\x00"))
	if s.dftSampler >= 0 {
		gl.GenTextures(1, &s.dftTexture)
		gl.ActiveTexture(gl.TEXTURE1)
		gl.BindTexture(gl.TEXTURE_2D, s.dftTexture)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
		gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA32F, audiolink.Width, 2, 0, gl.RGBA, gl.FLOAT, nil)
		gl.Uniform1i(s.dftSampler, 1)
	}
	if len(preset.simulationPNG) > 0 {
		s.simulationSampler = gl.GetUniformLocation(s.program, gl.Str("_AFSimData\x00"))
		s.simulationTexture, err = uploadSimulation(preset.simulationPNG)
		if err != nil {
			s.close()
			return nil, err
		}
	}
	return s, nil
}

// QualityError is nonfatal: the current render target is still intact.
type QualityError struct {
	Requested, Active Quality
	Cause             error
}

func (e *QualityError) Error() string { return fmt.Sprintf("render at %dp: %v", e.Requested, e.Cause) }
func (e *QualityError) Unwrap() error { return e.Cause }

// Allocate and validate a replacement before releasing the live target.
func (s *scene) resize(size image.Point) error {
	if s.size == size {
		return nil
	}
	var fbo, buffer uint32
	gl.GenFramebuffers(1, &fbo)
	gl.GenRenderbuffers(1, &buffer)
	gl.BindFramebuffer(gl.FRAMEBUFFER, fbo)
	gl.BindRenderbuffer(gl.RENDERBUFFER, buffer)
	gl.RenderbufferStorage(gl.RENDERBUFFER, gl.RGBA8, int32(size.X), int32(size.Y))
	gl.FramebufferRenderbuffer(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.RENDERBUFFER, buffer)
	if status := gl.CheckFramebufferStatus(gl.FRAMEBUFFER); status != gl.FRAMEBUFFER_COMPLETE {
		gl.DeleteFramebuffers(1, &fbo)
		gl.DeleteRenderbuffers(1, &buffer)
		gl.BindFramebuffer(gl.FRAMEBUFFER, s.fbo)
		return fmt.Errorf("incomplete %dx%d OpenGL framebuffer (0x%x)", size.X, size.Y, status)
	}
	gl.DeleteFramebuffers(1, &s.fbo)
	gl.DeleteRenderbuffers(1, &s.buffer)
	s.fbo, s.buffer, s.size = fbo, buffer, size
	s.flipRow = make([]byte, size.X*4)
	return nil
}

func compile(kind uint32, code string) (uint32, error) {
	sh := gl.CreateShader(kind)
	parts, free := gl.Strs(code + "\x00")
	gl.ShaderSource(sh, 1, parts, nil)
	free()
	gl.CompileShader(sh)
	var result int32
	gl.GetShaderiv(sh, gl.COMPILE_STATUS, &result)
	if result == gl.TRUE {
		return sh, nil
	}
	var n int32
	gl.GetShaderiv(sh, gl.INFO_LOG_LENGTH, &n)
	log := strings.Repeat("\x00", max(1, int(n)))
	gl.GetShaderInfoLog(sh, n, nil, gl.Str(log))
	gl.DeleteShader(sh)
	return 0, fmt.Errorf("Shader compile error: %s", strings.TrimRight(log, "\x00"))
}

func (s *scene) render(state player.Snapshot, gain float64) *image.RGBA {
	set := func(key string, value float64) { gl.Uniform1f(s.uniforms[key], float32(value)) }
	signal := func(value float64) float64 { return min(value*gain, 1.5) }
	gl.BindFramebuffer(gl.FRAMEBUFFER, s.fbo)
	gl.BindVertexArray(s.vao)
	gl.UseProgram(s.program)
	gl.Viewport(0, 0, int32(s.size.X), int32(s.size.Y))
	gl.ReadBuffer(gl.COLOR_ATTACHMENT0)
	gl.Uniform2f(s.uniforms["iResolution"], float32(s.size.X), float32(s.size.Y))
	set("iTime", state.VisualTime)
	beat, bass, mid, high := state.Beat, state.Bass, state.Mid, state.High
	if s.packShader {
		beat, bass, mid, high = state.AudioLink.Inputs()
	}
	set("iBeat", signal(beat))
	set("iBeatPhase", state.Phase)
	set("iBeatCount", float64(state.Count))
	set("iBass", signal(bass))
	set("iMid", signal(mid))
	set("iHigh", signal(high))
	set("svjReactivity", gain)
	set("wkSustainLevel", signal(mid))
	gl.Uniform3f(s.uniforms["wkTrailLevels"], float32(signal(beat)), float32(signal(bass)), float32(signal(high)))
	if s.historyUniform >= 0 || s.historyAvailable >= 0 {
		gl.Uniform1f(s.historyFraction, state.AudioLink.Fraction)
		if state.AudioLink.Ready {
			gl.Uniform1i(s.historyAvailable, 1)
		} else {
			gl.Uniform1i(s.historyAvailable, 0)
		}
		if s.historyUniform >= 0 {
			samples := state.AudioLink.History()
			gl.Uniform4fv(s.historyUniform, audiolink.Width, &samples[0][0])
		}
	}
	if s.dftTexture != 0 {
		gl.ActiveTexture(gl.TEXTURE1)
		gl.BindTexture(gl.TEXTURE_2D, s.dftTexture)
		// Isolate the upload from Snapshot (which also contains Go strings).
		spectrum := state.AudioLink.DFT
		gl.TexSubImage2D(gl.TEXTURE_2D, 0, 0, 0, audiolink.Width, 2, gl.RGBA, gl.FLOAT, gl.Ptr(&spectrum[0][0]))
	}
	if s.simulationTexture != 0 {
		gl.ActiveTexture(gl.TEXTURE0)
		gl.BindTexture(gl.TEXTURE_2D, s.simulationTexture)
		gl.Uniform1i(s.simulationSampler, 0)
	}
	gl.DrawArrays(gl.TRIANGLES, 0, 3)
	// The UI and transitions retain published images. Read directly into the
	// new immutable frame rather than keeping a second, full-size readback buffer.
	frame := image.NewRGBA(image.Rectangle{Max: s.size})
	gl.ReadPixels(0, 0, int32(s.size.X), int32(s.size.Y), gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(frame.Pix))
	for lo, hi := 0, len(frame.Pix)-frame.Stride; lo < hi; lo, hi = lo+frame.Stride, hi-frame.Stride {
		top, bottom := frame.Pix[lo:lo+frame.Stride], frame.Pix[hi:hi+frame.Stride]
		copy(s.flipRow, top)
		copy(top, bottom)
		copy(bottom, s.flipRow)
	}
	return frame
}

func (s *scene) close() {
	if s.dftTexture != 0 {
		gl.DeleteTextures(1, &s.dftTexture)
	}
	if s.simulationTexture != 0 {
		gl.DeleteTextures(1, &s.simulationTexture)
	}
	if s.program != 0 {
		gl.DeleteProgram(s.program)
	}
	if s.fbo != 0 {
		gl.DeleteFramebuffers(1, &s.fbo)
	}
	if s.buffer != 0 {
		gl.DeleteRenderbuffers(1, &s.buffer)
	}
	if s.vao != 0 {
		gl.DeleteVertexArrays(1, &s.vao)
	}
}
