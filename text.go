package djvu

import (
	"errors"
	"unicode/utf8"
)

// Text zone kinds (DjVu TXTa/TXTz).
const (
	ZonePage = iota + 1
	ZoneColumn
	ZoneRegion
	ZonePara
	ZoneLine
	ZoneWord
	ZoneCharacter
)

const (
	maxZoneDepth = 64
	// MaxTextZones bounds the total OCR hierarchy nodes in one page.
	MaxTextZones = 100000
)

// TextRect is a top-left-origin bounding box in page pixels.
type TextRect struct {
	X, Y, W, H int
}

// TextZone is one node in the OCR/text hierarchy.
type TextZone struct {
	Kind     int
	Rect     TextRect
	Text     string
	Children []TextZone
}

// TextLayer is the decoded TXTa/TXTz payload for a page.
type TextLayer struct {
	Text  string
	Zones []TextZone
}

var (
	ErrTextTooShort    = errors.New("text layer data too short")
	ErrTextOverflow    = errors.New("text length overflows data")
	ErrTextZoneTrunc   = errors.New("text zone truncated")
	ErrTextUnknownZone = errors.New("unknown text zone type")
	ErrTextZoneTooDeep = errors.New("text zone tree too deep")
	ErrTextTooManyZones = errors.New("text layer exceeds the maximum zone count")
)

// ParseTextLayer parses a TXTa payload (or BZZ-decompressed TXTz) using pageHeight
// to remap DjVu bottom-left coordinates to top-left.
func ParseTextLayer(data []byte, pageHeight int) (*TextLayer, error) {
	if len(data) < 3 {
		return nil, ErrTextTooShort
	}
	pos := 0
	textLen := readU24(data, &pos)
	if pos+textLen > len(data) {
		return nil, ErrTextOverflow
	}
	raw := data[pos : pos+textLen]
	pos += textLen
	text := string(raw)
	if !utf8.Valid(raw) {
		text = string(decodeLatin1(raw))
	}
	if pos < len(data) {
		pos++ // version byte
	}
	layer := &TextLayer{Text: text}
	remaining := MaxTextZones
	var prev *zoneCtx
	for pos < len(data) {
		z, err := parseZone(data, &pos, nil, prev, text, pageHeight, 0, &remaining)
		if err != nil {
			if errors.Is(err, ErrTextZoneTrunc) && len(layer.Zones) > 0 {
				break
			}
			return nil, err
		}
		layer.Zones = append(layer.Zones, z)
		prev = zoneCtxFrom(&z, pageHeight)
	}
	return layer, nil
}

type zoneCtx struct {
	x, y, w, h int
	textStart  int
	textLen    int
}

func zoneCtxFrom(z *TextZone, pageHeight int) *zoneCtx {
	blY := pageHeight - (z.Rect.Y + z.Rect.H)
	return &zoneCtx{
		x: z.Rect.X, y: blY, w: z.Rect.W, h: z.Rect.H,
		textStart: 0, textLen: len(z.Text),
	}
}

func parseZone(data []byte, pos *int, parent, prev *zoneCtx, full string, pageHeight, depth int, remaining *int) (TextZone, error) {
	if depth > maxZoneDepth {
		return TextZone{}, ErrTextZoneTooDeep
	}
	if remaining == nil || *remaining <= 0 {
		return TextZone{}, ErrTextTooManyZones
	}
	*remaining--
	if *pos >= len(data) {
		return TextZone{}, ErrTextZoneTrunc
	}
	typ := int(data[*pos])
	*pos++
	if typ < ZonePage || typ > ZoneCharacter {
		return TextZone{}, ErrTextUnknownZone
	}
	x, ok := readI16Biased(data, pos)
	if !ok {
		return TextZone{}, ErrTextZoneTrunc
	}
	y, ok := readI16Biased(data, pos)
	if !ok {
		return TextZone{}, ErrTextZoneTrunc
	}
	w, ok := readI16Biased(data, pos)
	if !ok {
		return TextZone{}, ErrTextZoneTrunc
	}
	h, ok := readI16Biased(data, pos)
	if !ok {
		return TextZone{}, ErrTextZoneTrunc
	}
	textStart, ok := readI16Biased(data, pos)
	if !ok {
		return TextZone{}, ErrTextZoneTrunc
	}
	textLen, ok := readI24(data, pos)
	if !ok {
		return TextZone{}, ErrTextZoneTrunc
	}

	if prev != nil {
		switch typ {
		case ZonePage, ZonePara, ZoneLine:
			x += prev.x
			y = prev.y - (y + h)
		default:
			x += prev.x + prev.w
			y += prev.y
		}
		textStart += prev.textStart + prev.textLen
	} else if parent != nil {
		x += parent.x
		y = parent.y + parent.h - (y + h)
		textStart += parent.textStart
	}

	tlY := pageHeight - (y + h)
	if tlY < 0 {
		tlY = 0
	}
	if x < 0 {
		x = 0
	}
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}

	ts := textStart
	if ts < 0 {
		ts = 0
	}
	tl := textLen
	if tl < 0 {
		tl = 0
	}
	zoneText := sliceText(full, ts, tl)

	nChildren, ok := readI24(data, pos)
	if !ok {
		return TextZone{}, ErrTextZoneTrunc
	}
	if nChildren < 0 {
		nChildren = 0
	}
	if nChildren > *remaining {
		return TextZone{}, ErrTextTooManyZones
	}

	ctx := &zoneCtx{x: x, y: y, w: w, h: h, textStart: textStart, textLen: textLen}
	z := TextZone{
		Kind: typ,
		Rect: TextRect{X: x, Y: tlY, W: w, H: h},
		Text: zoneText,
	}
	var prevChild *zoneCtx
	for i := 0; i < nChildren; i++ {
		child, err := parseZone(data, pos, ctx, prevChild, full, pageHeight, depth+1, remaining)
		if err != nil {
			return TextZone{}, err
		}
		z.Children = append(z.Children, child)
		prevChild = zoneCtxFrom(&child, pageHeight)
		prevChild.textStart = ts
		prevChild.textLen = tl
	}
	return z, nil
}

func sliceText(s string, start, length int) string {
	// Work directly on the immutable string: converting the full text to []byte
	// for every zone makes parsing a large OCR tree needlessly quadratic in
	// copied bytes and allocation volume.
	if start < 0 {
		start = 0
	}
	if length <= 0 || start >= len(s) {
		return ""
	}
	end := len(s)
	if length < len(s)-start {
		end = start + length
	}
	for start > 0 && !utf8.RuneStart(s[start]) {
		start--
	}
	for end < len(s) && !utf8.RuneStart(s[end]) {
		end++
	}
	return s[start:end]
}

func decodeLatin1(b []byte) []rune {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return r
}

func readU24(data []byte, pos *int) int {
	if *pos+3 > len(data) {
		return 0
	}
	v := int(data[*pos])<<16 | int(data[*pos+1])<<8 | int(data[*pos+2])
	*pos += 3
	return v
}

func readI16Biased(data []byte, pos *int) (int, bool) {
	if *pos+2 > len(data) {
		return 0, false
	}
	raw := int(data[*pos])<<8 | int(data[*pos+1])
	*pos += 2
	return raw - 0x8000, true
}

func readI24(data []byte, pos *int) (int, bool) {
	if *pos+3 > len(data) {
		return 0, false
	}
	v := int(data[*pos])<<16 | int(data[*pos+1])<<8 | int(data[*pos+2])
	*pos += 3
	// sign-extend 24-bit
	if v&0x800000 != 0 {
		v |= ^0xffffff
	}
	return v, true
}
