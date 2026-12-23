package djvu

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestIFFEmptyInput(t *testing.T) {
	_, err := ParseIFF(nil)
	if !errors.Is(err, ErrTooShort) {
		t.Fatalf("ParseIFF(nil) = %v, want ErrTooShort", err)
	}
}

func TestIFFShortInput(t *testing.T) {
	_, err := ParseIFF(make([]byte, 10))
	if !errors.Is(err, ErrTooShort) {
		t.Fatalf("ParseIFF(short) = %v, want ErrTooShort", err)
	}
}

func TestIFFBadMagic(t *testing.T) {
	data := minimalDJVUBytes()
	copy(data[:4], "XXXX")
	_, err := ParseIFF(data)
	if !errors.Is(err, ErrBadMagic) {
		t.Fatalf("ParseIFF(bad magic) = %v, want ErrBadMagic", err)
	}
}

func TestIFFNonFormRoot(t *testing.T) {
	data := []byte("AT&TINFO")
	data = append(data, make([]byte, 8)...)
	_, err := ParseIFF(data)
	if !errors.Is(err, ErrTruncated) {
		t.Fatalf("ParseIFF(non-FORM root) = %v, want ErrTruncated", err)
	}
}

func TestIFFTruncatedChunk(t *testing.T) {
	data := minimalDJVUBytes()
	data = data[:len(data)-4]
	_, err := ParseIFF(data)
	if err == nil {
		t.Fatal("ParseIFF(truncated) succeeded, want error")
	}
}

func TestIFFChunkTooLong(t *testing.T) {
	var body []byte
	body = append(body, []byte("DJVU")...)
	body = append(body, []byte("INFO")...)
	body = append(body, make([]byte, 4)...)
	binary.BigEndian.PutUint32(body[len(body)-4:], 100)
	body = append(body, 0, 0)

	data := []byte("AT&TFORM")
	data = append(data, make([]byte, 4)...)
	binary.BigEndian.PutUint32(data[8:12], uint32(len(body)))
	data = append(data, body...)

	_, err := ParseIFF(data)
	if err == nil {
		t.Fatal("ParseIFF(chunk too long) succeeded, want error")
	}
}

func TestIFFMinimalDJVU(t *testing.T) {
	data := minimalDJVUBytes()
	root, err := ParseIFF(data)
	if err != nil {
		t.Fatalf("ParseIFF(minimal) = %v", err)
	}
	if root.ID != "FORM" {
		t.Fatalf("root.ID = %q, want FORM", root.ID)
	}
	if root.FormType != FormDJVU {
		t.Fatalf("root.FormType = %q, want DJVU", root.FormType)
	}
	if len(root.Children) != 1 {
		t.Fatalf("len(root.Children) = %d, want 1", len(root.Children))
	}
	info := root.Children[0]
	if info.ID != "INFO" {
		t.Fatalf("info.ID = %q, want INFO", info.ID)
	}
	if len(info.Data) != 10 {
		t.Fatalf("len(info.Data) = %d, want 10", len(info.Data))
	}
	const infoPayloadOffset = 24 // AT&T(4) + FORM hdr(8) + DJVU(4) + INFO hdr(8)
	if len(info.Data) == 0 || &info.Data[0] != &data[infoPayloadOffset] {
		t.Fatalf("INFO data does not alias input (got %p, want %p)", &info.Data[0], &data[infoPayloadOffset])
	}
}

func TestIFFNestedDJVM(t *testing.T) {
	data := []byte("AT&TFORM")
	data = append(data, make([]byte, 4)...)
	binary.BigEndian.PutUint32(data[8:12], 36)
	data = append(data, []byte("DJVM")...)
	data = append(data, []byte("DIRM")...)
	data = append(data, 0, 0, 0, 2, 'i', 'd')
	data = append(data, []byte("FORM")...)
	data = append(data, 0, 0, 0, 14)
	data = append(data, []byte("DJVU")...)
	data = append(data, []byte("INFO")...)
	data = append(data, 0, 0, 0, 2, 'x', 'y')

	root, err := ParseIFF(data)
	if err != nil {
		t.Fatalf("ParseIFF(DJVM) = %v", err)
	}
	if root.FormType != FormDJVM {
		t.Fatalf("root.FormType = %q, want DJVM", root.FormType)
	}
	if len(root.Children) != 2 {
		t.Fatalf("len(root.Children) = %d, want 2", len(root.Children))
	}
	if root.Children[0].ID != "DIRM" {
		t.Fatalf("child[0].ID = %q, want DIRM", root.Children[0].ID)
	}
	page := root.Children[1]
	if page.ID != "FORM" || page.FormType != FormDJVU {
		t.Fatalf("child[1] = %+v, want nested FORM:DJVU", page)
	}
	if len(page.Children) != 1 || page.Children[0].ID != "INFO" {
		t.Fatalf("nested page children = %+v, want INFO", page.Children)
	}
}

