package djvu

type coeffBlock [1024]int16

// planeDecoder holds 32×32 block coefficients and persistent ZP contexts.
type planeDecoder struct {
	width, height, blockCols int
	blocks                   []coeffBlock
	quantLo                  [16]uint32
	quantHi                  [10]uint32
	curband                  int
	ctxDecodeBucket          [1]byte
	ctxDecodeCoef            [80]byte
	ctxActivateCoef          [16]byte
	ctxIncreaseCoef          [1]byte
	coeffstate               [16][16]byte
	bucketstate              [16]byte
	bbstate                  byte
}

func newPlaneDecoder(width, height int) *planeDecoder {
	blockCols := divCeil(width, 32)
	blockRows := divCeil(height, 32)
	blockCount := blockCols * blockRows
	blocks := make([]coeffBlock, blockCount)
	return &planeDecoder{
		width:     width,
		height:    height,
		blockCols: blockCols,
		blocks:    blocks,
		quantLo:   quantLoInit,
		quantHi:   quantHiInit,
	}
}

func (p *planeDecoder) decodeSlice(zp *ZpDecoder) {
	if !p.isNullSlice() {
		for blockIdx := range p.blocks {
			p.preliminaryFlagComputation(blockIdx)
			if p.blockBandDecodingPass(zp) && p.bucketDecodingPass(zp, blockIdx) {
				p.newlyActiveCoefficientDecodingPass(zp, blockIdx)
			}
			if p.bbstate&iw44Active != 0 {
				p.previouslyActiveCoefficientDecodingPass(zp, blockIdx)
			}
		}
	}
	p.finishSlice()
}

func (p *planeDecoder) isNullSlice() bool {
	if p.curband == 0 {
		isNull := true
		for i := 0; i < 16; i++ {
			threshold := p.quantLo[i]
			p.coeffstate[0][i] = iw44Zero
			if threshold > 0 && threshold < 0x8000 {
				p.coeffstate[0][i] = iw44Unk
				isNull = false
			}
		}
		return isNull
	}
	threshold := p.quantHi[p.curband]
	return !(threshold > 0 && threshold < 0x8000)
}

func prelimFlagsBucket(block *coeffBlock, base int, bucket *[16]byte) byte {
	var bstate byte
	for k := 0; k < 16; k++ {
		var f byte
		if block[base+k] == 0 {
			f = iw44Unk
		} else {
			f = iw44Active
		}
		bucket[k] = f
		bstate |= f
	}
	return bstate
}

func prelimFlagsBand0(block *coeffBlock, oldFlags *[16]byte) byte {
	var b byte
	for k := 0; k < 16; k++ {
		if oldFlags[k] != iw44Zero {
			if block[k] == 0 {
				oldFlags[k] = iw44Unk
			} else {
				oldFlags[k] = iw44Active
			}
		}
		b |= oldFlags[k]
	}
	return b
}

func (p *planeDecoder) preliminaryFlagComputation(blockIdx int) {
	p.bbstate = 0
	from, to := bandBuckets[p.curband][0], bandBuckets[p.curband][1]

	if p.curband != 0 {
		for boff, j := 0, from; j <= to; j, boff = j+1, boff+1 {
			bstatetmp := prelimFlagsBucket(&p.blocks[blockIdx], j<<4, &p.coeffstate[boff])
			p.bucketstate[boff] = bstatetmp
			p.bbstate |= bstatetmp
		}
	} else {
		bstatetmp := prelimFlagsBand0(&p.blocks[blockIdx], &p.coeffstate[0])
		p.bucketstate[0] = bstatetmp
		p.bbstate |= bstatetmp
	}
}

func (p *planeDecoder) blockBandDecodingPass(zp *ZpDecoder) bool {
	from, to := bandBuckets[p.curband][0], bandBuckets[p.curband][1]
	bcount := to - from + 1
	shouldMarkNew := bcount < 16 ||
		(p.bbstate&iw44Active) != 0 ||
		((p.bbstate&iw44Unk) != 0 && zp.DecodeBit(&p.ctxDecodeBucket[0]))
	if shouldMarkNew {
		p.bbstate |= iw44New
	}
	return (p.bbstate & iw44New) != 0
}

func (p *planeDecoder) bucketDecodingPass(zp *ZpDecoder, blockIdx int) bool {
	from, to := bandBuckets[p.curband][0], bandBuckets[p.curband][1]
	anyNew := false
	block := &p.blocks[blockIdx]
	for boff, i := 0, from; i <= to; i, boff = i+1, boff+1 {
		if (p.bucketstate[boff] & iw44Unk) == 0 {
			continue
		}
		n := 0
		if p.curband != 0 {
			t := 4 * i
			for j := t; j < t+4; j++ {
				if block[j] != 0 {
					n++
				}
			}
			if n == 4 {
				n = 3
			}
		}
		if (p.bbstate & iw44Active) != 0 {
			n |= 4
		}
		if zp.DecodeBit(&p.ctxDecodeCoef[n+p.curband*8]) {
			p.bucketstate[boff] |= iw44New
			anyNew = true
		}
	}
	return anyNew
}

