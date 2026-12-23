package djvu

import (
	"encoding/binary"
	"errors"
)

// Page rotation from INFO flags, as orientation counts of 90° CCW
// (DjVuLibre DjVuInfo::orientation / ddjvu_page_rotation_t).
const (
	RotationNone = 0 // 0°
	RotationCCW  = 1 // 90° counter-clockwise
	Rotation180  = 2 // 180°
	RotationCW   = 3 // 270° CCW (= 90° clockwise)
)

// PageInfo is the decoded INFO chunk (DjVu v3).
type PageInfo struct {
	Width, Height int
	DPI           int
	Gamma         float64 // stored as gamma*10 in file
	VersionMajor  int
	VersionMinor  int
	Rotation      int
	Flags         int // raw flags byte (for diagnostics)
}

var (
	ErrINFOTooShort = errors.New("INFO chunk too short")
	ErrINFOZeroSize = errors.New("INFO chunk has zero width or height")
)

// ParseINFO decodes a 10-byte (or longer) INFO chunk payload.
// Layout per Lizardtech DjVu Reference / DjVuLibre DjVuInfo::decode:
//
//	width, height: uint16 big-endian (pixels)
//	dpi:           uint16 little-endian (dots per inch)
//	gamma:         uint8 (gamma*10)
//	flags:         orientation via (flags&7): 6→90°CCW, 2→180°, 5→270°CCW;
//	               0 and 1 (and other values) mean upright — NOT “1 = 90°”.
func ParseINFO(data []byte) (PageInfo, error) {
	if len(data) < 10 {
		return PageInfo{}, ErrINFOTooShort
	}
	flags := int(data[9])
	info := PageInfo{
		Width:        int(binary.BigEndian.Uint16(data[0:2])),
		Height:       int(binary.BigEndian.Uint16(data[2:4])),
		VersionMinor: int(data[4]),
		VersionMajor: int(data[5]),
		// DjVu INFO DPI is least-significant-byte first (unlike width/height).
		DPI:      int(binary.LittleEndian.Uint16(data[6:8])),
		Gamma:    float64(data[8]) / 10.0,
		Flags:    flags,
		Rotation: orientationFromFlags(flags),
	}
	if info.Width == 0 || info.Height == 0 {
		return PageInfo{}, ErrINFOZeroSize
	}
	if info.DPI <= 0 {
		info.DPI = 300
	}
	// djvumake / DjVuLibre treat dpi outside 25..6000 as invalid; clamp to default
	// so a mis-parsed file cannot shrink pages to a few CSS pixels.
	if info.DPI < 25 || info.DPI > 6000 {
		info.DPI = 300
	}
	return info, nil
}

// orientationFromFlags maps INFO flags to 0..3 CCW quarter-turns.
// Matches DjVuLibre DjVuInfo::decode (flags&7): case 6/2/5 → 1/2/3, else 0.
// Important: flags==1 is the common “upright” encoding, not 90°.
func orientationFromFlags(flags int) int {
	switch flags & 0x7 {
	case 6:
		return RotationCCW
	case 2:
		return Rotation180
	case 5:
		return RotationCW
	default:
		return RotationNone
	}
}

// flagsFromOrientation encodes orientation for INFO (DjVuLibre DjVuInfo::encode).
func flagsFromOrientation(orient int) int {
	switch orient {
	case RotationCCW:
		return 6
	case Rotation180:
		return 2
	case RotationCW:
		return 5
	default:
		return 1 // upright (DjVuLibre writes 1, not 0)
	}
}

// DisplaySize returns width/height after applying INFO rotation.
func (info PageInfo) DisplaySize() (w, h int) {
	switch info.Rotation {
	case RotationCCW, RotationCW:
		return info.Height, info.Width
	default:
		return info.Width, info.Height
	}
}
