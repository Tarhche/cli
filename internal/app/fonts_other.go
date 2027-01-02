//go:build !android

package app

import "github.com/wailsapp/wails/v3/pkg/fluidui/window"

// oneFace says that one face draws a text, whatever is written in it.
const oneFace = false

// setFaces leaves the window in FluidUI's own faces: what they lack is found
// among the system's fonts.
func setFaces(*window.View) {}
