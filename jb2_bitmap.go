package djvu

import "math/bits"

func zpLeadingOnes16(v uint16) uint32 {
	return uint32(bits.LeadingZeros16(^v))
}

func packByte(s [8]byte) byte {
	var out byte
	for i := 0; i < 8; i++ {
		if s[i] != 0 {
			out |= 1 << (7 - i)
		}
	}
	return out
}

func packRowInto(src []byte, width int, dst []byte) {
	fullBytes := width / 8
	rem := width % 8
	for i := 0; i < fullBytes; i++ {
		var s [8]byte
		copy(s[:], src[i*8:(i+1)*8])
		dst[i] = packByte(s)
	}
	if rem > 0 {
		base := fullBytes * 8
		var byteVal byte
		for j := 0; j < rem; j++ {
			if src[base+j] != 0 {
				byteVal |= 0x80 >> j
			}
		}
		dst[fullBytes] = byteVal
	}
}

func unpackRowInto(src []byte, width int, dst []byte) {
	fullBytes := width / 8
	rem := width % 8
	for i := 0; i < fullBytes; i++ {
		b := src[i]
		out := dst[i*8 : (i+1)*8]
		out[0] = (b >> 7) & 1
		out[1] = (b >> 6) & 1
		out[2] = (b >> 5) & 1
		out[3] = (b >> 4) & 1
		out[4] = (b >> 3) & 1
		out[5] = (b >> 2) & 1
		out[6] = (b >> 1) & 1
		out[7] = b & 1
	}
	if rem > 0 {
		b := src[fullBytes]
		base := fullBytes * 8
		for j := 0; j < rem; j++ {
			dst[base+j] = (b >> (7 - j)) & 1
		}
	}
}

func decodeDirectRow(zp *ZpDecoder, ctx *[1024]byte, rowSlice []byte, rp1, rp2 []byte) {
	a := zp.A
	c := zp.C
	fence := zp.Fence
	bitBuf := zp.BitBuf
	bitCount := zp.BitCount
	data := zp.Data
	pos := zp.Pos

	readByte := func() uint32 {
		var b byte = 0xff
		if pos < len(data) {
			b = data[pos]
		}
		pos++
		return uint32(b)
	}
	refill := func() {
		for bitCount <= 24 {
			bitBuf = (bitBuf << 8) | readByte()
			bitCount += 8
		}
	}
	renorm := func() {
		shift := zpLeadingOnes16(uint16(a))
		bitCount -= int32(shift)
		a = (a << shift) & 0xffff
		mask := uint32(1)<<shift - 1
		c = ((c << shift) | (bitBuf >> (uint32(bitCount) & 31) & mask)) & 0xffff
		if bitCount < 16 {
			refill()
		}
		fence = c
		if fence > 0x7fff {
			fence = 0x7fff
		}
	}

	pix := func(row []byte, col int) uint32 {
		if col < 0 || col >= len(row) {
			return 0
		}
		return uint32(row[col])
	}

	w := len(rowSlice)
	r2 := pix(rp2, 0)<<1 | pix(rp2, 1)
	r1 := pix(rp1, 0)<<2 | pix(rp1, 1)<<1 | pix(rp1, 2)
	r0 := uint32(0)

	var rp2Off, rp1Off []byte
	midEnd := 0
	if w >= 3 && len(rp2) >= w && len(rp1) >= w {
		rp2Off = rp2[2:w]
		rp1Off = rp1[3:w]
		midEnd = len(rp2Off)
		if len(rp1Off) < midEnd {
			midEnd = len(rp1Off)
		}
	}

	decodeStep := func(out *byte, n2, n1 uint32) {
		idx := int(((r2 << 7) | (r1 << 2) | r0) & 1023)
		state := int(ctx[idx])
		mpsBit := state & 1
		z := a + uint32(PROB[state])
		var bit bool
		if z <= fence {
			a = z
			bit = mpsBit != 0
		} else {
			boundary := uint32(0x6000) + ((a + z) >> 2)
			zClamped := z
			if zClamped > boundary {
				zClamped = boundary
			}
			if zClamped > c {
				complement := uint32(0x10000) - zClamped
				a = (a + complement) & 0xffff
				c = (c + complement) & 0xffff
				ctx[idx] = LPS_NEXT[state]
				renorm()
				bit = (1 - mpsBit) != 0
			} else {
				if a >= uint32(THRESHOLD[state]) {
					ctx[idx] = MPS_NEXT[state]
				}
				bitCount--
				a = (zClamped << 1) & 0xffff
				c = ((c << 1) | (bitBuf >> (uint32(bitCount) & 31) & 1)) & 0xffff
				if bitCount < 16 {
					refill()
				}
				fence = c
				if fence > 0x7fff {
					fence = 0x7fff
				}
				bit = mpsBit != 0
			}
		}
		if bit {
			*out = 1
		} else {
			*out = 0
		}
		bitVal := uint32(0)
		if bit {
			bitVal = 1
		}
		r2 = ((r2 << 1) & 0b111) | n2
		r1 = ((r1 << 1) & 0b11111) | n1
		r0 = ((r0 << 1) & 0b11) | bitVal
	}

	for i := 0; i < midEnd; i++ {
		decodeStep(&rowSlice[i], uint32(rp2Off[i]), uint32(rp1Off[i]))
	}
	for i := midEnd; i < w; i++ {
		col := i
		decodeStep(&rowSlice[i], pix(rp2, col+2), pix(rp1, col+3))
	}

	zp.A = a
	zp.C = c
	zp.Fence = fence
	zp.BitBuf = bitBuf
	zp.BitCount = bitCount
	zp.Pos = pos
}

