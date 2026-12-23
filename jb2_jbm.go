package djvu

// jbm is an internal bit-packed working bitmap (row 0 = bottom).
type jbm struct {
	width  int32
	height int32
	data   []byte
}

func jbmRowStride(width int32) int {
	if width <= 0 {
		return 0
	}
	return int((width + 7) / 8)
}

func jbmStorageBytes(width, height int32) int {
	return jbmRowStride(width) * int(max32(height, 0))
}

func newJbm(width, height int32) jbm {
	return jbm{
		width:  width,
		height: height,
		data:   make([]byte, jbmStorageBytes(width, height)),
	}
}

func newJbmFromPool(width, height int32, pool *[]byte) jbm {
	bytes := jbmStorageBytes(width, height)
	if cap(*pool) < bytes {
		*pool = make([]byte, bytes)
	} else {
		*pool = (*pool)[:bytes]
		for i := range *pool {
			(*pool)[i] = 0
		}
	}
	data := make([]byte, bytes)
	copy(data, (*pool)[:bytes])
	*pool = (*pool)[:0]
	return jbm{width: width, height: height, data: data}
}

func (j *jbm) stride() int { return jbmRowStride(j.width) }

func (j *jbm) get(row, col int32) uint8 {
	if row < 0 || row >= j.height || col < 0 || col >= j.width {
		return 0
	}
	stride := j.stride()
	b := j.data[int(row)*stride+int(col)/8]
	return (b >> (7 - (col & 7))) & 1
}

func (j *jbm) setBlack(row, col int) {
	stride := j.stride()
	j.data[row*stride+col/8] |= 0x80 >> (col & 7)
}

func (j *jbm) recycleInto(pool *[]byte) {
	*pool = j.data
}

func (j *jbm) cropAndRecycle(pool *[]byte) jbm {
	if j.width > 0 && j.height > 0 {
		w := int(j.width)
		h := int(j.height)
		stride := j.stride()
		lastCol := w - 1
		topHas := false
		for i := 0; i < stride; i++ {
			if j.data[i] != 0 {
				topHas = true
				break
			}
		}
		botHas := false
		botOff := (h - 1) * stride
		for i := botOff; i < botOff+stride; i++ {
			if j.data[i] != 0 {
				botHas = true
				break
			}
		}
		leftHas := false
		for r := 0; r < h; r++ {
			if j.data[r*stride]&0x80 != 0 {
				leftHas = true
				break
			}
		}
		rightHas := false
		rightMask := byte(0x80 >> (lastCol & 7))
		for r := 0; r < h; r++ {
			if j.data[r*stride+lastCol/8]&rightMask != 0 {
				rightHas = true
				break
			}
		}
		if topHas && botHas && leftHas && rightHas {
			*pool = make([]byte, 0, len(j.data))
			return *j
		}
	}
	cropped := j.cropToContent()
	*pool = j.data
	return cropped
}

func (j *jbm) cropToContent() jbm {
	if j.width <= 0 || j.height <= 0 {
		return newJbm(0, 0)
	}
	stride := j.stride()
	minRow := j.height
	maxRow := int32(-1)
	minCol := j.width
	maxCol := int32(-1)

	for row := int32(0); row < j.height; row++ {
		rowBytes := j.data[int(row)*stride : int(row+1)*stride]
		byteMin := -1
		byteMax := -1
		for i, b := range rowBytes {
			if b != 0 {
				if byteMin < 0 {
					byteMin = i
				}
				byteMax = i
			}
		}
		if byteMin >= 0 {
			colLo := byteMin*8 + leadingZeros8(rowBytes[byteMin])
			colHi := byteMax*8 + (7 - trailingZeros8(rowBytes[byteMax]))
			if colHi > int(j.width)-1 {
				colHi = int(j.width) - 1
			}
			if int32(row) < minRow {
				minRow = row
			}
			if row > maxRow {
				maxRow = row
			}
			if int32(colLo) < minCol {
				minCol = int32(colLo)
			}
			if int32(colHi) > maxCol {
				maxCol = int32(colHi)
			}
		}
	}

	if maxRow < 0 {
		return newJbm(0, 0)
	}

	nw := maxCol - minCol + 1
	nh := maxRow - minRow + 1
	out := newJbm(nw, nh)
	for row := minRow; row <= maxRow; row++ {
		for col := minCol; col <= maxCol; col++ {
			if j.get(row, col) != 0 {
				outRow := int(row - minRow)
				outCol := int(col - minCol)
				out.setBlack(outRow, outCol)
			}
		}
	}
	return out
}

func leadingZeros8(b byte) int {
	n := 0
	for n < 8 && (b&0x80) == 0 {
		b <<= 1
		n++
	}
	return n
}

func trailingZeros8(b byte) int {
	n := 0
	for n < 8 && (b&1) == 0 {
		b >>= 1
		n++
	}
	return n
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}
