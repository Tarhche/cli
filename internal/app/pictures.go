package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

// Where a picture is: among the files of the library, by its uuid, or on
// this device, by its path.
const (
	libraryPicture = "library:"
	devicePicture  = "device:"
)

const (
	// pictureSide is how many pixels the longer side of a picture is kept
	// at: twice what is shown, for a screen of twice as many.
	pictureSide = 320

	// pictureArea is how many pixels a picture may have to be read at all.
	pictureArea = 64 << 20
)

var errPicture = errors.New("too large to be shown")

// picture reads the picture of source, as small as it is shown: the
// toolkit keeps every one it read.
func (a *app) picture(source string) (*fluidui.Bitmap, error) {
	if uuid, held := strings.CutPrefix(source, libraryPicture); held {
		content, err := a.library.Picture(a.ctx, uuid)
		if err != nil {
			return nil, err
		}

		return thumbnail(content)
	}

	content, err := os.ReadFile(strings.TrimPrefix(source, devicePicture))
	if err != nil {
		return nil, err
	}

	return thumbnail(content)
}

// thumbnail is a picture no larger than it is shown.
func thumbnail(content []byte) (*fluidui.Bitmap, error) {
	size, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return fluidui.DecodeBitmap(bytes.NewReader(content))
	}

	if size.Width*size.Height > pictureArea {
		return nil, errPicture
	}

	whole, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, err
	}

	return fluidui.NewBitmap(shrunk(whole, pictureSide))
}

// shrunk is a picture whose longer side is at most side pixels, each the
// mean of those it stands for.
func shrunk(whole image.Image, side int) image.Image {
	from := whole.Bounds()

	longer := max(from.Dx(), from.Dy())
	if longer <= side {
		return whole
	}

	width, height := max(1, from.Dx()*side/longer), max(1, from.Dy()*side/longer)
	small := image.NewRGBA64(image.Rect(0, 0, width, height))

	for y := range height {
		top, bottom := from.Min.Y+y*from.Dy()/height, from.Min.Y+(y+1)*from.Dy()/height

		for x := range width {
			left, right := from.Min.X+x*from.Dx()/width, from.Min.X+(x+1)*from.Dx()/width
			small.Set(x, y, mean(whole, image.Rect(left, top, max(left+1, right), max(top+1, bottom))))
		}
	}

	return small
}

// mean is the mean colour of part of a picture.
func mean(whole image.Image, part image.Rectangle) color.Color {
	var red, green, blue, alpha, count uint64

	for y := part.Min.Y; y < part.Max.Y; y++ {
		for x := part.Min.X; x < part.Max.X; x++ {
			r, g, b, a := whole.At(x, y).RGBA()
			red, green, blue, alpha = red+uint64(r), green+uint64(g), blue+uint64(b), alpha+uint64(a)
			count++
		}
	}

	return color.RGBA64{R: uint16(red / count), G: uint16(green / count), B: uint16(blue / count), A: uint16(alpha / count)}
}

// mimeTypeOf is the MIME type a file's name says, nothing when it says
// none.
func mimeTypeOf(name string) string {
	return mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
}