func decodeRefRow(
	zp *ZpDecoder,
	ctx *[2048]byte,
	ctxP *[2048]uint16,
	cbmRowMut []byte,
	cbmR1 []byte,
	mbmR2, mbmR1, mbmR0 []byte,
	colShift int32,
	initCR1, initMR1, initMR0 uint32,
) {
	a := zp.A
	c := zp.C
	fence := zp.Fence
	bitBuf := zp.BitBuf
	bitCount := zp.BitCount
	data := zp.Data
	pos := zp.Pos

	readByte := func() uint32 {
		var b byte = 0xff
		if pos < len(data) {
			b = data[pos]
		}
		pos++
		return uint32(b)
	}
	refill := func() {
		for bitCount <= 24 {
			bitBuf = (bitBuf << 8) | readByte()
			bitCount += 8
		}
	}
	renorm := func() {
		shift := zpLeadingOnes16(uint16(a))
		bitCount -= int32(shift)
		a = (a << shift) & 0xffff
		mask := uint32(1)<<shift - 1
		c = ((c << shift) | (bitBuf >> (uint32(bitCount) & 31) & mask)) & 0xffff
		if bitCount < 16 {
			refill()
		}
		fence = c
		if fence > 0x7fff {
			fence = 0x7fff
		}
	}

	pixRow := func(rowSlice []byte, col int32) uint32 {
		if col < 0 {
			return 0
		}
		if int(col) >= len(rowSlice) {
			return 0
		}
		return uint32(rowSlice[col])
	}

	cR0 := uint32(0)
	cR1 := initCR1
	mR1 := initMR1
	mR0 := initMR0

	for col := int32(0); col < int32(len(cbmRowMut)); col++ {
		mR2 := pixRow(mbmR2, col+colShift)
		idx := int(((cR1 << 8) | (cR0 << 7) | (mR2 << 6) | (mR1 << 3) | mR0) & 2047)
		state := int(ctx[idx])
		prob := uint32(ctxP[idx])
		mpsBit := state & 1
		z := a + prob

		var bit bool
		if z <= fence {
			a = z
			bit = mpsBit != 0
		} else {
			boundary := uint32(0x6000) + ((a + z) >> 2)
			zClamped := z
			if zClamped > boundary {
				zClamped = boundary
			}
			if zClamped > c {
				complement := uint32(0x10000) - zClamped
				a = (a + complement) & 0xffff
				c = (c + complement) & 0xffff
				next := LPS_NEXT[state]
				ctx[idx] = next
				ctxP[idx] = PROB[next]
				renorm()
				bit = (1 - mpsBit) != 0
			} else {
				if a >= uint32(THRESHOLD[state]) {
					next := MPS_NEXT[state]
					ctx[idx] = next
					ctxP[idx] = PROB[next]
				}
				bitCount--
				a = (zClamped << 1) & 0xffff
				c = ((c << 1) | (bitBuf >> (uint32(bitCount) & 31) & 1)) & 0xffff
				if bitCount < 16 {
					refill()
				}
				fence = c
				if fence > 0x7fff {
					fence = 0x7fff
				}
				bit = mpsBit != 0
			}
		}

		if bit {
			cbmRowMut[col] = 1
		}
		cR1 = ((cR1 << 1) & 0b111) | pixRow(cbmR1, col+2)
		if bit {
			cR0 = 1
		} else {
			cR0 = 0
		}
		mR1 = ((mR1 << 1) & 0b111) | pixRow(mbmR1, col+colShift+2)
		mR0 = ((mR0 << 1) & 0b111) | pixRow(mbmR0, col+colShift+2)
	}

	zp.A = a
	zp.C = c
	zp.Fence = fence
	zp.BitBuf = bitBuf
	zp.BitCount = bitCount
	zp.Pos = pos
}

func decodeBitmapDirect(zp *ZpDecoder, ctx *[1024]byte, width, height int32, pool *[]byte) (jbm, error) {
	pixels := int(max32(width, 0)) * int(max32(height, 0))
	if pixels > maxSymbolPixels {
		return jbm{}, ErrJb2ImageTooLarge
	}
	if width <= 0 || height <= 0 {
		return newJbmFromPool(width, height, pool), nil
	}
	bm := newJbmFromPool(width, height, pool)
	w := int(width)
	h := int(height)
	stride := bm.stride()

	sCurr := make([]byte, w)
	sPrev1 := make([]byte, w)
	sPrev2 := make([]byte, w)

	for row := h - 1; row >= 0; row-- {
		for i := range sCurr {
			sCurr[i] = 0
		}
		decodeDirectRow(zp, ctx, sCurr, sPrev1, sPrev2)
		packRowInto(sCurr, w, bm.data[row*stride:(row+1)*stride])
		sPrev2, sPrev1, sCurr = sPrev1, sCurr, sPrev2
	}
	return bm, nil
}

