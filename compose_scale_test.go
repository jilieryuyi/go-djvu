package djvu

import (
	"bytes"
	"image"
	"image/draw"
	"testing"

	xdraw "golang.org/x/image/draw"
)

func TestScalePixmapMatchesRGBAReference(t *testing.T) {
	src := NewPixmap(7, 5, 0, 0, 0, 255)
	for y := 0; y < src.H; y++ {
		for x := 0; x < src.W; x++ {
			i := (y*src.W + x) * 4
			src.Data[i] = byte(17*x + y)
			src.Data[i+1] = byte(11*y + x)
			src.Data[i+2] = byte(7*x + 13*y)
			src.Data[i+3] = 255
		}
	}

	const dw, dh = 4, 3
	want := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xdraw.BiLinear.Scale(want, want.Bounds(), src.ToRGBA(), image.Rect(0, 0, src.W, src.H), draw.Src, nil)

	got := scalePixmap(src, dw, dh)
	if got.W != dw || got.H != dh {
		t.Fatalf("dimensions = %dx%d, want %dx%d", got.W, got.H, dw, dh)
	}
	if !bytes.Equal(got.Data, want.Pix) {
		t.Fatal("scaled Pixmap differs from the RGBA reference")
	}
}

func TestScalePixmapSameSizeReturnsSource(t *testing.T) {
	src := NewPixmap(2, 3, 1, 2, 3, 255)
	if got := scalePixmap(src, 2, 3); got != src {
		t.Fatal("same-size scaling should return the original Pixmap")
	}
}
