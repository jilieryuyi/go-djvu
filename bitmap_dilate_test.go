package djvu

import (
	"bytes"
	"testing"
)

func referenceDilate(src *Bitmap) *Bitmap {
	out := &Bitmap{
		W:    src.W,
		H:    src.H,
		Data: append([]byte(nil), src.Data...),
	}
	for y := 0; y < src.H; y++ {
		for x := 0; x < src.W; x++ {
			if !src.Get(x, y) {
				continue
			}
			if x > 0 {
				out.SetBlack(x-1, y)
			}
			if x+1 < src.W {
				out.SetBlack(x+1, y)
			}
			if y > 0 {
				out.SetBlack(x, y-1)
			}
			if y+1 < src.H {
				out.SetBlack(x, y+1)
			}
		}
	}
	return out
}

func TestBitmapDilateMatchesPixelReference(t *testing.T) {
	for _, width := range []int{1, 7, 8, 9, 15, 16, 17, 31, 32, 33} {
		for _, height := range []int{1, 2, 5} {
			src := NewBitmap(width, height)
			for i := range src.Data {
				// Include set padding bits in partial final bytes. They must
				// remain unchanged but must not bleed into valid image pixels.
				src.Data[i] = byte(i*73 + width*19 + height*11)
			}
			before := append([]byte(nil), src.Data...)

			got := src.Dilate()
			want := referenceDilate(src)
			if got.W != want.W || got.H != want.H {
				t.Fatalf("dimensions = %dx%d, want %dx%d", got.W, got.H, want.W, want.H)
			}
			if !bytes.Equal(got.Data, want.Data) {
				t.Fatalf("dilation mismatch for %dx%d bitmap: got %08b want %08b", width, height, got.Data, want.Data)
			}
			if !bytes.Equal(src.Data, before) {
				t.Fatalf("Dilate modified its %dx%d source", width, height)
			}
			if len(got.Data) > 0 && &got.Data[0] == &src.Data[0] {
				t.Fatal("Dilate result aliases source storage")
			}
		}
	}
}

func TestBitmapDilateEmpty(t *testing.T) {
	for _, src := range []*Bitmap{
		NewBitmap(0, 0),
		NewBitmap(0, 3),
		NewBitmap(4, 0),
	} {
		got := src.Dilate()
		if got.W != src.W || got.H != src.H || len(got.Data) != len(src.Data) {
			t.Fatalf("empty dilation = %#v, want dimensions %dx%d and %d bytes", got, src.W, src.H, len(src.Data))
		}
	}
}
