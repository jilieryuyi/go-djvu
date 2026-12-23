package djvu

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const dirmBundledFlag = 0x80

// DirmComponentKind classifies a DJVM directory entry.
type DirmComponentKind int

const (
	DirmShared DirmComponentKind = iota
	DirmPage
	DirmThumbnail
)

// DirmComponent is one DIRM entry after BZZ metadata decode.
type DirmComponent struct {
	Kind DirmComponentKind
	ID   string
	Size uint32
}

// DirmPayload is the decoded DIRM chunk (offsets + raw BZZ metadata tail).
type DirmPayload struct {
	Flags    byte
	NFiles   uint16
	Offsets  []uint32
	Metadata []byte
}

var (
	ErrDIRMTooShort   = errors.New("DIRM chunk too short")
	ErrDIRMTruncated  = errors.New("DIRM chunk truncated")
	ErrDIRMIndirect   = errors.New("indirect DJVM documents are not supported")
	ErrDIRMBadOffsets = errors.New("DIRM offset table invalid")
)

// IsBundled reports whether the document embeds page FORMs (offset table present).
func (d *DirmPayload) IsBundled() bool {
	return d.Flags&dirmBundledFlag != 0
}

// ParseDIRM decodes a DIRM chunk payload.
func ParseDIRM(data []byte) (*DirmPayload, error) {
	if len(data) < 3 {
		return nil, ErrDIRMTooShort
	}
	flags := data[0]
	nfiles := binary.BigEndian.Uint16(data[1:3])
	pos := 3
	var offsets []uint32
	if flags&dirmBundledFlag != 0 {
		need := int(nfiles) * 4
		if pos+need > len(data) {
			return nil, ErrDIRMTruncated
		}
		offsets = make([]uint32, nfiles)
		for i := 0; i < int(nfiles); i++ {
			offsets[i] = binary.BigEndian.Uint32(data[pos : pos+4])
			pos += 4
		}
	}
	return &DirmPayload{
		Flags:    flags,
		NFiles:   nfiles,
		Offsets:  offsets,
		Metadata: append([]byte(nil), data[pos:]...),
	}, nil
}

// Components decodes BZZ metadata into typed entries (lenient on decode failure).
func (d *DirmPayload) Components() []DirmComponent {
	n := int(d.NFiles)
	meta, err := BzzDecode(d.Metadata)
	if err != nil || len(meta) < n*3+n {
		out := make([]DirmComponent, n)
		for i := range out {
			out[i] = DirmComponent{Kind: DirmPage, ID: fmt.Sprintf("p%04d", i)}
		}
		return out
	}
	flagsStart := n * 3
	pos := flagsStart + n
	out := make([]DirmComponent, 0, n)
	for i := 0; i < n; i++ {
		flag := meta[flagsStart+i]
		kind := DirmShared
		switch flag & 0x3f {
		case 1:
			kind = DirmPage
		case 2:
			kind = DirmThumbnail
		}
		size := uint32(meta[i*3])<<16 | uint32(meta[i*3+1])<<8 | uint32(meta[i*3+2])
		id := readCString(meta, &pos)
		if flag&0x80 != 0 {
			_ = readCString(meta, &pos)
		}
		if flag&0x40 != 0 {
			_ = readCString(meta, &pos)
		}
		out = append(out, DirmComponent{Kind: kind, ID: id, Size: size})
	}
	return out
}

func readCString(data []byte, pos *int) string {
	if *pos >= len(data) {
		return ""
	}
	start := *pos
	for *pos < len(data) && data[*pos] != 0 {
		*pos++
	}
	s := string(data[start:*pos])
	if *pos < len(data) {
		*pos++ // skip NUL
	}
	return s
}
