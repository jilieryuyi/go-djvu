package djvu

import (
	"errors"
	"testing"
)

func TestBzzEmptyInput(t *testing.T) {
	_, err := BzzDecode(nil)
	if !errors.Is(err, ErrBzzTooShort) {
		t.Fatalf("expected ErrBzzTooShort, got %v", err)
	}
}

func TestBzzSingleByteInput(t *testing.T) {
	_, err := BzzDecode([]byte{0x00})
	if !errors.Is(err, ErrBzzTooShort) {
		t.Fatalf("expected ErrBzzTooShort, got %v", err)
	}
}

func TestBzzTablesSpotCheck(t *testing.T) {
	if PROB[0] != 0x8000 {
		t.Fatalf("PROB[0] = %#x", PROB[0])
	}
	if MPS_NEXT[0] != 84 {
		t.Fatalf("MPS_NEXT[0] = %d", MPS_NEXT[0])
	}
	if LPS_NEXT[0] != 145 {
		t.Fatalf("LPS_NEXT[0] = %d", LPS_NEXT[0])
	}
}
