package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShrunk(t *testing.T) {
	t.Parallel()

	whole := image.NewRGBA(image.Rect(0, 0, 400, 100))
	for x := range 400 {
		for y := range 100 {
			shade := uint8(0)
			if x >= 200 {
				shade = 255
			}

			whole.Set(x, y, color.RGBA{R: shade, G: shade, B: shade, A: 255})
		}
	}

	small := shrunk(whole, 40)

	assert.Equal(t, image.Rect(0, 0, 40, 10), small.Bounds())

	dark, _, _, _ := small.At(5, 5).RGBA()
	light, _, _, _ := small.At(35, 5).RGBA()

	assert.Zero(t, dark)
	assert.EqualValues(t, 0xFFFF, light)
	assert.Same(t, whole, shrunk(whole, 400), "what is small enough stays as it is")
}

func TestThumbnail(t *testing.T) {
	t.Parallel()

	t.Run("a picture is read, no larger than it is shown", func(t *testing.T) {
		t.Parallel()

		var content bytes.Buffer

		require.NoError(t, png.Encode(&content, image.NewRGBA(image.Rect(0, 0, 3*pictureSide, pictureSide))))

		shown, err := thumbnail(content.Bytes())
		require.NoError(t, err)

		width, height := shown.Size()
		assert.InDelta(t, pictureSide, width, 0)
		assert.InDelta(t, pictureSide/3, height, 1)
	})

	t.Run("what is no picture is not shown", func(t *testing.T) {
		t.Parallel()

		_, err := thumbnail([]byte("hello"))

		assert.Error(t, err)
	})
}

func TestMimeTypeOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "image/png", mimeTypeOf("/home/ada/Holiday.PNG"))
	assert.Empty(t, mimeTypeOf("Makefile"))
}
