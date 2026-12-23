package djvu

type baseline struct {
	arr   [3]int32
	index int32
}

func newBaseline() baseline {
	return baseline{index: -1}
}

func (b *baseline) fill(val int32) {
	b.arr = [3]int32{val, val, val}
}

func (b *baseline) add(val int32) {
	b.index++
	if b.index == 3 {
		b.index = 0
	}
	b.arr[b.index] = val
}

func (b *baseline) getVal() int32 {
	a, c := b.arr[0], b.arr[2]
	m := b.arr[1]
	if (a >= m && a <= c) || (a <= m && a >= c) {
		return a
	}
	if (m >= a && m <= c) || (m <= a && m >= c) {
		return m
	}
	return c
}

type coordContexts struct {
	offsetType byte
	hoff       *numContext
	voff       *numContext
	shoff      *numContext
	svoff      *numContext
}

func newCoordContexts() *coordContexts {
	return &coordContexts{
		hoff:  newNumContext(),
		voff:  newNumContext(),
		shoff: newNumContext(),
		svoff: newNumContext(),
	}
}

type layoutState struct {
	firstLeft   int32
	firstBottom int32
	lastRight   int32
	baseline    baseline
}

func newLayoutState(imageHeight int32) layoutState {
	return layoutState{
		firstLeft:   -1,
		firstBottom: imageHeight - 1,
		lastRight:   0,
		baseline:    newBaseline(),
	}
}

func decodeSymbolCoords(
	zp *ZpDecoder,
	coordCtx *coordContexts,
	layout *layoutState,
	symWidth, symHeight int32,
) (int32, int32) {
	newLine := zp.DecodeBit(&coordCtx.offsetType)

	var x, y int32
	if newLine {
		hoff := decodeNum(zp, coordCtx.hoff, -262143, 262142)
		voff := decodeNum(zp, coordCtx.voff, -262143, 262142)
		nx := layout.firstLeft + hoff
		ny := layout.firstBottom + voff - symHeight + 1
		layout.firstLeft = nx
		layout.firstBottom = ny
		layout.baseline.fill(ny)
		x, y = nx, ny
	} else {
		hoff := decodeNum(zp, coordCtx.shoff, -262143, 262142)
		voff := decodeNum(zp, coordCtx.svoff, -262143, 262142)
		x = layout.lastRight + hoff
		y = layout.baseline.getVal() + voff
	}

	layout.baseline.add(y)
	layout.lastRight = x + symWidth - 1
	return x, y
}

func blitToBitmap(bm *Bitmap, sym *jbm, x, y int32) {
	if sym.width <= 0 || sym.height <= 0 {
		return
	}
	bw := int32(bm.W)
	bh := int32(bm.H)
	bmStride := bm.RowStride()
	sw := sym.width
	sh := sym.height
	symStride := sym.stride()

	if x >= 0 && y >= 0 && x+sw <= bw && y+sh <= bh {
		xOff := int(x)
		byteOff := xOff / 8
		bitOff := xOff & 7
		swU := int(sw)
		full := swU / 8
		rem := swU & 7
		bmYBase := bm.H - 1 - int(y)

		if bitOff == 0 {
			for symRow := 0; symRow < int(sh); symRow++ {
				bmY := bmYBase - symRow
				src := sym.data[symRow*symStride : symRow*symStride+symStride]
				dst := bm.Data[bmY*bmStride:]
				for i := 0; i < full; i++ {
					dst[byteOff+i] |= src[i]
				}
				if rem > 0 {
					dst[byteOff+full] |= src[full]
				}
			}
		} else {
			rshift := uint(bitOff)
			lshift := 8 - bitOff
			for symRow := 0; symRow < int(sh); symRow++ {
				bmY := bmYBase - symRow
				src := sym.data[symRow*symStride : symRow*symStride+symStride]
				rowOff := bmY * bmStride
				for i := 0; i < full; i++ {
					s := src[i]
					bm.Data[rowOff+byteOff+i] |= s >> rshift
					bm.Data[rowOff+byteOff+i+1] |= s << lshift
				}
				if rem > 0 {
					s := src[full]
					bm.Data[rowOff+byteOff+full] |= s >> rshift
					overflow := rowOff + byteOff + full + 1
					if overflow < len(bm.Data) {
						bm.Data[overflow] |= s << lshift
					}
				}
			}
		}
		return
	}

	for symRow := int32(0); symRow < sh; symRow++ {
		bmY := bh - 1 - y - symRow
		if bmY < 0 || bmY >= bh {
			continue
		}
		rowOff := int(bmY) * bmStride
		srcRowOff := int(symRow) * symStride
		for col := int32(0); col < sw; col++ {
			b := sym.data[srcRowOff+int(col)/8]
			if (b>>(7-(col&7)))&1 != 0 {
				px := x + col
				if px >= 0 && px < bw {
					pxI := int(px)
					bm.Data[rowOff+pxI/8] |= 0x80 >> (pxI & 7)
				}
			}
		}
	}
}

type jbmDict struct {
	shared []jbm
	local  []jbm
}

func newJbmDict(shared []jbm) *jbmDict {
	return &jbmDict{shared: shared}
}

func (d *jbmDict) len() int { return len(d.shared) + len(d.local) }

func (d *jbmDict) isEmpty() bool { return len(d.shared) == 0 && len(d.local) == 0 }

func (d *jbmDict) push(sym jbm) { d.local = append(d.local, sym) }

func (d *jbmDict) at(index int) *jbm {
	if index < len(d.shared) {
		return &d.shared[index]
	}
	return &d.local[index-len(d.shared)]
}

func (d *jbmDict) intoSymbols() []jbm {
	out := make([]jbm, 0, len(d.shared)+len(d.local))
	out = append(out, d.shared...)
	out = append(out, d.local...)
	return out
}

func sharedSymbols(dict *Jb2Dict, n int) ([]jbm, error) {
	if dict == nil {
		return nil, ErrJb2MissingSharedDict
	}
	if n > len(dict.symbols) {
		return nil, ErrJb2InheritedDictTooLarge
	}
	return dict.symbols[:n], nil
}
