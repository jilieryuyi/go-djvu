package djvu

import (
	"errors"
	"testing"
)

func TestZpRejectsEmptyInput(t *testing.T) {
	_, err := NewZpDecoder(nil)
	if !errors.Is(err, ErrZpTooShort) {
		t.Fatalf("expected ErrZpTooShort, got %v", err)
	}
}

func TestZpRejectsOneByteInput(t *testing.T) {
	_, err := NewZpDecoder([]byte{0x00})
	if !errors.Is(err, ErrZpTooShort) {
		t.Fatalf("expected ErrZpTooShort, got %v", err)
	}
}

func TestZpAcceptsTwoByteInput(t *testing.T) {
	if _, err := NewZpDecoder([]byte{0x00, 0x00}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewZpDecoder([]byte{0xff, 0xff}); err != nil {
		t.Fatal(err)
	}
}

func TestZpSyntheticBytes(t *testing.T) {
	zp, err := NewZpDecoder(make([]byte, 6))
	if err != nil {
		t.Fatal(err)
	}
	if !zp.IsExhausted() {
		t.Fatal("expected exhausted after 6-byte init")
	}
	if zp.SyntheticBytes() != 0 {
		t.Fatalf("expected 0 synthetic bytes, got %d", zp.SyntheticBytes())
	}

	zp2, err := NewZpDecoder(make([]byte, 2))
	if err != nil {
		t.Fatal(err)
	}
	if !zp2.IsExhausted() {
		t.Fatal("expected exhausted for 2-byte input")
	}
	if zp2.SyntheticBytes() != 4 {
		t.Fatalf("expected 4 synthetic bytes, got %d", zp2.SyntheticBytes())
	}
}

func TestZpTablesSpotCheck(t *testing.T) {
	if PROB[0] != 0x8000 {
		t.Fatalf("PROB[0] = %#x", PROB[0])
	}
	if PROB[250] != 0x481a {
		t.Fatalf("PROB[250] = %#x", PROB[250])
	}
	if MPS_NEXT[0] != 84 {
		t.Fatalf("MPS_NEXT[0] = %d", MPS_NEXT[0])
	}
	if LPS_NEXT[0] != 145 {
		t.Fatalf("LPS_NEXT[0] = %d", LPS_NEXT[0])
	}
	if THRESHOLD[83] != 0 {
		t.Fatalf("THRESHOLD[83] = %#x", THRESHOLD[83])
	}
	if THRESHOLD[250] != 0 {
		t.Fatalf("THRESHOLD[250] = %#x", THRESHOLD[250])
	}
}

func TestZpTableLengths(t *testing.T) {
	if len(PROB) != 256 || len(THRESHOLD) != 256 || len(MPS_NEXT) != 256 || len(LPS_NEXT) != 256 {
		t.Fatal("ZP tables must have 256 entries each")
	}
}
