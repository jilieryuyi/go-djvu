package djvu

import (
	"errors"
	"fmt"
	"io"
)

// File is a parsed DjVu document (single-page DJVU or bundled DJVM).
type File struct {
	raw      []byte
	root     *Chunk
	pages    []*Page
	shared   map[string]*Chunk // DJVI components by INCL id
	dirm     *DirmPayload
	navmData []byte // raw NAVM (possibly BZZ) for bookmarks
}

// Document is an alias for File (pdf-aligned naming).
type Document = File

var (
	ErrParameterRequired = errors.New("parameter is required")
	ErrNoPages           = errors.New("djvu document has no pages")
	ErrPageIndex         = errors.New("page index out of range")
	ErrUnsupportedForm   = errors.New("unsupported DjVu FORM type")
	ErrDIRMComponentCount = errors.New("DIRM component count does not match bundled FORM count")
)

// Parse reads and parses a DjVu document. Input is bounded by MaxDocumentBytes
// because the parser retains the complete source buffer for zero-copy chunks.
func Parse(src io.Reader) (*File, error) {
	if src == nil {
		return nil, ErrParameterRequired
	}
	data, err := io.ReadAll(io.LimitReader(src, MaxDocumentBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > MaxDocumentBytes {
		return nil, ErrDocumentTooLarge
	}
	if len(data) == 0 {
		return nil, ErrParameterRequired
	}
	root, err := ParseIFF(data)
	if err != nil {
		return nil, err
	}
	f := &File{
		raw:    data,
		root:   root,
		shared: make(map[string]*Chunk),
	}
	switch root.FormType {
	case FormDJVU:
		p, err := newPageFromFORM(root, nil)
		if err != nil {
			return nil, err
		}
		f.pages = []*Page{p}
	case FormDJVM:
		if err := f.parseDJVM(); err != nil {
			return nil, err
		}
	case FormBM44, FormPM44:
		p, err := newPageFromPhotoFORM(root)
		if err != nil {
			return nil, err
		}
		f.pages = []*Page{p}
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedForm, root.FormType)
	}
	if len(f.pages) == 0 {
		return nil, ErrNoPages
	}
	return f, nil
}

func (f *File) parseDJVM() error {
	var dirmChunk *Chunk
	for i := range f.root.Children {
		c := &f.root.Children[i]
		switch c.ID {
		case "DIRM":
			dirmChunk = c
		case "NAVM":
			f.navmData = c.Data
		case "FORM":
			// may be walked via offsets; also collect for fallback
		}
	}
	if dirmChunk == nil {
		// Fallback: collect nested FORM:DJVU in order
		for i := range f.root.Children {
			c := &f.root.Children[i]
			if c.ID == "FORM" && c.FormType == FormDJVU {
				p, err := newPageFromFORM(c, f.shared)
				if err != nil {
					return err
				}
				f.pages = append(f.pages, p)
			} else if c.ID == "FORM" && c.FormType == FormDJVI {
				id := firstINCLID(c)
				if id == "" {
					id = fmt.Sprintf("shared%d", len(f.shared))
				}
				f.shared[id] = c
			}
		}
		return nil
	}

	dirm, err := ParseDIRM(dirmChunk.Data)
	if err != nil {
		return err
	}
	f.dirm = dirm
	if !dirm.IsBundled() {
		return ErrDIRMIndirect
	}
	comps := dirm.Components()
	subForms := collectSubForms(f.root)
	if len(subForms) > 0 {
		return f.parseBundledComponents(comps, subForms)
	}
	if len(dirm.Offsets) == 0 {
		return ErrDIRMBadOffsets
	}
	for i, off := range dirm.Offsets {
		if int(off)+8 > len(f.raw) {
			continue
		}
		ch, _, err := parseChunk(f.raw[off:], 0)
		if err != nil || ch.ID != "FORM" {
			continue
		}
		id := ""
		kind := DirmPage
		if i < len(comps) {
			id = comps[i].ID
			kind = comps[i].Kind
		}
		if err := f.ingestBundledForm(i, id, kind, ch); err != nil {
			return err
		}
	}
	return nil
}

func collectSubForms(root *Chunk) []*Chunk {
	var out []*Chunk
	if root == nil {
		return out
	}
	for i := range root.Children {
		c := &root.Children[i]
		if c.ID == "FORM" {
			out = append(out, c)
		}
	}
	return out
}

func (f *File) parseBundledComponents(comps []DirmComponent, subForms []*Chunk) error {
	if len(comps) != len(subForms) {
		return fmt.Errorf("%w: directory has %d entries, container has %d FORM chunks",
			ErrDIRMComponentCount, len(comps), len(subForms))
	}
	for i, entry := range comps {
		if err := f.ingestBundledForm(i, entry.ID, entry.Kind, subForms[i]); err != nil {
			return err
		}
	}
	return nil
}

func (f *File) ingestBundledForm(compIdx int, id string, kind DirmComponentKind, ch *Chunk) error {
	switch kind {
	case DirmThumbnail:
		return nil
	case DirmShared:
		if id == "" {
			id = firstINCLID(ch)
		}
		if id == "" {
			id = fmt.Sprintf("shared%d", compIdx)
		}
		f.shared[id] = ch
		return nil
	}
	if ch.FormType == FormDJVI {
		if id == "" {
			id = firstINCLID(ch)
		}
		if id == "" {
			id = fmt.Sprintf("shared%d", compIdx)
		}
		f.shared[id] = ch
		return nil
	}
	if ch.FormType != FormDJVU {
		return nil
	}
	p, err := newPageFromFORM(ch, f.shared)
	if err != nil {
		return err
	}
	if id != "" {
		p.id = id
	}
	f.pages = append(f.pages, p)
	return nil
}

func firstINCLID(form *Chunk) string {
	if form == nil {
		return ""
	}
	for i := range form.Children {
		c := &form.Children[i]
		if c.ID == "INCL" {
			return string(trimNUL(c.Data))
		}
	}
	return ""
}

func trimNUL(b []byte) []byte {
	for len(b) > 0 && b[len(b)-1] == 0 {
		b = b[:len(b)-1]
	}
	return b
}

// GetPages returns the number of pages.
func (f *File) GetPages() int {
	if f == nil {
		return 0
	}
	return len(f.pages)
}

// Page returns the 0-based page handle.
func (f *File) Page(i int) (*Page, error) {
	if f == nil {
		return nil, ErrParameterRequired
	}
	if i < 0 || i >= len(f.pages) {
		return nil, ErrPageIndex
	}
	return f.pages[i], nil
}

// PageWidth returns native display width in pixels.
func (f *File) PageWidth(i int) int {
	p, err := f.Page(i)
	if err != nil {
		return 0
	}
	w, _ := p.Info.DisplaySize()
	return w
}

// PageHeight returns native display height in pixels.
func (f *File) PageHeight(i int) int {
	p, err := f.Page(i)
	if err != nil {
		return 0
	}
	_, h := p.Info.DisplaySize()
	return h
}

// PageDPI returns the page DPI from INFO (default 300).
func (f *File) PageDPI(i int) float64 {
	p, err := f.Page(i)
	if err != nil {
		return 300
	}
	return float64(p.Info.DPI)
}

// GetExt returns the canonical filename extension.
func (f *File) GetExt() string { return "djvu" }

// GetMime returns the canonical DjVu media type.
func (f *File) GetMime() string { return "image/vnd.djvu" }

// IsEncrypted reports whether the document uses encryption.
func (f *File) IsEncrypted() bool { return false }
