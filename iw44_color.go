package djvu

func iw44Normalize(val int16) int32 {
	v := (int32(val) + 32) >> 6
	return int32(clampInt(int(v), -128, 127))
}

func ycbcrRowFromI16(y, cb, cr []int16, out []byte) {
	w := len(y)
	for col := 0; col < w; col++ {
		yn := iw44Normalize(y[col])
		bn := iw44Normalize(cb[col])
		rn := iw44Normalize(cr[col])
		t2 := rn + (rn >> 1)
		t3 := yn + 128 - (bn >> 2)
		out[col*4] = byte(clampInt(int(yn+128+t2), 0, 255))
		out[col*4+1] = byte(clampInt(int(t3-(t2>>1)), 0, 255))
		out[col*4+2] = byte(clampInt(int(t3+(bn<<1)), 0, 255))
		out[col*4+3] = 255
	}
}

func upsampleChromaRowBilinear(half0, half1 []int16, vBlend bool, out []int16, cw int) {
	vsamp := func(hc int) int32 {
		if vBlend {
			return (int32(half0[hc]) + int32(half1[hc]) + 1) >> 1
		}
		return int32(half0[hc])
	}
	for c := range out {
		hc := c >> 1
		v0 := vsamp(hc)
		if c&1 == 0 {
			out[c] = int16(v0)
		} else {
			hc2 := hc + 1
			if hc2 > cw-1 {
				hc2 = cw - 1
			}
			v1 := vsamp(hc2)
			out[c] = int16((v0 + v1 + 1) >> 1)
		}
	}
}
