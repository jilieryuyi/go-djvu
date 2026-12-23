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

	// Clip in source coordinates so each destination byte is assembled from
	// at most two source bytes, independent of either bitmap's bit alignment.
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
	firstDstByte := (dx + sx0) / 8
	lastDstByte := (dx + sx1 - 1) / 8
	for sy := sy0; sy < sy1; sy++ {
		srcRow := sy * srcStride
		dstRow := (dy + sy) * dstStride
		for db := firstDstByte; db <= lastDstByte; db++ {
			x0 := db * 8
			if clipped := dx + sx0; x0 < clipped {
				x0 = clipped
			}
			x1 := (db+1)*8
			if clipped := dx + sx1; x1 > clipped {
				x1 = clipped
			}

			srcX := x0 - dx
			sb, bitOffset := srcX/8, uint(srcX&7)
			v := src.Data[srcRow+sb] << bitOffset
			if bitOffset != 0 && sb+1 < srcStride {
				v |= src.Data[srcRow+sb+1] >> (8 - bitOffset)
			}

			dstOffset := uint(x0 - db*8)
			count := uint(x1 - x0)
			mask := byte(0xff >> dstOffset)
			mask &= byte(0xff << (8 - (dstOffset + count)))
			b.Data[dstRow+db] |= (v >> dstOffset) & mask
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
	if b.W <= 0 || b.H <= 0 {
		return out
	}

	stride := b.RowStride()
	lastMask := byte(0xff)
	if rem := b.W & 7; rem != 0 {
		lastMask = byte(0xff << (8 - rem))
	}

	// Expand packed rows horizontally and combine adjacent rows vertically.
	// MSB-first packing means neighboring bits cross byte boundaries in
	// opposite directions; mask the final partial byte to keep padding bits
	// from creating pixels outside the declared image width.
	for y := 0; y < b.H; y++ {
		row := y * stride
		for xByte := 0; xByte < stride; xByte++ {
			i := row + xByte
			v := b.Data[i]
			validMask := byte(0xff)
			if xByte == stride-1 {
				validMask = lastMask
			}
			v &= validMask

			expanded := v | (v >> 1) | (v << 1)
			if xByte > 0 {
				expanded |= (b.Data[i-1] & 1) << 7
			}
			if xByte+1 < stride {
				next := b.Data[i+1]
				if xByte+1 == stride-1 {
					next &= lastMask
				}
				expanded |= next >> 7
			}
			if y > 0 {
				expanded |= b.Data[i-stride] & validMask
			}
			if y+1 < b.H {
				expanded |= b.Data[i+stride] & validMask
			}
			out.Data[i] |= expanded & validMask
		}
	}
	return out
}
