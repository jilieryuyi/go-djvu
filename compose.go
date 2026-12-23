package djvu

import (
	"image"
	"image/color"
	"image/draw"

	xdraw "golang.org/x/image/draw"
)

// Compose renders the page to an RGBA image at native INFO resolution (pre-rotation).
func (p *Page) Compose() (image.Image, error) {
	if p == nil {
		return nil, ErrParameterRequired
	}
	w, h := p.Info.Width, p.Info.Height
	if err := checkRasterSize(w, h); err != nil {
		return nil, err
	}

	bg, err := p.decodeBackground(w, h)
	if err != nil {
		return nil, err
	}
	fg, err := p.decodeForeground(w, h)
	if err != nil {
		return nil, err
	}
	mask, err := p.decodeMask()
	if err != nil {
		return nil, err
	}

	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if bg != nil {
		draw.Draw(dst, dst.Bounds(), bg.ToRGBA(), image.Point{}, draw.Src)
	} else {
		draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	}

	if mask == nil {
		if bg != nil {
			return applyRotation(dst, p.Info.Rotation), nil
		}
		// photo-only already handled via bg; if still nil, white page
		return applyRotation(dst, p.Info.Rotation), nil
	}

	fgPalette := FgbzPalette{}
	if c := p.findChunk("FGbz"); c != nil {
		fgPalette = ParseFgbz(c.Data)
	}

	mw, mh := mask.W, mask.H
	if mw <= 0 || mh <= 0 {
		return applyRotation(dst, p.Info.Rotation), nil
	}

	// Map destination coordinates to mask coordinates once. The mask is
	// commonly smaller than the page, so avoid division in the pixel loop.
	xMap := make([]int, w)
	if mw == w {
		for x := range xMap {
			xMap[x] = x
		}
	} else {
		for x := range xMap {
			xMap[x] = x * mw / w
		}
	}
	yMap := make([]int, h)
	if mh == h {
		for y := range yMap {
			yMap[y] = y
		}
	} else {
		for y := range yMap {
			yMap[y] = y * mh / h
		}
	}

	maskStride := mask.RowStride()
	fallbackR, fallbackG, fallbackB := byte(0), byte(0), byte(0)
	if fg == nil && len(fgPalette.Colors) > 0 {
		fallbackR, fallbackG, fallbackB = fgPalette.ColorAt(0)
	}
	for y, my := range yMap {
		if my < 0 || my >= mh {
			continue
		}
		maskRow := my * maskStride
		dstRow := y * dst.Stride
		fgRow := 0
		if fg != nil {
			fgRow = y * fg.W * 4
		}
		for x, mx := range xMap {
			if mx < 0 || mx >= mw {
				continue
			}
			maskByte := maskRow + mx/8
			if maskByte >= len(mask.Data) || mask.Data[maskByte]&(1<<uint(7-mx%8)) == 0 {
				continue
			}

			r, g, b := fallbackR, fallbackG, fallbackB
			if fg != nil {
				off := fgRow + x*4
				if off+2 < len(fg.Data) {
					r, g, b = fg.Data[off], fg.Data[off+1], fg.Data[off+2]
				}
			}
			i := dstRow + x*4
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = r, g, b, 255
		}
	}
	return applyRotation(dst, p.Info.Rotation), nil
}

func (p *Page) decodeBackground(pageW, pageH int) (*Pixmap, error) {
	chunks := p.findChunks("BG44")
	if len(chunks) == 0 {
		// JPEG background
		if c := p.findChunk("BGjp"); c != nil {
			img, err := decodeJPEGBytes(c.Data)
			if err != nil {
				return nil, err
			}
			return pixmapFromImage(img, pageW, pageH), nil
		}
		// photo forms
		for _, id := range []string{"BM44", "PM44"} {
			chunks = p.findChunks(id)
			if len(chunks) > 0 {
				break
			}
		}
	}
	if len(chunks) == 0 {
		return nil, nil
	}
	dec := NewIW44Decoder()
	for _, ch := range chunks {
		if err := dec.DecodeChunk(ch); err != nil {
			return nil, err
		}
	}
	pm, err := dec.Pixmap()
	if err != nil {
		return nil, err
	}
	if pm.W == pageW && pm.H == pageH {
		return pm, nil
	}
	return scalePixmap(pm, pageW, pageH), nil
}

func (p *Page) decodeForeground(pageW, pageH int) (*Pixmap, error) {
	chunks := p.findChunks("FG44")
	if len(chunks) == 0 {
		if c := p.findChunk("FGjp"); c != nil {
			img, err := decodeJPEGBytes(c.Data)
			if err != nil {
				return nil, err
			}
			return pixmapFromImage(img, pageW, pageH), nil
		}
		return nil, nil
	}
	dec := NewIW44Decoder()
	for _, ch := range chunks {
		if err := dec.DecodeChunk(ch); err != nil {
			return nil, err
		}
	}
	pm, err := dec.Pixmap()
	if err != nil {
		return nil, err
	}
	if pm.W == pageW && pm.H == pageH {
		return pm, nil
	}
	return scalePixmap(pm, pageW, pageH), nil
}

