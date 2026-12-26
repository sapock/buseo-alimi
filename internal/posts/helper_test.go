package posts

import (
	"bytes"
	"image"
	"image/png"
)

func testPNG() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 3, 3)))
	return b.Bytes()
}
