package nativevisual

import _ "embed"

//go:embed levels.frag
var levels string

type effect struct {
	pack          uint64
	name, shader  string
	simulationPNG []byte
	crossPack     bool
}

// Pack zero is reserved for the neutral no-pack display.
var audioLevels = effect{name: "audio-levels", shader: levels}
