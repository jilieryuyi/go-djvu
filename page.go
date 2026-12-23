package djvu

import (
	"bytes"
	"fmt"
)

// Page is one FORM:DJVU (or photo FORM) page.
type Page struct {
	id       string
	form     *Chunk
	Info     PageInfo
	shared   map[string]*Chunk
	dict     *Jb2Dict // cached shared dict from INCL
	dictErr  error
	dictDone bool
}

func newPageFromFORM(form *Chunk, shared map[string]*Chunk) (*Page, error) {
	if form == nil || form.FormType != FormDJVU {
		return nil, fmt.Errorf("%w: expected FORM:DJVU", ErrUnsupportedForm)
	}
	p := &Page{form: form, shared: shared}
	infoChunk := p.findChunk("INFO")
	if infoChunk == nil {
		return nil, ErrINFOTooShort
	}
	info, err := ParseINFO(infoChunk.Data)
	if err != nil {
		return nil, err
	}
	p.Info = info
	return p, nil
}

func newPageFromPhotoFORM(form *Chunk) (*Page, error) {
	// BM44/PM44: IW44 without INFO — invent INFO from first IW44 header.
	p := &Page{form: form, shared: nil}
	dec := NewIW44Decoder()
	for i := range form.Children {
		c := &form.Children[i]
		if c.ID == "BM44" || c.ID == "PM44" || c.ID == "BG44" {
			if err := dec.DecodeChunk(c.Data); err != nil {
				return nil, err
			}
		}
	}
	if dec.Width == 0 || dec.Height == 0 {
		return nil, ErrINFOZeroSize
	}
	p.Info = PageInfo{Width: dec.Width, Height: dec.Height, DPI: 100, Gamma: 2.2}
	return p, nil
}

func (p *Page) findChunk(id string) *Chunk {
	if p == nil || p.form == nil {
		return nil
	}
	for i := range p.form.Children {
		c := &p.form.Children[i]
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (p *Page) findChunks(id string) [][]byte {
	var out [][]byte
	if p == nil || p.form == nil {
		return out
	}
	for i := range p.form.Children {
		c := &p.form.Children[i]
		if c.ID == id {
			out = append(out, c.Data)
		}
	}
	return out
}

func (p *Page) chunkPayload(zID, aID string) ([]byte, error) {
	if c := p.findChunk(zID); c != nil {
		return BzzDecode(c.Data)
	}
	if c := p.findChunk(aID); c != nil {
		return append([]byte(nil), c.Data...), nil
	}
	return nil, nil
}

func (p *Page) inclID() string {
	c := p.findChunk("INCL")
	if c == nil {
		return ""
	}
	return string(trimNUL(c.Data))
}

func (p *Page) sharedDict() (*Jb2Dict, error) {
	if p.dictDone {
		return p.dict, p.dictErr
	}
	p.dictDone = true
	id := p.inclID()
	if id == "" || p.shared == nil {
		return nil, nil
	}
	form := p.shared[id]
	if form == nil {
		// try match without path extras
		for k, v := range p.shared {
			if k == id || bytes.Equal([]byte(k), []byte(id)) {
				form = v
				break
			}
		}
	}
	if form == nil {
		p.dictErr = fmt.Errorf("INCL %q not found", id)
		return nil, p.dictErr
	}
	var dict *Jb2Dict
	for i := range form.Children {
		c := &form.Children[i]
		if c.ID == "Djbz" {
			d, err := DecodeJb2DictInherited(c.Data, dict)
			if err != nil {
				p.dictErr = err
				return nil, err
			}
			dict = d
		}
	}
	// Also allow Djbz on the page itself before Sjbz
	p.dict = dict
	return dict, nil
}

func (p *Page) pageDict() (*Jb2Dict, error) {
	shared, err := p.sharedDict()
	if err != nil {
		return nil, err
	}
	dict := shared
	for i := range p.form.Children {
		c := &p.form.Children[i]
		if c.ID == "Djbz" {
			d, err := DecodeJb2DictInherited(c.Data, dict)
			if err != nil {
				return nil, err
			}
			dict = d
		}
	}
	return dict, nil
}

// TextLayer returns the OCR/text layer if present.
func (p *Page) TextLayer() (*TextLayer, error) {
	data, err := p.chunkPayload("TXTz", "TXTa")
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, nil
	}
	return ParseTextLayer(data, p.Info.Height)
}

// PlainText returns concatenated text layer content.
func (p *Page) PlainText() (string, error) {
	tl, err := p.TextLayer()
	if err != nil || tl == nil {
		return "", err
	}
	return tl.Text, nil
}