func decodeBitmapRef(
	zp *ZpDecoder,
	ctx *[2048]byte,
	ctxP *[2048]uint16,
	width, height int32,
	mbm *jbm,
	pool *[]byte,
) (jbm, error) {
	pixels := int(max32(width, 0)) * int(max32(height, 0))
	if pixels > maxSymbolPixels {
		return jbm{}, ErrJb2ImageTooLarge
	}
	if width <= 0 || height <= 0 {
		return newJbmFromPool(width, height, pool), nil
	}
	cbm := newJbmFromPool(width, height, pool)

	crow := (height - 1) >> 1
	ccol := (width - 1) >> 1
	mrow := (mbm.height - 1) >> 1
	mcol := (mbm.width - 1) >> 1
	rowShift := mrow - crow
	colShift := mcol - ccol

	pixRow := func(rowSlice []byte, col int32) uint32 {
		if col < 0 {
			return 0
		}
		if int(col) >= len(rowSlice) {
			return 0
		}
		return uint32(rowSlice[col])
	}

	cw := int(width)
	cstride := cbm.stride()
	mw := int(max32(mbm.width, 0))
	mstride := mbm.stride()

	sMbmR2 := make([]byte, mw)
	sMbmR1 := make([]byte, mw)
	sMbmR0 := make([]byte, mw)
	sCbmCurr := make([]byte, cw)
	sCbmPrev1 := make([]byte, cw)

	unpackMbmRow := func(r int32, buf []byte) bool {
		if r < 0 || r >= mbm.height || mw == 0 {
			return false
		}
		off := int(r) * mstride
		unpackRowInto(mbm.data[off:off+mstride], mw, buf)
		return true
	}

	firstMR := (height - 1) + rowShift
	haveR2 := unpackMbmRow(firstMR+1, sMbmR2)
	haveR1 := unpackMbmRow(firstMR, sMbmR1)
	haveR0 := unpackMbmRow(firstMR-1, sMbmR0)

	for row := int32(height - 1); row >= 0; row-- {
		mr := row + rowShift

		var mbmR2, mbmR1, mbmR0 []byte
		if haveR2 {
			mbmR2 = sMbmR2
		}
		if haveR1 {
			mbmR1 = sMbmR1
		}
		if haveR0 {
			mbmR0 = sMbmR0
		}

		var cbmR1 []byte
		if row+1 < height {
			cbmR1 = sCbmPrev1
		}
		for i := range sCbmCurr {
			sCbmCurr[i] = 0
		}

		initCR1 := pixRow(cbmR1, 0)<<1 | pixRow(cbmR1, 1)
		initMR1 := pixRow(mbmR1, colShift-1)<<2 | pixRow(mbmR1, colShift)<<1 | pixRow(mbmR1, colShift+1)
		initMR0 := pixRow(mbmR0, colShift-1)<<2 | pixRow(mbmR0, colShift)<<1 | pixRow(mbmR0, colShift+1)

		decodeRefRow(zp, ctx, ctxP, sCbmCurr, cbmR1, mbmR2, mbmR1, mbmR0, colShift, initCR1, initMR1, initMR0)
		packRowInto(sCbmCurr, cw, cbm.data[int(row)*cstride:int(row+1)*cstride])

		sCbmPrev1, sCbmCurr = sCbmCurr, sCbmPrev1

		sMbmR2, sMbmR1 = sMbmR1, sMbmR2
		haveR2 = haveR1
		sMbmR1, sMbmR0 = sMbmR0, sMbmR1
		haveR1 = haveR0
		haveR0 = unpackMbmRow(mr-2, sMbmR0)
		_ = mr
	}
	return cbm, nil
}

func checkPixelBudget(w, h int32, total *int, maxTotal int) error {
	pixels := int(max32(w, 0)) * int(max32(h, 0))
	if pixels > maxSymbolPixels {
		return ErrJb2ImageTooLarge
	}
	*total += pixels
	if *total > maxTotal {
		return ErrJb2ImageTooLarge
	}
	return nil
}

func checkSymbolDecodeBudget(zp *ZpDecoder, w, h int32, total *int, maxTotal int) error {
	if err := checkPixelBudget(w, h, total, maxTotal); err != nil {
		return err
	}
	if zp.SyntheticBytes() > zpEOFSlackBytes {
		return ErrJb2Truncated
	}
	return nil
}

func checkBlitBudget(sym *jbm, total *int) error {
	pixels := int(max32(sym.width, 0)) * int(max32(sym.height, 0))
	*total += pixels
	if *total > maxTotalBlitPixels {
		return ErrJb2ImageTooLarge
	}
	return nil
}
