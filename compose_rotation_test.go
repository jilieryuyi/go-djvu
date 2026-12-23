package djvu

import (
	"image"
	"testing"
)

func TestRotateRGBAOrientations(t *testing.T) {
	src := image.NewRGBA(image.Rect(10, 20, 13, 22))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			i := src.PixOffset(10+x, 20+y)
			src.Pix[i+0] = byte(10 + x)
			src.Pix[i+1] = byte(20 + y)
			src.Pix[i+2] = byte(30 + x + y)
			src.Pix[i+3] = 255
		}
	}

	tests := []struct {
		name string
		rotate func(*image.RGBA) *image.RGBA
		mapPoint func(x, y, w, h int) (int, int)
		width, height int
	}{
		{"180", rotate180, func(x, y, w, h int) (int, int) { return w - 1 - x, h - 1 - y }, 3, 2},
		{"cw90", rotateCW90, func(x, y, w, h int) (int, int) { return h - 1 - y, x }, 2, 3},
		{"ccw90", rotateCCW90, func(x, y, w, h int) (int, int) { return y, w - 1 - x }, 2, 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.rotate(src)
			if got.Bounds() != image.Rect(0, 0, tt.width, tt.height) {
				t.Fatalf("bounds = %v, want %v", got.Bounds(), image.Rect(0, 0, tt.width, tt.height))
			}
			for y := 0; y < 2; y++ {
				for x := 0; x < 3; x++ {
					dx, dy := tt.mapPoint(x, y, 3, 2)
					si := src.PixOffset(10+x, 20+y)
					gi := got.PixOffset(dx, dy)
					for channel := 0; channel < 4; channel++ {
						if got.Pix[gi+channel] != src.Pix[si+channel] {
							t.Fatalf("pixel (%d,%d) channel %d = %d, want %d", dx, dy, channel, got.Pix[gi+channel], src.Pix[si+channel])
						}
					}
				}
			}
		})
	}
}
