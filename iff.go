// Package djvu implements DjVu document parsing.
package djvu

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	magic       = "AT&T"
	maxIFFDepth = 64
)

// Known secondary FORM types in DjVu IFF containers.
const (
	FormDJVU = "DJVU"
	FormDJVM = "DJVM"
	FormDJVI = "DJVI"
	FormTHUM = "THUM"
	FormBM44 = "BM44"
	FormPM44 = "PM44"
)

var (
	// ErrTooShort indicates the input is shorter than a valid IFF header.
	ErrTooShort = errors.New("input is too short to be a valid IFF file")
	// ErrBadMagic indicates the AT&T prefix is missing or wrong.
	ErrBadMagic = errors.New("bad magic bytes: expected AT&T")
	// ErrTruncated indicates the stream ended before a chunk completed.
	ErrTruncated = errors.New("unexpected end of input (truncated IFF data)")
	// ErrInvalidLength indicates a malformed length field.
	ErrInvalidLength = errors.New("invalid length")
	// ErrDepthLimit indicates FORM nesting exceeded the safety bound.
	ErrDepthLimit = errors.New("IFF FORM nesting exceeds the maximum depth")
)

// Chunk is one IFF chunk: a FORM container or a leaf data block.
//
// FORM chunks set FormType (e.g. "DJVU", "DJVM") and Children; leaf chunks set
// ID and Data. Data is a zero-copy view into the buffer passed to ParseIFF.
type Chunk struct {
	ID       string // 4-character chunk identifier
	Data     []byte // payload for leaf chunks
	FormType string // secondary type for FORM chunks
	Children []Chunk
}

// ParseIFF parses a DjVu IFF byte stream beginning with the AT&T magic prefix.
// The returned chunk is the root FORM container.
func ParseIFF(data []byte) (*Chunk, error) {
	if len(data) < 16 {
		return nil, ErrTooShort
	}
	if string(data[:4]) != magic {
		return nil, fmt.Errorf("%w: got %q", ErrBadMagic, string(data[:4]))
	}
	if string(data[4:8]) != "FORM" {
		return nil, ErrTruncated
	}

	root, _, err := parseChunk(data[4:], 0)
	if err != nil {
		return nil, err
	}
	if root.ID != "FORM" {
		return nil, ErrTruncated
	}
	return root, nil
}

// IsDjVu reports whether data begins with AT&T, FORM, and a DJVU or DJVM type.
func IsDjVu(data []byte) bool {
	if len(data) < 16 {
		return false
	}
	if string(data[:4]) != magic {
		return false
	}
	if string(data[4:8]) != "FORM" {
		return false
	}
	formType := string(data[12:16])
	return formType == FormDJVU || formType == FormDJVM
}

func parseChunk(data []byte, depth int) (*Chunk, int, error) {
	if depth > maxIFFDepth {
		return nil, 0, ErrDepthLimit
	}
	if len(data) < 8 {
		return nil, 0, ErrTruncated
	}

	id := string(data[0:4])
	length := binary.BigEndian.Uint32(data[4:8])

	payloadStart := 8
	payloadEnd64 := uint64(payloadStart) + uint64(length)
	if payloadEnd64 > uint64(len(data)) {
		return nil, 0, ErrTruncated
	}
	payloadEnd := int(payloadEnd64)

	total := 8 + int(length)
	paddedTotal := total + total%2
	if paddedTotal > len(data) {
		// Padding byte may sit just past the caller's slice when trailing junk
		// is tolerated; only the chunk header + payload must be present.
		if payloadEnd > len(data) {
			return nil, 0, ErrTruncated
		}
		paddedTotal = total
	}

	if id == "FORM" {
		if length < 4 {
			return nil, 0, ErrInvalidLength
		}
		formType := string(data[payloadStart : payloadStart+4])
		children, err := parseChildren(data, payloadStart+4, payloadEnd, depth+1)
		if err != nil {
			return nil, 0, err
		}
		return &Chunk{
			ID:       "FORM",
			FormType: formType,
			Children: children,
		}, paddedTotal, nil
	}

	return &Chunk{
		ID:   id,
		Data: data[payloadStart:payloadEnd],
	}, paddedTotal, nil
}

func parseChildren(data []byte, start, end, depth int) ([]Chunk, error) {
	var chunks []Chunk
	pos := start
	for pos < end {
		if pos+8 > end {
			// Tolerate short trailing fragments inside a FORM, matching DjVuLibre.
			break
		}
		chunk, consumed, err := parseChunk(data[pos:], depth)
		if err != nil {
			return nil, err
		}
		chunks = append(chunks, *chunk)
		pos += consumed
	}
	return chunks, nil
}
