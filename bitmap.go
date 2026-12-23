package djvu

import (
	"fmt"
)

// Bitmap is a 1-bit-per-pixel packed bilevel image.
//
// Pixels are packed 8-per-byte, MSB first within each byte.
// Each row is padded to a byte boundary.
// Pixel value 1 = black, 0 = white (PBM convention).
type Bitmap struct {
	W, H int
	// Data holds packed pixel data, row-major. Row stride = RowStride() bytes.
	Data []byte
}

// NewBitmap creates a new all-white (0) bitmap with the given width and height.
func NewBitmap(width, height int) *Bitmap {
	stride := computeRowStride(width)
	return &Bitmap{
		W:    width,
		H:    height,
		Data: make([]byte, stride*height),
	}
}

// RowStride returns bytes per row (each row padded to byte boundary).
func (b *Bitmap) RowStride() int {
	return computeRowStride(b.W)
}

func computeRowStride(width int) int {
	return (width + 7) / 8
}

// Get returns the pixel at (x, y). true means black (1).
func (b *Bitmap) Get(x, y int) bool {
	stride := b.RowStride()
	byteIdx := y*stride + x/8
	bitIdx := 7 - (x % 8)
	return (b.Data[byteIdx]>>bitIdx)&1 == 1
}

// Set sets the pixel at (x, y). val true means black (1).
func (b *Bitmap) Set(x, y int, val bool) {
	stride := b.RowStride()
	byteIdx := y*stride + x/8
	bitIdx := 7 - (x % 8)
	if val {
		b.Data[byteIdx] |= 1 << bitIdx
	} else {
		b.Data[byteIdx] &^= 1 << bitIdx
	}
}

// SetBlack ORs a black pixel at (x, y). Used for JB2 blit compositing.
func (b *Bitmap) SetBlack(x, y int) {
	stride := b.RowStride()
	byteIdx := y*stride + x/8
	bitIdx := 7 - (x % 8)
	b.Data[byteIdx] |= 1 << bitIdx
}

// Blit copies src onto b at offset (dx, dy) using OR compositing.
// Black pixels from src are painted onto the destination; white pixels are skipped.
// Pixels outside the destination bounds are clipped.
func (b *Bitmap) Blit(dx, dy int, src *Bitmap) {
	for y := 0; y < src.H; y++ {
		dstY := dy + y
		if dstY < 0 || dstY >= b.H {
			continue
		}
		for x := 0; x < src.W; x++ {
			if !src.Get(x, y) {
				continue
			}
			dstX := dx + x
			if dstX < 0 || dstX >= b.W {
				continue
			}
			b.SetBlack(dstX, dstY)
		}
	}
}

// ToPBM encodes the bitmap as PBM P4 format.
func (b *Bitmap) ToPBM() []byte {
	header := fmt.Sprintf("P4\n%d %d\n", b.W, b.H)
	stride := b.RowStride()
	out := make([]byte, 0, len(header)+stride*b.H)
	out = append(out, header...)
	for y := 0; y < b.H; y++ {
		rowStart := y * stride
		out = append(out, b.Data[rowStart:rowStart+stride]...)
	}
	return out
}

// Dilate returns a copy with each black pixel expanded to 4-connected neighbors.
func (b *Bitmap) Dilate() *Bitmap {
	out := &Bitmap{
		W:    b.W,
		H:    b.H,
		Data: append([]byte(nil), b.Data...),
	}
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			if !b.Get(x, y) {
				continue
			}
			if x > 0 {
				out.SetBlack(x-1, y)
			}
			if x+1 < b.W {
				out.SetBlack(x+1, y)
			}
			if y > 0 {
				out.SetBlack(x, y-1)
			}
			if y+1 < b.H {
				out.SetBlack(x, y+1)
			}
		}
	}
	return out
}
