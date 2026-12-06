package spectrapack

import (
	"archive/zip"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
)

const maxSource = 512 << 10
const maxEntries = 3000
const maxArchive = 128 << 20

//go:embed common.frag
var common string

var (
	shaderName        = regexp.MustCompile(`(?m)^\s*Shader\s+"([^"\r\n]+)"`)
	commonInclude     = regexp.MustCompile(`(?m)^[\t ]*#include[\t ]+"[^"\r\n]*SpectraVJCommon\.cginc"[^\n]*\n`)
	unityFragment     = regexp.MustCompile(`(?m)^\s*(?:half|float|fixed)4\s+frag\s*\(`)
	renderFunction    = regexp.MustCompile(`(?m)\bfloat3\s+render\s*\(\s*float2\b`)
	additionalInclude = regexp.MustCompile(`(?m)^[\t ]*#\s*include\b`)
	matrixConstructor = regexp.MustCompile(`\bfloat2x2\s*\(`)
	saturateCall      = regexp.MustCompile(`\bsaturate\s*\(`)
	unityAudioSetup   = regexp.MustCompile(`(?m)^[\t ]*void\s+svjSelectPackInput\s*\(\s*\)\s*\{([^{}#]*)\}`)
	unityAudioCall    = regexp.MustCompile(`\bsvjSelectPackInput\s*\(`)
)

type Effect struct {
	Name, Source  string
	SimulationPNG []byte `json:"-"`
}
type Pack struct {
	Name    string
	Effects []Effect
	Skipped int
}
type index struct {
	Name    string `json:"name"`
	Effects []struct {
		Name   string `json:"name"`
		Shader string `json:"shader"`
	} `json:"effects"`
}

var errNotRegularPack = errors.New("Spectra pack must be a ZIP file or folder")

func Open(filename string) (Pack, error) {
	// Check before opening: opening a named pipe can wait indefinitely for
	// a writer, leaving a restore or import stuck in “Loading pack”.
	entry, err := os.Stat(filename)
	if err != nil {
		return Pack{}, err
	}
	if entry.IsDir() {
		return openFolder(filename)
	}
	if !entry.Mode().IsRegular() {
		return Pack{}, errNotRegularPack
	}
	f, err := os.Open(filename)
	if err != nil {
		return Pack{}, err
	}
	defer f.Close()
	meta, err := f.Stat()
	if err != nil {
		return Pack{}, err
	}
	if !meta.Mode().IsRegular() {
		return Pack{}, errNotRegularPack
	}
	if meta.Size() > maxArchive {
		return Pack{}, errors.New("ZIP exceeds 128 MiB")
	}
	z, err := zip.NewReader(f, meta.Size())
	if err != nil {
		return Pack{}, err
	}
	return parse(z)
}

func parse(z *zip.Reader) (Pack, error) {
	if len(z.File) > maxEntries {
		return Pack{}, errors.New("too many ZIP entries")
	}
	return parseEntries(zipEntries(z.File))
}

func parseEntries(entries []packEntry) (Pack, error) {
	var manifest index
	var packRoot string
	for _, f := range entries {
		found, ok := readManifest(f)
		if !ok {
			continue
		}
		if manifest.Name != "" {
			return Pack{}, errors.New("Only one Spectra pack can be loaded at a time")
		}
		manifest, packRoot = found, path.Dir(f.name)
	}
	if manifest.Name == "" {
		return Pack{}, errors.New("Spectra pack manifest not found")
	}
	if len(manifest.Effects) > 128 {
		return Pack{}, errors.New("pack exceeds 128 effects")
	}

	sources := make(map[string]string)
	var total int
	for _, f := range entries {
		if !strings.EqualFold(path.Ext(f.name), ".shader") || (packRoot != "." && !strings.HasPrefix(f.name, packRoot+"/")) {
			continue
		}
		if f.size > uint64(8*maxSource-total) {
			return Pack{}, errors.New("too much shader source in pack")
		}
		data, e := f.read(maxSource)
		if e != nil {
			continue
		}
		total += len(data)
		text := string(data)
		name := shaderName.FindStringSubmatch(text)
		if name != nil {
			if _, duplicate := sources[name[1]]; !duplicate {
				sources[name[1]] = text
			}
		}
	}
	result := Pack{Name: cleanLabel(manifest.Name)}
	for _, item := range manifest.Effects {
		label := cleanLabel(item.Name)
		if label == "" {
			result.Skipped++
			continue
		}
		var texture []byte
		if needsAbendflugTexture(item.Shader) {
			texture, _ = readAbendflugTexture(entries, packRoot)
		}
		source, ok := convertWithSimulation(sources[item.Shader], len(texture) > 0)
		if !ok {
			result.Skipped++
			continue
		}
		result.Effects = append(result.Effects, Effect{Name: label, Source: source, SimulationPNG: texture})
	}
	if len(result.Effects) == 0 {
		return Pack{}, fmt.Errorf("%s: no compatible Spectra shaders", result.Name)
	}
	return result, nil
}

