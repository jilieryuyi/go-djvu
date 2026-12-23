package djvu

// numContext is a binary-tree arena for variable-length integer decoding.
type numContext struct {
	ctx   []byte
	left  []uint32
	right []uint32
}

func newNumContext() *numContext {
	return &numContext{
		ctx:   []byte{0, 0},
		left:  []uint32{0, 0},
		right: []uint32{0, 0},
	}
}

func (n *numContext) root() int { return 1 }

func (n *numContext) getLeft(node int) int {
	if n.left[node] == 0 {
		idx := uint32(len(n.ctx))
		n.ctx = append(n.ctx, 0)
		n.left = append(n.left, 0)
		n.right = append(n.right, 0)
		n.left[node] = idx
	}
	return int(n.left[node])
}

func (n *numContext) getRight(node int) int {
	if n.right[node] == 0 {
		idx := uint32(len(n.ctx))
		n.ctx = append(n.ctx, 0)
		n.left = append(n.left, 0)
		n.right = append(n.right, 0)
		n.right[node] = idx
	}
	return int(n.right[node])
}

func decodeNum(zp *ZpDecoder, ctx *numContext, low, high int32) int32 {
	negative := false
	cutoff := int32(0)
	phase := uint32(1)
	rng := uint32(0xffffffff)
	node := ctx.root()

	for rng != 1 {
		var decision bool
		if low >= cutoff {
			decision = true
		} else if high >= cutoff {
			decision = zp.DecodeBit(&ctx.ctx[node])
		} else {
			decision = false
		}

		if decision {
			node = ctx.getRight(node)
		} else {
			node = ctx.getLeft(node)
		}

		switch phase {
		case 1:
			negative = !decision
			if negative {
				temp := -low - 1
				low = -high - 1
				high = temp
			}
			phase = 2
			cutoff = 1
		case 2:
			if !decision {
				phase = 3
				rng = uint32((cutoff + 1) / 2)
				if rng == 1 {
					cutoff = 0
				} else {
					cutoff -= int32(rng / 2)
				}
			} else {
				cutoff = cutoff*2 + 1
			}
		case 3:
			rng /= 2
			if rng == 0 {
				rng = 1
			}
			if rng != 1 {
				if !decision {
					cutoff -= int32(rng / 2)
				} else {
					cutoff += int32(rng / 2)
				}
			} else if !decision {
				cutoff--
			}
		default:
			if rng > 0 {
				rng--
			}
		}
	}

	if negative {
		return -cutoff - 1
	}
	return cutoff
}