func (p *planeDecoder) newlyActiveCoefficientDecodingPass(zp *ZpDecoder, blockIdx int) {
	from, to := bandBuckets[p.curband][0], bandBuckets[p.curband][1]
	step := p.quantHi[p.curband]
	block := &p.blocks[blockIdx]
	for boff, i := 0, from; i <= to; i, boff = i+1, boff+1 {
		if (p.bucketstate[boff] & iw44New) == 0 {
			continue
		}
		shift := 0
		if (p.bucketstate[boff] & iw44Active) != 0 {
			shift = 8
		}
		np := 0
		for j := 0; j < 16; j++ {
			if (p.coeffstate[boff][j] & iw44Unk) != 0 {
				np++
			}
		}
		for j := 0; j < 16; j++ {
			if (p.coeffstate[boff][j] & iw44Unk) == 0 {
				continue
			}
			ip := np
			if ip > 7 {
				ip = 7
			}
			if zp.DecodeBit(&p.ctxActivateCoef[shift+ip]) {
				sign := int32(1)
				if zp.DecodePassthroughIW44() {
					sign = -1
				}
				np = 0
				if p.curband == 0 {
					step = p.quantLo[j]
				}
				s := int32(step)
				val := sign * (s + (s >> 1) - (s >> 3))
				block[(i<<4)|j] = int16(val)
			}
			if np > 0 {
				np--
			}
		}
	}
}

func (p *planeDecoder) previouslyActiveCoefficientDecodingPass(zp *ZpDecoder, blockIdx int) {
	from, to := bandBuckets[p.curband][0], bandBuckets[p.curband][1]
	step := p.quantHi[p.curband]
	block := &p.blocks[blockIdx]
	for boff, i := 0, from; i <= to; i, boff = i+1, boff+1 {
		for j := 0; j < 16; j++ {
			if (p.coeffstate[boff][j] & iw44Active) == 0 {
				continue
			}
			if p.curband == 0 {
				step = p.quantLo[j]
			}
			coef := block[(i<<4)|j]
			absCoef := int32(coef)
			if absCoef < 0 {
				absCoef = -absCoef
			}
			s := int32(step)
			var des bool
			if absCoef <= 3*s {
				des = zp.DecodeBit(&p.ctxIncreaseCoef[0])
				absCoef += s >> 2
			} else {
				des = zp.DecodePassthroughIW44()
			}
			if des {
				absCoef += s >> 1
			} else {
				absCoef += -s + (s >> 1)
			}
			if coef < 0 {
				block[(i<<4)|j] = int16(-absCoef)
			} else {
				block[(i<<4)|j] = int16(absCoef)
			}
		}
	}
}

func (p *planeDecoder) finishSlice() {
	p.quantHi[p.curband] >>= 1
	if p.curband == 0 {
		for i := 0; i < 16; i++ {
			p.quantLo[i] >>= 1
		}
	}
	p.curband++
	if p.curband == 10 {
		p.curband = 0
	}
}

func (p *planeDecoder) reconstruct(subsample int) flatPlane {
	if subsample >= 2 && subsample <= 8 && isPowerOfTwo(subsample) {
		return p.reconstructCompact(subsample)
	}
	fullWidth := divCeil(p.width, 32) * 32
	fullHeight := divCeil(p.height, 32) * 32
	blockRows := divCeil(p.height, 32)
	plane := flatPlane{
		data:   make([]int16, fullWidth*fullHeight),
		stride: fullWidth,
	}
	for r := 0; r < blockRows; r++ {
		for c := 0; c < p.blockCols; c++ {
			block := &p.blocks[r*p.blockCols+c]
			rowBase := r << 5
			colBase := c << 5
			for row := 0; row < 32; row++ {
				dstBase := (rowBase+row)*fullWidth + colBase
				invBase := row * 32
				for col := 0; col < 32; col++ {
					i := int(zigzagInv[invBase+col])
					plane.data[dstBase+col] = block[i]
				}
			}
		}
	}
	inverseWaveletTransform(&plane, p.width, p.height, subsample)
	return plane
}

func (p *planeDecoder) reconstructCompact(subsample int) flatPlane {
	blockRows := divCeil(p.height, 32)
	subBlock := 32 / subsample
	compactStride := p.blockCols * subBlock
	compactRows := blockRows * subBlock
	compactW := divCeil(p.width, subsample)
	compactH := divCeil(p.height, subsample)

	var compactInv []uint8
	switch subsample {
	case 2:
		compactInv = zigzagInvSub2[:]
	case 4:
		compactInv = zigzagInvSub4[:]
	default:
		compactInv = zigzagInvSub8[:]
	}

	plane := flatPlane{
		data:   make([]int16, compactStride*compactRows),
		stride: compactStride,
	}
	for r := 0; r < blockRows; r++ {
		for c := 0; c < p.blockCols; c++ {
			block := &p.blocks[r*p.blockCols+c]
			baseRow := r * subBlock
			baseCol := c * subBlock
			for row := 0; row < subBlock; row++ {
				dstBase := (baseRow+row)*compactStride + baseCol
				invBase := row * subBlock
				for col := 0; col < subBlock; col++ {
					i := int(compactInv[invBase+col])
					plane.data[dstBase+col] = block[i]
				}
			}
		}
	}
	startScale := 16 / subsample
	inverseWaveletTransformFrom(&plane, compactW, compactH, 1, startScale)
	return plane
}

func isPowerOfTwo(n int) bool {
	return n > 0 && (n&(n-1)) == 0
}
