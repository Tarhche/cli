package app

import (
	_ "embed"

	"github.com/wailsapp/wails/v3/pkg/fluidui/window"
)

// The faces an Android app is drawn in: FluidUI's own, with the letters of
// Persian and Arabic (scripts/fonts.py). Elsewhere what a face lacks is found
// among the system's fonts, which Wails cannot read on Android.
var (
	//go:embed fonts/text.ttf
	textFace []byte

	//go:embed fonts/mono.ttf
	monoFace []byte

	//go:embed fonts/mono-bold.ttf
	monoBoldFace []byte
)

// oneFace says that one face draws a text, whatever is written in it.
const oneFace = true

// setFaces draws the window in faces that hold every letter it may show.
func setFaces(v *window.View) {
	v.FontData, v.MonoFontData, v.MonoBoldFontData = textFace, monoFace, monoBoldFace
}
