package djvu

import (
	"bytes"
	"encoding/binary"
	"testing"

)

func buildMinimalDJVU(w, h, dpi int) []byte {
	info := make([]byte, 10)
	binary.BigEndian.PutUint16(info[0:2], uint16(w))
	binary.BigEndian.PutUint16(info[2:4], uint16(h))
	info[4] = 0 // minor
	info[5] = 0 // major
	// INFO DPI is little-endian (Lizardtech DjVu Reference).
	binary.LittleEndian.PutUint16(info[6:8], uint16(dpi))
	info[8] = 22 // gamma 2.2
	info[9] = 0  // rotation

	// INFO chunk: id(4)+len(4)+data(10)+pad(0)
	infoChunk := make([]byte, 0, 18)
	infoChunk = append(infoChunk, []byte("INFO")...)
	infoChunk = append(infoChunk, 0, 0, 0, 10)
	infoChunk = append(infoChunk, info...)

	// FORM:DJVU payload = "DJVU" + INFO
	formPayload := append([]byte("DJVU"), infoChunk...)
	form := make([]byte, 0, 8+len(formPayload))
	form = append(form, []byte("FORM")...)
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(formPayload)))
	form = append(form, lenBuf[:]...)
	form = append(form, formPayload...)

	out := append([]byte("AT&T"), form...)
	return out
}

func TestParseMinimalINFO(t *testing.T) {
	data := buildMinimalDJVU(100, 200, 300)
	if !IsDjVu(data) {
		t.Fatal("IsDjVu failed")
	}
	f, err := Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if f.GetPages() != 1 {
		t.Fatalf("pages=%d", f.GetPages())
	}
	if f.PageWidth(0) != 100 || f.PageHeight(0) != 200 {
		t.Fatalf("size %dx%d", f.PageWidth(0), f.PageHeight(0))
	}
	if f.PageDPI(0) != 300 {
		t.Fatalf("dpi=%v", f.PageDPI(0))
	}
	img, err := f.RenderPageImage(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	// Render at RenderDPI scales from native 300
	if b.Dx() <= 0 || b.Dy() <= 0 {
		t.Fatalf("empty image %v", b)
	}
	if f.GetExt() != "djvu" || f.GetMime() == "" {
		t.Fatal("ext/mime")
	}
	if f.IsEncrypted() {
		t.Fatal("encrypted")
	}
}

func TestParseINFO(t *testing.T) {
	raw := make([]byte, 10)
	binary.BigEndian.PutUint16(raw[0:2], 640)
	binary.BigEndian.PutUint16(raw[2:4], 480)
	raw[4], raw[5] = 26, 0
	// DPI little-endian: bytes 2C 01 → 300 (big-endian read would wrongly yield 11265).
	binary.LittleEndian.PutUint16(raw[6:8], 300)
	raw[8] = 22
	raw[9] = byte(flagsFromOrientation(RotationCW)) // flags=5 → orient 3
	info, err := ParseINFO(raw)
	if err != nil {
		t.Fatal(err)
	}
	if info.DPI != 300 {
		t.Fatalf("dpi=%d want 300", info.DPI)
	}
	if info.Rotation != RotationCW {
		t.Fatalf("rot=%d want %d", info.Rotation, RotationCW)
	}
	w, h := info.DisplaySize()
	if w != 480 || h != 640 {
		t.Fatalf("rotated display %dx%d", w, h)
	}
}

func TestParseINFO_DPILittleEndianNotBig(t *testing.T) {
	raw := make([]byte, 10)
	binary.BigEndian.PutUint16(raw[0:2], 2747)
	binary.BigEndian.PutUint16(raw[2:4], 4288)
	raw[4], raw[5] = 26, 0
	raw[6], raw[7] = 0x2c, 0x01 // LE 300; BE would be 11265
	raw[8] = 22
	raw[9] = byte(flagsFromOrientation(RotationCCW)) // flags=6
	info, err := ParseINFO(raw)
	if err != nil {
		t.Fatal(err)
	}
	if info.DPI != 300 {
		t.Fatalf("dpi=%d want 300 (LE); BE misread would be 11265", info.DPI)
	}
	if info.Rotation != RotationCCW {
		t.Fatalf("rot=%d want %d", info.Rotation, RotationCCW)
	}
}

func TestParseINFO_Flags1IsUpright(t *testing.T) {
	// DjVuLibre encode writes flags=1 for orientation 0; must NOT treat as 90° CCW.
	raw := make([]byte, 10)
	binary.BigEndian.PutUint16(raw[0:2], 2747)
	binary.BigEndian.PutUint16(raw[2:4], 4288)
	binary.LittleEndian.PutUint16(raw[6:8], 300)
	raw[8] = 22
	raw[9] = 1
	info, err := ParseINFO(raw)
	if err != nil {
		t.Fatal(err)
	}
	if info.Rotation != RotationNone {
		t.Fatalf("flags=1 rot=%d want 0 (upright)", info.Rotation)
	}
	w, h := info.DisplaySize()
	if w != 2747 || h != 4288 {
		t.Fatalf("display %dx%d want 2747x4288 portrait", w, h)
	}
}

func TestParseTextLayerSimple(t *testing.T) {
	// text_len=5 "Hello", version=0, no zones
	data := []byte{0, 0, 5, 'H', 'e', 'l', 'l', 'o', 0}
	tl, err := ParseTextLayer(data, 100)
	if err != nil {
		t.Fatal(err)
	}
	if tl.Text != "Hello" {
		t.Fatalf("text=%q", tl.Text)
	}
}

func TestParseBundledDJVMInline(t *testing.T) {
	data := buildBundledDJVM()
	f, err := Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if f.GetPages() != 1 {
		t.Fatalf("pages=%d want 1", f.GetPages())
	}
	if f.PageWidth(0) != 100 || f.PageHeight(0) != 200 {
		t.Fatalf("size %dx%d", f.PageWidth(0), f.PageHeight(0))
	}
}



func buildBundledDJVM() []byte {
	pageInfo := make([]byte, 10)
	binary.BigEndian.PutUint16(pageInfo[0:2], 100)
	binary.BigEndian.PutUint16(pageInfo[2:4], 200)
	binary.LittleEndian.PutUint16(pageInfo[6:8], 300)

	pageChunk := append([]byte("INFO"), 0, 0, 0, 10)
	pageChunk = append(pageChunk, pageInfo...)
	pageForm := append([]byte("DJVU"), pageChunk...)
	pageFormWrap := append([]byte("FORM"), 0, 0, 0, 0)
	binary.BigEndian.PutUint32(pageFormWrap[4:8], uint32(len(pageForm)))
	pageFormWrap = append(pageFormWrap, pageForm...)

	// DIRM: bundled, 1 page, zero offset (inline FORM child used)
	dirmPayload := []byte{0x81, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00}
	dirmChunk := append([]byte("DIRM"), 0, 0, 0, 0)
	binary.BigEndian.PutUint32(dirmChunk[4:8], uint32(len(dirmPayload)))
	dirmChunk = append(dirmChunk, dirmPayload...)
	if len(dirmChunk)%2 != 0 {
		dirmChunk = append(dirmChunk, 0) // IFF odd-size pad before next chunk
	}

	djvmBody := append([]byte("DJVM"), dirmChunk...)
	djvmBody = append(djvmBody, pageFormWrap...)

	out := []byte("AT&TFORM")
	out = append(out, make([]byte, 4)...)
	binary.BigEndian.PutUint32(out[8:12], uint32(len(djvmBody)))
	out = append(out, djvmBody...)
	return out
}
