package djvu

import "testing"

func referenceBlit(dst *Bitmap, dx, dy int, src *Bitmap) {
	for y := 0; y < src.H; y++ {
		for x := 0; x < src.W; x++ {
			if !src.Get(x, y) {
				continue
			}
			tx, ty := dx+x, dy+y
			if tx >= 0 && tx < dst.W && ty >= 0 && ty < dst.H {
				dst.SetBlack(tx, ty)
			}
		}
	}
}

func TestBitmapBlitMatchesPixelReference(t *testing.T) {
	for _, dstWidth := range []int{1, 7, 8, 9, 17, 31} {
		for _, srcWidth := range []int{1, 3, 8, 11, 19} {
			for dx := -srcWidth - 1; dx <= dstWidth; dx++ {
				for dy := -2; dy <= 3; dy++ {
					got := NewBitmap(dstWidth, 5)
					want := NewBitmap(dstWidth, 5)
					src := NewBitmap(srcWidth, 4)
					for y := 0; y < src.H; y++ {
						for x := 0; x < src.W; x++ {
							if (x*7+y*11+x*y)%5 < 2 {
								src.SetBlack(x, y)
							}
						}
					}
					for y := 0; y < got.H; y++ {
						for x := 0; x < got.W; x++ {
							if (x+y*3)%7 == 0 {
								got.SetBlack(x, y)
								want.SetBlack(x, y)
							}
						}
					}

					got.Blit(dx, dy, src)
					referenceBlit(want, dx, dy, src)
					for y := 0; y < got.H; y++ {
						for x := 0; x < got.W; x++ {
							if got.Get(x, y) != want.Get(x, y) {
								t.Fatalf("dst=%dx%d src=%dx%d offset=(%d,%d) pixel=(%d,%d): got %v want %v",
									dstWidth, got.H, srcWidth, src.H, dx, dy, x, y, got.Get(x, y), want.Get(x, y))
							}
						}
					}
				}
			}
		}
	}
}

func TestBitmapBlitNilAndEmpty(t *testing.T) {
	var dst *Bitmap
	dst.Blit(0, 0, NewBitmap(1, 1))

	empty := NewBitmap(0, 0)
	target := NewBitmap(8, 2)
	target.Blit(0, 0, empty)
	target.Blit(0, 0, nil)
}
