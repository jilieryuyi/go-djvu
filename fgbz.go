package djvu

import (
	"encoding/binary"
)

// FgbzPalette is the decoded FGbz foreground color table.
type FgbzPalette struct {
	Colors  [][3]byte // RGB
	Indices []int16   // per-blit palette index (may be empty)
}

// ParseFgbz decodes an FGbz chunk (palette + optional BZZ index table).
func ParseFgbz(data []byte) FgbzPalette {
	if len(data) < 3 {
		return FgbzPalette{}
	}
	version := data[0]
	hasIndices := version&0x80 != 0
	nColors := int(binary.BigEndian.Uint16(data[1:3]))
	if nColors <= 0 {
		return FgbzPalette{}
	}
	colorBytes := nColors * 3
	colorData := data[3:]
	colors := make([][3]byte, nColors)
	for i := 0; i < nColors; i++ {
		base := i * 3
		if base+2 < len(colorData) && base+2 < colorBytes {
			// stored as BGR
			colors[i] = [3]byte{colorData[base+2], colorData[base+1], colorData[base]}
		}
	}
	var indices []int16
	if hasIndices {
		idxStart := 3 + colorBytes
		if idxStart+3 <= len(data) {
			n := int(data[idxStart])<<16 | int(data[idxStart+1])<<8 | int(data[idxStart+2])
			decoded, err := BzzDecode(data[idxStart+3:])
			if err == nil {
				capN := n
				if capN > len(decoded)/2 {
					capN = len(decoded) / 2
				}
				indices = make([]int16, 0, capN)
				for i := 0; i < n && i*2+1 < len(decoded); i++ {
					indices = append(indices, int16(binary.BigEndian.Uint16(decoded[i*2:])))
				}
			}
		}
	}
	return FgbzPalette{Colors: colors, Indices: indices}
}

// ColorAt returns the RGB for blit index i, or black if unavailable.
func (p FgbzPalette) ColorAt(blitIdx int) (r, g, b byte) {
	if len(p.Colors) == 0 {
		return 0, 0, 0
	}
	ci := 0
	if len(p.Indices) > 0 {
		if blitIdx >= 0 && blitIdx < len(p.Indices) {
			ci = int(p.Indices[blitIdx])
		}
	} else if blitIdx >= 0 && blitIdx < len(p.Colors) {
		ci = blitIdx
	}
	if ci < 0 || ci >= len(p.Colors) {
		ci = 0
	}
	c := p.Colors[ci]
	return c[0], c[1], c[2]
}
