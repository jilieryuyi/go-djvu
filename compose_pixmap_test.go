package djvu

import (
	"image"
	"image/color"
	"testing"
)

func referencePixmapFromImage(img image.Image) *Pixmap {
	b := img.Bounds()
	pm := NewPixmap(b.Dx(), b.Dy(), 255, 255, 255, 255)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			pm.SetRGB(x-b.Min.X, y-b.Min.Y, byte(r>>8), byte(g>>8), byte(bl>>8))
		}
	}
	return pm
}

func TestPixmapFromImageFastPathsMatchGeneric(t *testing.T) {
	tests := []struct {
		name string
		img  image.Image
	}{
		{
			name: "RGBA with non-zero bounds",
			img: func() image.Image {
				img := image.NewRGBA(image.Rect(5, 7, 9, 10))
				for y := 7; y < 10; y++ {
					for x := 5; x < 9; x++ {
						img.SetRGBA(x, y, color.RGBA{R: uint8(20*x), G: uint8(15*y), B: uint8(x+y), A: uint8((x+y)*17)})
					}
				}
				return img
			}(),
		},
		{
			name: "NRGBA with non-zero bounds",
			img: func() image.Image {
				img := image.NewNRGBA(image.Rect(3, 4, 8, 7))
				for y := 4; y < 7; y++ {
					for x := 3; x < 8; x++ {
						img.SetNRGBA(x, y, color.NRGBA{R: uint8(19*x), G: uint8(13*y), B: uint8(x*y), A: uint8((x+y)*13)})
					}
				}
				return img
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pixmapFromImage(tt.img, tt.img.Bounds().Dx(), tt.img.Bounds().Dy())
			want := referencePixmapFromImage(tt.img)
			if got.W != want.W || got.H != want.H {
				t.Fatalf("dimensions = %dx%d, want %dx%d", got.W, got.H, want.W, want.H)
			}
			for i := range want.Data {
				if got.Data[i] != want.Data[i] {
					t.Fatalf("data[%d] = %d, want %d", i, got.Data[i], want.Data[i])
				}
			}
		})
	}
}