func TestIFFOddLengthPadding(t *testing.T) {
	var formBody []byte
	formBody = append(formBody, []byte("DJVU")...)
	formBody = append(formBody, []byte("TST1")...)
	formBody = append(formBody, 0, 0, 0, 5)
	formBody = append(formBody, 0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0x00)
	formBody = append(formBody, []byte("TST2")...)
	formBody = append(formBody, 0, 0, 0, 2, 0x01, 0x02)

	data := []byte("AT&TFORM")
	data = append(data, make([]byte, 4)...)
	binary.BigEndian.PutUint32(data[8:12], uint32(len(formBody)))
	data = append(data, formBody...)

	root, err := ParseIFF(data)
	if err != nil {
		t.Fatalf("ParseIFF(padded) = %v", err)
	}
	if len(root.Children) != 2 {
		t.Fatalf("len(children) = %d, want 2", len(root.Children))
	}
	if root.Children[0].ID != "TST1" || len(root.Children[0].Data) != 5 {
		t.Fatalf("TST1 = %+v", root.Children[0])
	}
	if root.Children[1].ID != "TST2" || len(root.Children[1].Data) != 2 {
		t.Fatalf("TST2 = %+v", root.Children[1])
	}
}

func TestIFFTrailingBytesTolerated(t *testing.T) {
	data := []byte("AT&TFORM")
	payload := append([]byte("DJVU"), 1, 2, 3, 4, 5)
	data = append(data, make([]byte, 4)...)
	binary.BigEndian.PutUint32(data[8:12], uint32(len(payload)))
	data = append(data, payload...)

	root, err := ParseIFF(data)
	if err != nil {
		t.Fatalf("ParseIFF(trailing) = %v", err)
	}
	if len(root.Children) != 0 {
		t.Fatalf("len(children) = %d, want 0", len(root.Children))
	}
}

func TestIFFDepthLimit(t *testing.T) {
	buf := []byte("FORM")
	buf = append(buf, 0, 0, 0, 4)
	buf = append(buf, []byte("DJVU")...)
	for i := 0; i < 200; i++ {
		inner := buf
		outer := []byte("FORM")
		outer = append(outer, make([]byte, 4)...)
		binary.BigEndian.PutUint32(outer[4:8], uint32(4+len(inner)))
		outer = append(outer, []byte("DJVU")...)
		outer = append(outer, inner...)
		buf = outer
	}
	data := append([]byte("AT&T"), buf...)
	_, err := ParseIFF(data)
	if !errors.Is(err, ErrDepthLimit) {
		t.Fatalf("ParseIFF(deep nest) = %v, want ErrDepthLimit", err)
	}
}

func TestIFFIsDjVu(t *testing.T) {
	djvu := minimalDJVUBytes()
	if !IsDjVu(djvu) {
		t.Fatal("IsDjVu(DJVU) = false, want true")
	}

	djvm := []byte("AT&TFORM")
	djvm = append(djvm, 0, 0, 0, 4, 'D', 'J', 'V', 'M')
	if !IsDjVu(djvm) {
		t.Fatal("IsDjVu(DJVM) = false, want true")
	}

	thum := minimalDJVUBytes()
	copy(thum[12:16], "THUM")
	if IsDjVu(thum) {
		t.Fatal("IsDjVu(THUM) = true, want false")
	}

	if IsDjVu([]byte("NOPE")) {
		t.Fatal("IsDjVu(bad) = true, want false")
	}
}

func minimalDJVUBytes() []byte {
	infoData := []byte{
		0x00, 0xB5,
		0x00, 0xF0,
		0x18,
		0x00,
		0x64, 0x00,
		0x16,
		0x00,
	}
	var chunk []byte
	chunk = append(chunk, []byte("INFO")...)
	chunk = append(chunk, make([]byte, 4)...)
	binary.BigEndian.PutUint32(chunk[4:8], uint32(len(infoData)))
	chunk = append(chunk, infoData...)

	formBody := append([]byte("DJVU"), chunk...)
	file := []byte("AT&TFORM")
	file = append(file, make([]byte, 4)...)
	binary.BigEndian.PutUint32(file[8:12], uint32(len(formBody)))
	file = append(file, formBody...)
	return file
}
