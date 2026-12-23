package djvu

import (
	"errors"
	"fmt"
)

// BZZ codec errors.
var (
	ErrBzzTooShort         = errors.New("BZZ input is too short")
	ErrBzzInvalidBlockSize = errors.New("BZZ stream contains an invalid block size")
	ErrBzzInvalidBwtIndex  = errors.New("BZZ stream contains an invalid BWT index")
	ErrBzzMissingMarker    = errors.New("BZZ block is missing the end-of-block marker")
)

// ErrBzzBlockSizeTooLarge is returned when a block exceeds 4 MB.
type ErrBzzBlockSizeTooLarge struct{ Size int }

func (e ErrBzzBlockSizeTooLarge) Error() string {
	return fmt.Sprintf("BZZ block size exceeds maximum allowed (%d > 4 MB)", e.Size)
}

// ErrBzzOutputTooLarge is returned when total output exceeds 256 MB.
var ErrBzzOutputTooLarge = errors.New("BZZ total output size exceeds maximum allowed (256 MB)")

const (
	ctxCount      = 300
	freqSlots     = 4
	levelCtxIDs   = 3
	maxBlockSize  = 4 * 1024 * 1024
	maxOutputSize = 256 * 1024 * 1024
)

// BzzDecode decompresses a BZZ-compressed byte slice.
//
// BZZ streams consist of one or more blocks. Each block is preceded by a
// 24-bit block size in passthrough mode; size 0 ends the stream. Each block
// applies ZP arithmetic coding, inverse MTF, and inverse BWT.
func BzzDecode(data []byte) ([]byte, error) {
	zp, err := NewZpDecoder(data)
	if err != nil {
		return nil, ErrBzzTooShort
	}

	var blockCtx [ctxCount]byte
	var output []byte

	for {
		blockSize := decodeRawBits(zp, 24)
		if blockSize == 0 {
			break
		}
		if blockSize > maxBlockSize {
			return nil, ErrBzzBlockSizeTooLarge{Size: int(blockSize)}
		}
		block, err := decodeOneBlock(zp, &blockCtx, int(blockSize))
		if err != nil {
			return nil, err
		}
		if len(output)+len(block) > maxOutputSize {
			return nil, ErrBzzOutputTooLarge
		}
		output = append(output, block...)
	}

	return output, nil
}

func decodeRawBits(zp *ZpDecoder, bitCount uint32) uint32 {
	limit := uint32(1) << bitCount
	n := uint32(1)
	for n < limit {
		bit := uint32(0)
		if zp.DecodePassthrough() {
			bit = 1
		}
		n = (n << 1) | bit
	}
	return n - limit
}

func decodeOneBlock(zp *ZpDecoder, ctx *[ctxCount]byte, blockSize int) ([]byte, error) {
	bwtData, markerPos, err := decodeMTFPhase(zp, ctx, blockSize)
	if err != nil {
		return nil, err
	}
	return inverseBWT(bwtData, markerPos)
}

