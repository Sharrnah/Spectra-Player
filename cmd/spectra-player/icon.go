package main

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

//go:embed icon.png
var appIconPNG []byte

var appIcon = fyne.NewStaticResource("spectra-player.png", appIconPNG)