func cleanLabel(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	return string(r[:min(len(r), 96)])
}

// A folder and a ZIP supply the same bounded files to the importer.
type packEntry struct {
	name string
	size uint64
	open func() (io.ReadCloser, error)
}

func validPackPath(name string) bool {
	return fs.ValidPath(name) && !strings.Contains(name, "\\")
}

func zipEntries(files []*zip.File) []packEntry {
	entries := make([]packEntry, 0, len(files))
	for _, f := range files {
		if validPackPath(f.Name) && f.Mode().IsRegular() {
			entries = append(entries, packEntry{f.Name, f.UncompressedSize64, f.Open})
		}
	}
	return entries
}

func (f packEntry) read(limit int) ([]byte, error) {
	if f.size > uint64(limit) {
		return nil, errors.New("oversized pack entry")
	}
	r, err := f.open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if len(b) > limit {
		return nil, errors.New("oversized pack entry")
	}
	return b, err
}

func readManifest(f packEntry) (index, bool) {
	var found index
	if !strings.EqualFold(path.Ext(f.name), ".json") {
		return found, false
	}
	body, err := f.read(maxSource)
	if err != nil || json.Unmarshal(body, &found) != nil {
		return found, false
	}
	return found, cleanLabel(found.Name) != "" && len(found.Effects) != 0
}

// HasFolderManifest distinguishes a dropped pack from a music directory. It
// stops at the first recognizable manifest; Open still validates the full pack.
func HasFolderManifest(filename string) bool {
	root, err := os.OpenRoot(filename)
	if err != nil {
		return false
	}
	defer root.Close()

	found := false
	_ = walkPackEntries(root.FS(), func(entry packEntry) bool {
		_, found = readManifest(entry)
		return !found
	})
	return found
}

func openFolder(filename string) (Pack, error) {
	// Bound both traversal and file reads to the chosen folder.
	root, err := os.OpenRoot(filename)
	if err != nil {
		return Pack{}, err
	}
	defer root.Close()

	var entries []packEntry
	err = walkPackEntries(root.FS(), func(entry packEntry) bool {
		entries = append(entries, entry)
		return true
	})
	if err != nil {
		return Pack{}, err
	}
	return parseEntries(entries)
}

func walkPackEntries(folder fs.FS, visit func(packEntry) bool) error {
	count := 0
	return fs.WalkDir(folder, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		count++
		if count > maxEntries {
			return errors.New("too many folder entries")
		}
		if !validPackPath(name) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(path.Ext(name))
		if !d.Type().IsRegular() || (ext != ".json" && ext != ".shader" && path.Base(name) != path.Base(abendflugTexture)) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() && !visit(packEntry{name, uint64(info.Size()), func() (io.ReadCloser, error) {
			return folder.Open(name)
		}}) {
			return fs.SkipAll
		}
		return nil
	})
}

const glue = `
#define ddx dFdx
#define ddy dFdy
float svjSaturate(float x){return clamp(x,0.,1.);}
vec2 svjSaturate(vec2 x){return clamp(x,0.,1.);}
vec3 svjSaturate(vec3 x){return clamp(x,0.,1.);}
vec4 svjSaturate(vec4 x){return clamp(x,0.,1.);}
`

// These packs contain the same render dialect used in Spectra's WebGL previews.
// Unity's outer ShaderLab/AudioLink pass is replaced, not executed.
func convert(source string) (string, bool) { return convertWithSimulation(source, false) }

func convertWithSimulation(source string, simulation bool) (string, bool) {
	start := commonInclude.FindStringIndex(source)
	if start == nil {
		return "", false
	}
	body := source[start[1]:]
	end := unityFragment.FindStringIndex(body)
	if end == nil {
		return "", false
	}
	fragment := body[end[0]:]
	body = body[:end[0]]
	var simulationPrelude string
	if strings.Contains(body, "sampler2D _AFSimData") {
		if !simulation {
			return "", false
		}
		const declaration = "sampler2D _AFSimData;"
		const unityTexture = "tex2Dlod(_AFSimData,float4(uv,0.,0.))"
		if strings.Count(body, declaration) != 1 || strings.Count(body, unityTexture) != 1 {
			return "", false
		}
		body = strings.NewReplacer(declaration, "uniform sampler2D _AFSimData;",
			unityTexture, "textureLod(_AFSimData, uv, 0.0)",
			"SVJ_Band(k+1,", "SVJ_Band(k+1u,").Replace(body)
		simulationPrelude = "#define SPECTRAVJ_COMMON_INCLUDED\n"
	}
	body, adapter, setup := adaptPackEffects(body, fragment)
	body = withoutUnityAudioSetup(body, fragment)
	if !renderFunction.MatchString(body) || additionalInclude.MatchString(body) {
		return "", false
	}
	body = matrixConstructor.ReplaceAllString(body, "mat2Rows(")
	body = saturateCall.ReplaceAllString(body, "svjSaturate(")
	return common + glue + simulationPrelude + adapter + "\n#line 1\n" + body + "\nvoid main(){svjInitPackInputs();" + setup + "svjColor=vec4(max(render(gl_FragCoord.xy),0.0),1.0);}\n", true
}