func decodeMTFPhase(zp *ZpDecoder, ctx *[ctxCount]byte, blockSize int) ([]byte, int, error) {
	var freqShift uint32
	if zp.DecodePassthrough() {
		freqShift++
		if zp.DecodePassthrough() {
			freqShift++
		}
	}

	var mtfOrder [256]byte
	for i := range mtfOrder {
		mtfOrder[i] = byte(i)
	}
	var freqCounts [freqSlots]uint32
	freqAdd := uint32(4)
	lastMTFPos := uint32(3)
	markerAt := -1

	bwtData := make([]byte, blockSize)

	for symIdx := 0; symIdx < blockSize; symIdx++ {
		ctxID := int(minU32(lastMTFPos, levelCtxIDs-1))
		var mtfPosition uint32
		ctxOffset := 0

		if zp.DecodeBit(&ctx[ctxOffset+ctxID]) {
			mtfPosition = 0
		} else {
			ctxOffset += levelCtxIDs
			if zp.DecodeBit(&ctx[ctxOffset+ctxID]) {
				mtfPosition = 1
			} else {
				ctxOffset += levelCtxIDs
				if zp.DecodeBit(&ctx[ctxOffset]) {
					mtfPosition = 2 + decodeCtxBits(zp, ctx, ctxOffset+1, 1)
				} else {
					ctxOffset += 2
					if zp.DecodeBit(&ctx[ctxOffset]) {
						mtfPosition = 4 + decodeCtxBits(zp, ctx, ctxOffset+1, 2)
					} else {
						ctxOffset += 4
						if zp.DecodeBit(&ctx[ctxOffset]) {
							mtfPosition = 8 + decodeCtxBits(zp, ctx, ctxOffset+1, 3)
						} else {
							ctxOffset += 8
							if zp.DecodeBit(&ctx[ctxOffset]) {
								mtfPosition = 16 + decodeCtxBits(zp, ctx, ctxOffset+1, 4)
							} else {
								ctxOffset += 16
								if zp.DecodeBit(&ctx[ctxOffset]) {
									mtfPosition = 32 + decodeCtxBits(zp, ctx, ctxOffset+1, 5)
								} else {
									ctxOffset += 32
									if zp.DecodeBit(&ctx[ctxOffset]) {
										mtfPosition = 64 + decodeCtxBits(zp, ctx, ctxOffset+1, 6)
									} else {
										ctxOffset += 64
										if zp.DecodeBit(&ctx[ctxOffset]) {
											mtfPosition = 128 + decodeCtxBits(zp, ctx, ctxOffset+1, 7)
										} else {
											mtfPosition = 256
										}
									}
								}
							}
						}
					}
				}
			}
		}

		lastMTFPos = mtfPosition

		if mtfPosition == 256 {
			bwtData[symIdx] = 0
			markerAt = symIdx
		} else {
			sym := mtfOrder[mtfPosition]
			bwtData[symIdx] = sym

			freqAdd += freqAdd >> freqShift
			if freqAdd > 0x10000000 {
				freqAdd >>= 24
				for i := range freqCounts {
					freqCounts[i] >>= 24
				}
			}

			combinedFreq := freqAdd
			if mtfPosition < freqSlots {
				combinedFreq += freqCounts[mtfPosition]
			}

			insertAt := int(mtfPosition)
			if insertAt >= freqSlots {
				copy(mtfOrder[freqSlots:insertAt+1], mtfOrder[freqSlots-1:insertAt])
				insertAt = freqSlots - 1
			}
			for insertAt > 0 {
				prevFreq := freqCounts[insertAt-1]
				if combinedFreq >= prevFreq {
					mtfOrder[insertAt] = mtfOrder[insertAt-1]
					freqCounts[insertAt] = prevFreq
					insertAt--
				} else {
					break
				}
			}
			mtfOrder[insertAt] = sym
			freqCounts[insertAt] = combinedFreq
		}
	}

	if markerAt < 0 {
		return nil, 0, ErrBzzMissingMarker
	}
	return bwtData, markerAt, nil
}

func decodeCtxBits(zp *ZpDecoder, ctx *[ctxCount]byte, base int, nBits uint32) uint32 {
	subtreeOffset := base - 1
	limit := uint32(1) << nBits
	nn := uint32(1)
	for nn < limit {
		bit := uint32(0)
		if zp.DecodeBit(&ctx[subtreeOffset+int(nn)]) {
			bit = 1
		}
		nn = (nn << 1) | bit
	}
	return nn - limit
}

func inverseBWT(bwtData []byte, markerPos int) ([]byte, error) {
	total := len(bwtData)
	if total == 0 {
		return []byte{}, nil
	}

	var byteCount [256]uint32
	rank := make([]uint32, total)

	for i := 0; i < total; i++ {
		if i == markerPos {
			continue
		}
		byteVal := int(bwtData[i])
		rank[i] = (uint32(byteVal) << 24) | (byteCount[byteVal] & 0x00ffffff)
		byteCount[byteVal]++
	}

	var sortedStart [256]uint32
	running := uint32(1)
	for byteVal := 0; byteVal < 256; byteVal++ {
		sortedStart[byteVal] = running
		running += byteCount[byteVal]
	}

	outputLen := total - 1
	output := make([]byte, outputLen)
	follow := 0
	remaining := outputLen

	for remaining > 0 {
		encoded := rank[follow]
		byteVal := byte(encoded >> 24)
		occurrence := encoded & 0x00ffffff
		remaining--
		output[remaining] = byteVal
		follow = int(sortedStart[byteVal] + occurrence)
	}

	return output, nil
}
