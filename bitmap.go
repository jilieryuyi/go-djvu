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
	if b == nil || src == nil || b.W <= 0 || b.H <= 0 || src.W <= 0 || src.H <= 0 {
		return
	}

	// Clip in source coordinates first so each copied source byte contributes
	// to at most two destination bytes, regardless of horizontal alignment.
	sx0, sx1 := 0, src.W
	if dx < 0 {
		sx0 = -dx
	}
	if right := b.W - dx; sx1 > right {
		sx1 = right
	}
	if sx0 >= sx1 {
		return
	}

	sy0, sy1 := 0, src.H
	if dy < 0 {
		sy0 = -dy
	}
	if bottom := b.H - dy; sy1 > bottom {
		sy1 = bottom
	}
	if sy0 >= sy1 {
		return
	}

	srcStride, dstStride := src.RowStride(), b.RowStride()
	firstByte, lastByte := sx0/8, (sx1-1)/8
	for sy := sy0; sy < sy1; sy++ {
		srcRow := sy * srcStride
		dstRow := (dy + sy) * dstStride
		for sb := firstByte; sb <= lastByte; sb++ {
			v := src.Data[srcRow+sb]
			lo := 0
			if sb == firstByte {
				lo = sx0 & 7
			}
			hi := 8
			if sb == lastByte && sx1&7 != 0 {
				hi = sx1 & 7
			}
			v &= byte(0xff>>uint(lo)) & byte(0xff<<uint(8-hi))
			if v == 0 {
				continue
			}

			dstX := dx + sb*8 + lo
			dstByte, bitOffset := dstX/8, uint(dstX&7)
			dst.Data[dstRow+dstByte] |= v >> bitOffset
			if bitOffset != 0 && dstByte+1 < dstStride {
				dst.Data[dstRow+dstByte+1] |= v << (8 - bitOffset)
			}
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