func (p *Page) decodeMask() (*Bitmap, error) {
	if c := p.findChunk("Sjbz"); c != nil {
		dict, err := p.pageDict()
		if err != nil {
			return nil, err
		}
		return DecodeJb2(c.Data, dict)
	}
	// Smmr (G4) not yet implemented
	return nil, nil
}

func scalePixmap(src *Pixmap, dw, dh int) *Pixmap {
	if src == nil || dw <= 0 || dh <= 0 {
		return src
	}
	if src.W == dw && src.H == dh {
		return src
	}
	// The scaler overwrites every destination pixel, so allocate zeroed storage
	// rather than pre-filling the entire buffer with opaque white.
	dst := NewPixmap(dw, dh, 0, 0, 0, 0)
	if dst.W == 0 || dst.H == 0 {
		return &Pixmap{}
	}
	// Pixmap stores tightly packed RGBA bytes, so expose its storage directly
	// to the scaler instead of allocating source and destination RGBA copies.
	srcImg := &image.RGBA{
		Pix:    src.Data,
		Stride: src.W * 4,
		Rect:   image.Rect(0, 0, src.W, src.H),
	}
	dstImg := &image.RGBA{
		Pix:    dst.Data,
		Stride: dw * 4,
		Rect:   image.Rect(0, 0, dw, dh),
	}
	xdraw.BiLinear.Scale(dstImg, dstImg.Bounds(), srcImg, srcImg.Bounds(), draw.Src, nil)
	return dst
}

func pixmapFromImage(img image.Image, dw, dh int) *Pixmap {
	b := img.Bounds()
	pm := NewPixmap(b.Dx(), b.Dy(), 255, 255, 255, 255)
	if pm.W == 0 || pm.H == 0 {
		return pm
	}

	switch src := img.(type) {
	case *image.RGBA:
		// RGBA stores premultiplied channels, matching the values returned by
		// Color.RGBA() in the generic path. Copy RGB and make the Pixmap opaque.
		for y := 0; y < b.Dy(); y++ {
			srcOff := src.PixOffset(b.Min.X, b.Min.Y+y)
			dstOff := y * pm.W * 4
			for x := 0; x < b.Dx(); x++ {
				si, di := srcOff+x*4, dstOff+x*4
				pm.Data[di], pm.Data[di+1], pm.Data[di+2], pm.Data[di+3] =
					src.Pix[si], src.Pix[si+1], src.Pix[si+2], 255
			}
		}
	case *image.NRGBA:
		// NRGBA is straight-alpha; Color.RGBA() premultiplies its channels.
		for y := 0; y < b.Dy(); y++ {
			srcOff := src.PixOffset(b.Min.X, b.Min.Y+y)
			dstOff := y * pm.W * 4
			for x := 0; x < b.Dx(); x++ {
				si, di := srcOff+x*4, dstOff+x*4
				a := uint32(src.Pix[si+3])
				// Match color.NRGBA.RGBA exactly: expand each 8-bit channel
				// to 16 bits before multiplying by alpha, then keep the high byte.
				pm.Data[di] = byte((uint32(src.Pix[si]) * 0x101 * a / 0xff) >> 8)
				pm.Data[di+1] = byte((uint32(src.Pix[si+1]) * 0x101 * a / 0xff) >> 8)
				pm.Data[di+2] = byte((uint32(src.Pix[si+2]) * 0x101 * a / 0xff) >> 8)
				pm.Data[di+3] = 255
			}
		}
	default:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				pm.SetRGB(x-b.Min.X, y-b.Min.Y, uint8(r>>8), uint8(g>>8), uint8(bl>>8))
			}
		}
	}
	if pm.W == dw && pm.H == dh {
		return pm
	}
	return scalePixmap(pm, dw, dh)
}

func applyRotation(src *image.RGBA, rot int) image.Image {
	switch rot {
	case Rotation180:
		return rotate180(src)
	case RotationCW:
		return rotateCW90(src)
	case RotationCCW:
		return rotateCCW90(src)
	default:
		return src
	}
}

func rotate180(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcOff := src.PixOffset(b.Min.X, b.Min.Y+y)
		dstOff := (h-1-y)*dst.Stride + (w-1)*4
		for x := 0; x < w; x++ {
			copy(dst.Pix[dstOff:dstOff+4], src.Pix[srcOff+x*4:srcOff+x*4+4])
			dstOff -= 4
		}
	}
	return dst
}

func rotateCW90(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		srcOff := src.PixOffset(b.Min.X, b.Min.Y+y)
		for x := 0; x < w; x++ {
			dstOff := x*dst.Stride + (h-1-y)*4
			copy(dst.Pix[dstOff:dstOff+4], src.Pix[srcOff+x*4:srcOff+x*4+4])
		}
	}
	return dst
}

func rotateCCW90(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		srcOff := src.PixOffset(b.Min.X, b.Min.Y+y)
		for x := 0; x < w; x++ {
			dstOff := (w-1-x)*dst.Stride + y*4
			copy(dst.Pix[dstOff:dstOff+4], src.Pix[srcOff+x*4:srcOff+x*4+4])
		}
	}
	return dst
}
