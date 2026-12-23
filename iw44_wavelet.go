package djvu

// flatPlane is a row-major i16 coefficient buffer with optional stride padding.
type flatPlane struct {
	data   []int16
	stride int
}

func inverseWaveletTransform(plane *flatPlane, width, height, subsample int) {
	inverseWaveletTransformFrom(plane, width, height, subsample, 16)
}

func inverseWaveletTransformFrom(plane *flatPlane, width, height, subsample, startScale int) {
	stride := plane.stride
	data := plane.data
	s := startScale
	sDegree := 0
	for t := startScale; t > 1; t >>= 1 {
		sDegree++
	}

	st0 := make([]int32, width)
	st1 := make([]int32, width)
	st2 := make([]int32, width)

	for s >= subsample {
		sd := sDegree

		// Column pass (transposed).
		{
			kmax := (height - 1) >> sd
			border := kmax - 3
			if border < 0 {
				border = 0
			}
			numCols := divCeil(width, s)

			for i := range st0[:numCols] {
				st0[i] = 0
			}
			for i := range st1[:numCols] {
				st1[i] = 0
			}
			if kmax >= 1 {
				off := (1 << sd) * stride
				for ci, col := 0, 0; col < width; col, ci = col+s, ci+1 {
					st2[ci] = int32(data[off+col])
				}
			} else {
				for i := range st2[:numCols] {
					st2[i] = 0
				}
			}

			k := 0
			for k+3 <= kmax {
				kOff := (k << sd) * stride
				n3Off := ((k + 3) << sd) * stride
				for ci, col := 0, 0; col < width; col, ci = col+s, ci+1 {
					p3 := st0[ci]
					p1 := st1[ci]
					n1 := st2[ci]
					n3 := int32(data[n3Off+col])
					a := p1 + n1
					c := p3 + n3
					idx := kOff + col
					data[idx] = int16(int32(data[idx]) - (((a << 3) + a - c + 16) >> 5))
					st0[ci] = p1
					st1[ci] = n1
					st2[ci] = n3
				}
				k += 2
			}
			for k <= kmax {
				kOff := (k << sd) * stride
				for ci, col := 0, 0; col < width; col, ci = col+s, ci+1 {
					p3 := st0[ci]
					p1 := st1[ci]
					n1 := st2[ci]
					a := p1 + n1
					idx := kOff + col
					data[idx] = int16(int32(data[idx]) - (((a << 3) + a - p3 + 16) >> 5))
					st0[ci] = p1
					st1[ci] = n1
					st2[ci] = 0
				}
				k += 2
			}

			if kmax >= 1 {
				k := 1
				km1Off := 0
				kOff := (1 << sd) * stride
				if 2 <= kmax {
					kp1Off := (2 << sd) * stride
					for ci, col := 0, 0; col < width; col, ci = col+s, ci+1 {
						p := int32(data[km1Off+col])
						n := int32(data[kp1Off+col])
						idx := kOff + col
						data[idx] = int16(int32(data[idx]) + ((p + n + 1) >> 1))
						st0[ci] = p
						st1[ci] = n
					}
				} else {
					for ci, col := 0, 0; col < width; col, ci = col+s, ci+1 {
						p := int32(data[km1Off+col])
						idx := kOff + col
						data[idx] = int16(int32(data[idx]) + p)
						st0[ci] = p
						st1[ci] = 0
					}
				}

				if border >= 3 {
					off := (4 << sd) * stride
					for ci, col := 0, 0; col < width; col, ci = col+s, ci+1 {
						st2[ci] = int32(data[off+col])
					}
				}

				k = 3
				for k <= border {
					kOff := (k << sd) * stride
					n3Off := ((k + 3) << sd) * stride
					for ci, col := 0, 0; col < width; col, ci = col+s, ci+1 {
						p3 := st0[ci]
						p1 := st1[ci]
						n1 := st2[ci]
						n3 := int32(data[n3Off+col])
						a := p1 + n1
						idx := kOff + col
						data[idx] = int16(int32(data[idx]) + (((a << 3) + a - (p3 + n3) + 8) >> 4))
						st0[ci] = p1
						st1[ci] = n1
						st2[ci] = n3
					}
					k += 2
				}

				for k <= kmax {
					kOff := (k << sd) * stride
					if k < kmax {
						for ci := 0; ci < numCols; ci++ {
							p := st1[ci]
							n := st2[ci]
							col := ci * s
							idx := kOff + col
							data[idx] = int16(int32(data[idx]) + ((p + n + 1) >> 1))
							st1[ci] = n
							st2[ci] = 0
						}
					} else {
						for ci := 0; ci < numCols; ci++ {
							p := st1[ci]
							col := ci * s
							idx := kOff + col
							data[idx] = int16(int32(data[idx]) + p)
							st1[ci] = st2[ci]
							st2[ci] = 0
						}
					}
					k += 2
				}
			}
		}

		rowPassInner(data, width, height, stride, s, sd)
		s >>= 1
		if sDegree > 0 {
			sDegree--
		}
	}
}

func rowPassInner(data []int16, width, height, stride, s, sd int) {
	kmax := (width - 1) >> sd
	border := kmax - 3
	if border < 0 {
		border = 0
	}

	for row := 0; row < height; row += s {
		off := row * stride

		var prev1, next1, next3 int32
		if kmax >= 1 {
			next3 = int32(data[off+(1<<sd)])
		}
		k := 0
		for k <= kmax {
			prev3 := prev1
			prev1 = next1
			next1 = next3
			if k+3 <= kmax {
				next3 = int32(data[off+((k+3)<<sd)])
			} else {
				next3 = 0
			}
			a := prev1 + next1
			c := prev3 + next3
			idx := off + (k << sd)
			data[idx] = int16(int32(data[idx]) - (((a << 3) + a - c + 16) >> 5))
			k += 2
		}

		if kmax >= 1 {
			k := 1
			prev1 = int32(data[off+((k-1)<<sd)])
			if k < kmax {
				next1 = int32(data[off+((k+1)<<sd)])
				idx := off + (k << sd)
				data[idx] = int16(int32(data[idx]) + ((prev1 + next1 + 1) >> 1))
			} else {
				idx := off + (k << sd)
				data[idx] = int16(int32(data[idx]) + prev1)
			}

			if border >= 3 {
				next3 = int32(data[off+((k+3)<<sd)])
			} else {
				next3 = 0
			}

			k = 3
			for k <= border {
				prev3 := prev1
				prev1 = next1
				next1 = next3
				next3 = int32(data[off+((k+3)<<sd)])
				a := prev1 + next1
				idx := off + (k << sd)
				data[idx] = int16(int32(data[idx]) + (((a << 3) + a - (prev3 + next3) + 8) >> 4))
				k += 2
			}

			for k <= kmax {
				prev1 = next1
				next1 = next3
				next3 = 0
				idx := off + (k << sd)
				if k < kmax {
					data[idx] = int16(int32(data[idx]) + ((prev1 + next1 + 1) >> 1))
				} else {
					data[idx] = int16(int32(data[idx]) + prev1)
				}
				k += 2
			}
		}
	}
}