// This generated helper selects VRChat's AudioLink input. When compiling the
// portable render() body the host already supplies analyzed track audio.
func withoutUnityAudioSetup(body, fragment string) string {
	match := unityAudioSetup.FindStringSubmatchIndex(body)
	if match == nil || !unityAudioCall.MatchString(fragment) {
		return body
	}
	if !isPackAudioSelector(body[match[2]:match[3]]) || unityAudioCall.MatchString(body[:match[0]]) || unityAudioCall.MatchString(body[match[1]:]) {
		return body
	}
	// Keep diagnostic line numbers stable and leave all other shader code intact.
	return body[:match[0]] + strings.Repeat("\n", strings.Count(body[match[0]:match[1]], "\n")) + body[match[1]:]
}

// Compare the entire generated helper, not just its name or a few tokens.
// A user-authored function with additional side effects must not disappear.
func isPackAudioSelector(body string) bool {
	return strings.Join(strings.Fields(body), "") == strings.Join(strings.Fields(packAudioSelector), "")
}

const packAudioSelector = `
	if (svjAudioLink) return;
	bool driven = _UdonEsskaSpectraResolution.x > 0.0;
	if ((driven && _UdonEsskaSpectraAudioInput >= 1.5) || !AudioLinkIsAvailable()) return;
	svjAudioLink = true;
	float bass = SVJ_Band(0, 0);
	iBeat = min(bass * svjReactivity, 1.5);
	iBass = min((bass + SVJ_Band(1, 0) + SVJ_Band(2, 0) + SVJ_Band(3, 0)) * .25 * svjReactivity, 1.5);
	iMid = min((SVJ_Band(0, 1) + SVJ_Band(0, 2)) * .5 * svjReactivity, 1.5);
	iHigh = min(SVJ_Band(0, 3) * svjReactivity, 1.5);
`

var (
	bellVaryings = regexp.MustCompile(`(?m)^\s*#define\s+WL_VERTEX_MOTION\s+1\s*\n\s*static\s+float3\s+wlBellAngles,\s*wlClapperAngles;\s*struct\s+wlBellVaryings\s*\{[^{}]*\};`)
	bellVertex   = regexp.MustCompile(`(?m)^[	 ]*wlBellVaryings\s+wlBellVertex\s*\(appdata_img\s+\w+\)\s*\{[^{}]*\}`)
	// The pack's known per-fragment cache variables are ordinary GLSL globals,
	// initialized explicitly by the retained preparation functions.
	packStatic   = regexp.MustCompile(`(?m)^([	 ]*)static (float wkSustainLevel|float3 wkDelayedKick|float wxHistoryFraction);`)
	uintFloor    = regexp.MustCompile(`\(uint\)\s*floor\(([^()]*)\)`)
	audioClock   = regexp.MustCompile(`\b_Time\.y\b`)
	sustainDelay = regexp.MustCompile(`\bwkBandEnergy\(([0-9]+)\)`)
	glslReserved = regexp.MustCompile(`\bactive\b`)
	tapPlusOne   = regexp.MustCompile(`\b((?:SVJ_Band|wlBandsAt)\(index)\s*\+\s*1\b`)
)

func adaptPackEffects(body, fragment string) (output, adapter, setup string) {
	if strings.Contains(fragment, "frag (wlBellVaryings ") && bellVaryings.MatchString(body) && bellVertex.MatchString(body) {
		// The shader already contains a fragment-side gbMotion fallback.
		body = bellVaryings.ReplaceAllStringFunc(body, blankLines)
		body = bellVertex.ReplaceAllStringFunc(body, blankLines)
	}
	for _, hook := range []struct {
		name, fallback string
	}{
		{"wkPrepareSustain", "uniform float wkSustainLevel;\nfloat wkSustain(){return wkSustainLevel;}\n"},
		{"wkPrepareKickTrail", "uniform vec3 wkTrailLevels;\nvec3 wkKickTrail(){return wkTrailLevels;}\n"},
		{"wxPrepareHistory", ""},
		{"wxSelectMachineInput", ""},
	} {
		if strings.Contains(fragment, hook.name+"();") && strings.Contains(body, "void "+hook.name+"()") {
			setup += hook.name + "();"
		} else {
			adapter += hook.fallback
		}
	}
	body = packStatic.ReplaceAllString(body, "${1}${2};")
	body = uintFloor.ReplaceAllString(body, "uint(floor(${1}))")
	body = audioClock.ReplaceAllString(body, "iTime")
	body = tapPlusOne.ReplaceAllString(body, "${1}+1u")
	body = sustainDelay.ReplaceAllString(body, "wkBandEnergy(${1}u)")
	body = glslReserved.ReplaceAllString(body, "svjActive")
	return body, adapter, setup
}

func blankLines(body string) string {
	return strings.Repeat("\n", strings.Count(body, "\n"))
}
