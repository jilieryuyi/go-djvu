package djvu

// IW44 wavelet codec constants (DjVu BG44/FG44/TH44).

const (
	iw44Zero   = 1
	iw44Active = 2
	iw44New    = 4
	iw44Unk    = 8

	iw44MaxPixels = 64 * 1024 * 1024
)

// bandBuckets maps each of 10 bands to an inclusive bucket index range.
var bandBuckets = [10][2]int{
	{0, 0},
	{1, 1},
	{2, 2},
	{3, 3},
	{4, 7},
	{8, 11},
	{12, 15},
	{16, 31},
	{32, 47},
	{48, 63},
}

var quantLoInit = [16]uint32{
	0x004000, 0x008000, 0x008000, 0x010000, 0x010000, 0x010000, 0x010000, 0x010000,
	0x010000, 0x010000, 0x010000, 0x010000, 0x020000, 0x020000, 0x020000, 0x020000,
}

var quantHiInit = [10]uint32{
	0, 0x020000, 0x020000, 0x040000, 0x040000, 0x040000, 0x080000, 0x040000, 0x040000, 0x080000,
}

var (
	zigzagInv     [1024]uint16
	zigzagInvSub2 [256]uint8
	zigzagInvSub4 [64]uint8
	zigzagInvSub8 [16]uint8
)

func zigzagRow(i int) int {
	b1 := (i >> 1) & 1
	b3 := (i >> 3) & 1
	b5 := (i >> 5) & 1
	b7 := (i >> 7) & 1
	b9 := (i >> 9) & 1
	return b1*16 + b3*8 + b5*4 + b7*2 + b9
}

func zigzagCol(i int) int {
	b0 := i & 1
	b2 := (i >> 2) & 1
	b4 := (i >> 4) & 1
	b6 := (i >> 6) & 1
	b8 := (i >> 8) & 1
	return b0*16 + b2*8 + b4*4 + b6*2 + b8
}

func init() {
	for i := 0; i < 1024; i++ {
		r := zigzagRow(i)
		c := zigzagCol(i)
		zigzagInv[r*32+c] = uint16(i)
	}
	for i := 0; i < 256; i++ {
		r := zigzagRow(i) >> 1
		c := zigzagCol(i) >> 1
		zigzagInvSub2[r*16+c] = uint8(i)
	}
	for i := 0; i < 64; i++ {
		r := zigzagRow(i) >> 2
		c := zigzagCol(i) >> 2
		zigzagInvSub4[r*8+c] = uint8(i)
	}
	for i := 0; i < 16; i++ {
		r := zigzagRow(i) >> 3
		c := zigzagCol(i) >> 3
		zigzagInvSub8[r*4+c] = uint8(i)
	}
}

func divCeil(a, b int) int {
	if a <= 0 {
		return 0
	}
	return (a + b - 1) / b
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
