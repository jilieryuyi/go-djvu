package djvu

import "errors"

// JB2 decoding errors.
var (
	ErrJb2Truncated             = errors.New("JB2 stream is truncated")
	ErrJb2BadHeaderFlag         = errors.New("JB2: bad flag bit in header")
	ErrJb2InheritedDictTooLarge = errors.New("JB2: inherited dict length exceeds shared dict size")
	ErrJb2MissingSharedDict     = errors.New("JB2: stream requires shared dict but none provided")
	ErrJb2ImageTooLarge         = errors.New("JB2: image dimensions too large")
	ErrJb2EmptyDictReference    = errors.New("JB2: dict reference with empty dict")
	ErrJb2InvalidSymbolIndex    = errors.New("JB2: decoded symbol index out of dictionary range")
	ErrJb2UnknownRecordType     = errors.New("JB2: unknown record type")
	ErrJb2UnexpectedDictRecord  = errors.New("JB2: unexpected record type in dict stream")
	ErrJb2ZpInitFailed          = errors.New("JB2: insufficient data to initialize ZP coder")
	ErrJb2TooManyRecords        = errors.New("JB2: record count exceeds safety limit")
)

const (
	maxSymbolPixels      = 16 * 1024 * 1024
	maxTotalSymbolPixels = 256 * 1024 * 1024
	maxPageSymbolPixels  = 16 * 1024 * 1024
	maxTotalBlitPixels   = 256 * 1024 * 1024
	maxRecords           = 65536
	maxPagePixels        = 64 * 1024 * 1024
	zpEOFSlackBytes      = 16
)

// Jb2Dict is a shared JB2 symbol dictionary decoded from a Djbz chunk.
type Jb2Dict struct {
	symbols []jbm
}

// DecodeJb2Dict decodes a Djbz dictionary stream.
func DecodeJb2Dict(data []byte) (*Jb2Dict, error) {
	return decodeJb2Dict(data, nil)
}

// DecodeJb2DictInherited decodes a Djbz stream inheriting symbols from parent.
func DecodeJb2DictInherited(data []byte, inherited *Jb2Dict) (*Jb2Dict, error) {
	return decodeJb2Dict(data, inherited)
}

// DecodeJb2 decodes a Sjbz image stream into a Bitmap.
func DecodeJb2(data []byte, shared *Jb2Dict) (*Bitmap, error) {
	pool := make([]byte, 0)
	return decodeJb2Image(data, shared, &pool)
}
