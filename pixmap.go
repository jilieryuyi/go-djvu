package djvu

import "image"

// Pixmap is an RGBA image (row-major, top-to-bottom). Alpha is always 255.
type Pixmap struct {
	W, H int
	// Data holds RGBA pixels, length W*H*4.
	Data []byte
}

// NewPixmap allocates a pixmap filled with the given RGBA color.
// Returns a zero pixmap when dimensions overflow or exceed 64 megapixels.
func NewPixmap(w, h int, r, g, b, a byte) *Pixmap {
	if w <= 0 || h <= 0 {
		return &Pixmap{}
	}
	pixels, ok := mulInt(w, h)
	if !ok || pixels > 64*1024*1024 {
		return &Pixmap{}
	}
	data := make([]byte, pixels*4)
	if r == 0 && g == 0 && b == 0 && a == 0 {
		// make already returns zeroed storage; avoid a redundant full-buffer pass.
	} else if r == g && g == b && b == a {
		for i := range data {
			data[i] = r
		}
	} else {
		for i := 0; i < pixels; i++ {
			off := i * 4
			data[off] = r
			data[off+1] = g
			data[off+2] = b
			data[off+3] = a
		}
	}
	return &Pixmap{W: w, H: h, Data: data}
}

// SetRGB sets pixel (x,y) to an opaque RGB value. Out-of-bounds writes are ignored.
func (p *Pixmap) SetRGB(x, y int, r, g, b byte) {
	if p == nil || x < 0 || y < 0 || x >= p.W || y >= p.H {
		return
	}
	idx := (y*p.W + x) * 4
	if idx+3 >= len(p.Data) {
		return
	}
	p.Data[idx] = r
	p.Data[idx+1] = g
	p.Data[idx+2] = b
	p.Data[idx+3] = 255
}

// ToRGBA returns an image.RGBA view of the pixmap (copies pixel data).
func (p *Pixmap) ToRGBA() *image.RGBA {
	if p == nil || p.W <= 0 || p.H <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 0, 0))
	}
	dst := image.NewRGBA(image.Rect(0, 0, p.W, p.H))
	copy(dst.Pix, p.Data)
	return dst
}

func mulInt(a, b int) (int, bool) {
	if a < 0 || b < 0 {
		return 0, false
	}
	if a == 0 || b == 0 {
		return 0, true
	}
	if a > (1<<30) || b > (1<<30) {
		return 0, false
	}
	return a * b, true
}
