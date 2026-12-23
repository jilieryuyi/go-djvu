package djvu

import (
	"encoding/binary"
	"errors"
	"image"
)

// IW44 decoding errors.
var (
	ErrIW44Truncated         = errors.New("IW44 stream is truncated")
	ErrIW44Invalid           = errors.New("IW44 stream contains invalid data")
	ErrIW44ChunkTooShort     = errors.New("IW44 chunk is too short")
	ErrIW44HeaderTooShort    = errors.New("IW44 first chunk header too short (need ≥ 9 bytes)")
	ErrIW44ZeroDimension     = errors.New("IW44 image has zero dimension")
	ErrIW44ImageTooLarge     = errors.New("IW44 image dimensions too large")
	ErrIW44MissingFirstChunk = errors.New("IW44 subsequent chunk received before first chunk")
	ErrIW44InvalidSubsample  = errors.New("IW44 subsample must be >= 1")
	ErrIW44MissingCodec      = errors.New("IW44 codec not yet initialized")
	ErrIW44ZpTooShort        = errors.New("IW44 ZP coder stream too short")
	ErrIW44UnexpectedSerial  = errors.New("IW44 chunk does not bear expected serial number")
)

// IW44Decoder decodes progressive IW44 wavelet image streams (BG44/FG44/TH44).
type IW44Decoder struct {
	Width, Height int
	isColor       bool
	delay         byte
	chromaHalf    bool
	y             *planeDecoder
	cb            *planeDecoder
	cr            *planeDecoder
	cslice        int
	nextSerial    uint32
}

// NewIW44Decoder returns an empty IW44 decoder.
func NewIW44Decoder() *IW44Decoder {
	return &IW44Decoder{}
}

// DecodeChunk decodes one BG44/FG44/TH44 chunk in document order.
func (d *IW44Decoder) DecodeChunk(data []byte) error {
	if len(data) < 2 {
		return ErrIW44ChunkTooShort
	}
	serial := data[0]
	slices := int(data[1])
	payloadStart := 2

	if d.y != nil && uint32(serial) != d.nextSerial {
		return ErrIW44UnexpectedSerial
	}

	if serial == 0 {
		if len(data) < 9 {
			return ErrIW44HeaderTooShort
		}
		majver := data[2]
		minor := data[3]
		isGrayscale := (majver >> 7) != 0
		w := int(binary.BigEndian.Uint16(data[4:6]))
		h := int(binary.BigEndian.Uint16(data[6:8]))
		delayByte := data[8]
		delay := byte(0)
		if minor >= 2 {
			delay = delayByte & 127
		}
		chromaHalf := false

		if w == 0 || h == 0 {
			return ErrIW44ZeroDimension
		}
		pixels := int64(w) * int64(h)
		if pixels > iw44MaxPixels {
			return ErrIW44ImageTooLarge
		}

		d.Width = w
		d.Height = h
		d.isColor = !isGrayscale
		d.delay = delay
		d.chromaHalf = d.isColor && chromaHalf
		d.cslice = 0
		d.y = newPlaneDecoder(w, h)
		if d.isColor {
			cw, ch := w, h
			if d.chromaHalf {
				cw = divCeil(w, 2)
				ch = divCeil(h, 2)
			}
			d.cb = newPlaneDecoder(cw, ch)
			d.cr = newPlaneDecoder(cw, ch)
		} else {
			d.cb = nil
			d.cr = nil
		}
		payloadStart = 9
	} else {
		if d.y == nil {
			return ErrIW44MissingFirstChunk
		}
	}

	rawZp := data[payloadStart:]
	zpData := rawZp
	var padded [2]byte
	if len(rawZp) < 2 {
		if len(rawZp) == 1 {
			padded[0] = rawZp[0]
		} else {
			padded[0] = 0xff
		}
		padded[1] = 0xff
		zpData = padded[:]
	}
	zp, err := NewZpDecoder(zpData)
	if err != nil {
		return ErrIW44ZpTooShort
	}

	for i := 0; i < slices; i++ {
		d.cslice++
		d.y.decodeSlice(zp)
		if d.isColor && d.cslice > int(d.delay) {
			d.cb.decodeSlice(zp)
			d.cr.decodeSlice(zp)
		}
	}

	d.nextSerial = uint32(serial) + 1
	return nil
}

// Image reconstructs the decoded image at full resolution.
func (d *IW44Decoder) Image() (image.Image, error) {
	pm, err := d.Pixmap()
	if err != nil {
		return nil, err
	}
	return pm.ToRGBA(), nil
}

// Pixmap reconstructs the decoded image as an RGBA pixmap.
func (d *IW44Decoder) Pixmap() (*Pixmap, error) {
	return d.pixmapSubsample(1)
}

