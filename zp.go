// Package djvu implements DjVu v3 codecs (ZP, BZZ, bitmap helpers).
package djvu

import (
	"errors"
	"math/bits"
)

// ErrZpTooShort is returned when ZP input has fewer than 2 bytes.
var ErrZpTooShort = errors.New("ZP input is too short (need at least 2 bytes)")

// ZpDecoder implements the ZP (Z-Prime) adaptive binary arithmetic decoder
// from the DjVu v3 specification.
//
// Context bytes encode both the probability state index and the current MPS
// (most probable symbol) value. The low bit indicates MPS; remaining bits
// encode the probability state.
type ZpDecoder struct {
	// A is the current interval width register (16-bit value in low 16 bits).
	A uint32
	// C is the current code register (16-bit value in low 16 bits).
	C uint32
	// Fence is the cached upper bound for the fast decode path (= min(c, 0x7fff)).
	Fence uint32
	// BitBuf holds bits for feeding into the code register.
	BitBuf uint32
	// BitCount is the number of valid bits remaining in BitBuf.
	BitCount int32
	// Data is the compressed input bytes.
	Data []byte
	// Pos is the current read position within Data. Advances past EOF for synthetic 0xFF padding.
	Pos int
}

// NewZpDecoder constructs a ZP decoder from compressed bytes.
// At least 2 bytes are required to load the initial code register.
func NewZpDecoder(data []byte) (*ZpDecoder, error) {
	if len(data) < 2 {
		return nil, ErrZpTooShort
	}
	dec := &ZpDecoder{Data: data}
	high := dec.readByte()
	low := dec.readByte()
	dec.C = (uint32(high) << 8) | uint32(low)
	dec.refillBuffer()
	dec.Fence = minU32(dec.C, 0x7fff)
	return dec, nil
}

func (z *ZpDecoder) readByte() byte {
	var b byte
	if z.Pos < len(z.Data) {
		b = z.Data[z.Pos]
	} else {
		b = 0xff
	}
	z.Pos++
	return b
}

func (z *ZpDecoder) refillBuffer() {
	for z.BitCount <= 24 {
		b := z.readByte()
		z.BitBuf = (z.BitBuf << 8) | uint32(b)
		z.BitCount += 8
	}
}

// DecodeBit decodes one bit using an adaptive probability context.
// ctx encodes probability state and MPS; it is updated in place.
// Returns true if the decoded bit is 1.
func (z *ZpDecoder) DecodeBit(ctx *byte) bool {
	state := int(*ctx)
	mpsBit := state & 1
	zVal := z.A + uint32(PROB[state])

	if zVal <= z.Fence {
		z.A = zVal
		return mpsBit != 0
	}

	boundary := uint32(0x6000) + ((z.A + zVal) >> 2)
	zClamped := minU32(zVal, boundary)

	if zClamped > z.C {
		lpsBit := 1 - mpsBit
		complement := uint32(0x10000) - zClamped
		z.A = (z.A + complement) & 0xffff
		z.C = (z.C + complement) & 0xffff
		*ctx = LPS_NEXT[state]
		z.renormalize()
		return lpsBit != 0
	}

	if z.A >= uint32(THRESHOLD[state]) {
		*ctx = MPS_NEXT[state]
	}
	z.BitCount--
	z.A = (zClamped << 1) & 0xffff
	z.C = (z.C<<1 | (z.BitBuf>>uint32(z.BitCount))&1) & 0xffff
	if z.BitCount < 16 {
		z.refillBuffer()
	}
	z.Fence = minU32(z.C, 0x7fff)
	return mpsBit != 0
}

// IsExhausted reports whether all real input bytes have been consumed.
func (z *ZpDecoder) IsExhausted() bool {
	return z.Pos >= len(z.Data)
}

// SyntheticBytes returns the number of synthetic 0xFF bytes read past EOF.
func (z *ZpDecoder) SyntheticBytes() int {
	n := z.Pos - len(z.Data)
	if n < 0 {
		return 0
	}
	return n
}

// DecodePassthrough decodes one context-free bit (BZZ raw integers).
// Threshold: z = 0x8000 + (a >> 1).
func (z *ZpDecoder) DecodePassthrough() bool {
	zVal := uint16(0x8000 + (z.A >> 1))
	return z.passthroughWithThreshold(zVal)
}

// DecodePassthroughIW44 decodes one IW44 passthrough bit.
// Threshold: z = 0x8000 + (3 * a / 8).
func (z *ZpDecoder) DecodePassthroughIW44() bool {
	zVal := uint16(0x8000 + (3*z.A)/8)
	return z.passthroughWithThreshold(zVal)
}

func (z *ZpDecoder) passthroughWithThreshold(zVal uint16) bool {
	if uint32(zVal) > z.C {
		complement := uint32(0x10000) - uint32(zVal)
		z.A = (z.A + complement) & 0xffff
		z.C = (z.C + complement) & 0xffff
		z.renormalize()
		return true
	}
	z.BitCount--
	z.A = (uint32(zVal) * 2) & 0xffff
	z.C = (z.C<<1 | (z.BitBuf>>uint32(z.BitCount))&1) & 0xffff
	if z.BitCount < 16 {
		z.refillBuffer()
	}
	z.Fence = minU32(z.C, 0x7fff)
	return false
}

func (z *ZpDecoder) renormalize() {
	shift := bits.LeadingZeros16(^uint16(z.A))
	z.BitCount -= int32(shift)
	z.A = (z.A << shift) & 0xffff
	mask := (uint32(1) << shift) - 1
	z.C = ((z.C << shift) | (z.BitBuf>>uint32(z.BitCount))&mask) & 0xffff
	if z.BitCount < 16 {
		z.refillBuffer()
	}
	z.Fence = minU32(z.C, 0x7fff)
}

func minU32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}

// bitsLeadingOnes16 counts consecutive 1 bits from the MSB of v.
func bitsLeadingOnes16(v uint16) uint32 {
	return uint32(bits.LeadingZeros16(^v))
}