// PixmapSubsample reconstructs at reduced resolution (subsample ≥ 1).
func (d *IW44Decoder) PixmapSubsample(subsample int) (*Pixmap, error) {
	return d.pixmapSubsample(subsample)
}

func (d *IW44Decoder) pixmapSubsample(subsample int) (*Pixmap, error) {
	if subsample < 1 {
		return nil, ErrIW44InvalidSubsample
	}
	if d.y == nil {
		return nil, ErrIW44MissingCodec
	}
	sub := subsample
	w := divCeil(d.Width, sub)
	h := divCeil(d.Height, sub)

	if d.isColor {
		chromaSub := sub
		if d.chromaHalf {
			chromaSub = divCeil(sub, 2)
		}
		yPlane := d.y.reconstruct(sub)
		cbPlane := d.cb.reconstruct(chromaSub)
		crPlane := d.cr.reconstruct(chromaSub)

		pm := NewPixmap(w, h, 0, 0, 0, 255)
		pw, ph := w, h

		if sub == 1 {
			cw := divCeil(pw, 2)
			ch := divCeil(ph, 2)
			cbFull := make([]int16, pw)
			crFull := make([]int16, pw)
			for row := 0; row < ph; row++ {
				outRow := ph - 1 - row
				yOff := row * yPlane.stride
				rowStart := outRow * pw * 4
				if d.chromaHalf {
					cRow0 := row / 2
					cRow1 := cRow0 + 1
					if cRow1 > ch-1 {
						cRow1 = ch - 1
					}
					vBlend := row&1 == 1
					cbS := cbPlane.stride
					crS := crPlane.stride
					upsampleChromaRowBilinear(
						cbPlane.data[cRow0*cbS:],
						cbPlane.data[cRow1*cbS:],
						vBlend,
						cbFull,
						cw,
					)
					upsampleChromaRowBilinear(
						crPlane.data[cRow0*crS:],
						crPlane.data[cRow1*crS:],
						vBlend,
						crFull,
						cw,
					)
					ycbcrRowFromI16(
						yPlane.data[yOff:yOff+pw],
						cbFull,
						crFull,
						pm.Data[rowStart:rowStart+pw*4],
					)
				} else {
					cOff := row * cbPlane.stride
					ycbcrRowFromI16(
						yPlane.data[yOff:yOff+pw],
						cbPlane.data[cOff:cOff+pw],
						crPlane.data[cOff:cOff+pw],
						pm.Data[rowStart:rowStart+pw*4],
					)
				}
			}
			return pm, nil
		}

		if sub >= 2 && sub <= 8 && isPowerOfTwo(sub) {
			for row := 0; row < ph; row++ {
				outRow := ph - 1 - row
				yOff := row * yPlane.stride
				cOff := row * cbPlane.stride
				rowStart := outRow * pw * 4
				ycbcrRowFromI16(
					yPlane.data[yOff:yOff+pw],
					cbPlane.data[cOff:cOff+pw],
					crPlane.data[cOff:cOff+pw],
					pm.Data[rowStart:rowStart+pw*4],
				)
			}
			return pm, nil
		}

		for row := 0; row < h; row++ {
			outRow := h - 1 - row
			for col := 0; col < w; col++ {
				srcRow := row * sub
				srcCol := col * sub
				yIdx := srcRow*yPlane.stride + srcCol
				chromaRow := srcRow
				chromaCol := srcCol
				if d.chromaHalf {
					chromaRow = srcRow / 2
					chromaCol = srcCol / 2
				}
				cIdx := chromaRow*cbPlane.stride + chromaCol
				yn := iw44Normalize(yPlane.data[yIdx])
				bn := iw44Normalize(cbPlane.data[cIdx])
				rn := iw44Normalize(crPlane.data[cIdx])
				t2 := rn + (rn >> 1)
				t3 := yn + 128 - (bn >> 2)
				pm.SetRGB(col, outRow,
					byte(clampInt(int(yn+128+t2), 0, 255)),
					byte(clampInt(int(t3-(t2>>1)), 0, 255)),
					byte(clampInt(int(t3+(bn<<1)), 0, 255)),
				)
			}
		}
		return pm, nil
	}

	yPlane := d.y.reconstruct(sub)
	isCompact := sub >= 2 && sub <= 8 && isPowerOfTwo(sub)
	pm := NewPixmap(w, h, 0, 0, 0, 255)
	for row := 0; row < h; row++ {
		outRow := h - 1 - row
		for col := 0; col < w; col++ {
			srcRow, srcCol := row, col
			if !isCompact {
				srcRow = row * sub
				srcCol = col * sub
			}
			idx := srcRow*yPlane.stride + srcCol
			val := iw44Normalize(yPlane.data[idx])
			gray := byte(127 - val)
			pm.SetRGB(col, outRow, gray, gray, gray)
		}
	}
	return pm, nil
}
