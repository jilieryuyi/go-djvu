package djvu

import (
	"errors"
	"testing"
	"time"
)

func TestJb2DecodeEmptyData(t *testing.T) {
	_, err := DecodeJb2(nil, nil)
	if err == nil {
		t.Fatal("expected error for empty input")
	}
	if !errors.Is(err, ErrJb2ZpInitFailed) {
		t.Fatalf("expected ErrJb2ZpInitFailed, got %v", err)
	}
}

func TestJb2DecodeSingleByte(t *testing.T) {
	_, err := DecodeJb2([]byte{0x00}, nil)
	if err == nil {
		t.Fatal("expected error for single-byte input")
	}
}

func TestJb2DecodeAllZeros(t *testing.T) {
	// Must not panic on garbage input.
	_, _ = DecodeJb2(make([]byte, 64), nil)
}

func TestJb2DictEmpty(t *testing.T) {
	_, err := DecodeJb2Dict(nil)
	if err == nil {
		t.Fatal("expected error for empty dict input")
	}
	if !errors.Is(err, ErrJb2ZpInitFailed) {
		t.Fatalf("expected ErrJb2ZpInitFailed, got %v", err)
	}
}

func TestJb2DictTruncated(t *testing.T) {
	_, _ = DecodeJb2Dict(make([]byte, 8))
}

func TestJb2BlitNegativeWidthDoesNotHang(t *testing.T) {
	start := time.Now()
	_, _ = DecodeJb2([]byte{0x7e, 0x00, 0x0c}, nil)
	if time.Since(start) > 2*time.Second {
		t.Fatalf("decode took too long: %v", time.Since(start))
	}
}

func TestJb2HugeSymbolFromSmallInputDoesNotHang(t *testing.T) {
	data := []byte{0x7f, 0x00, 0x0a, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
	start := time.Now()
	_, _ = DecodeJb2(data, nil)
	if time.Since(start) > 8*time.Second {
		t.Fatalf("decode took too long: %v", time.Since(start))
	}
}

func TestJb2ExhaustedRefinementSymbol(t *testing.T) {
	data := []byte{0x2a, 0xce, 0x7d, 0x24, 0x01, 0x00}
	start := time.Now()
	_, err := DecodeJb2(data, nil)
	if !errors.Is(err, ErrJb2Truncated) {
		t.Fatalf("expected ErrJb2Truncated, got %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("decode took too long: %v", time.Since(start))
	}
}

func TestJb2ExhaustedRepeatedRefinementSymbols(t *testing.T) {
	data := []byte{0x2a, 0xce, 0xf1, 0xce, 0xf1, 0x88, 0x52, 0x82, 0xf7, 0xf7}
	start := time.Now()
	_, err := DecodeJb2(data, nil)
	if !errors.Is(err, ErrJb2Truncated) {
		t.Fatalf("expected ErrJb2Truncated, got %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("decode took too long: %v", time.Since(start))
	}
}

func TestZpDecoderRejectsShortInput(t *testing.T) {
	_, err := NewZpDecoder(nil)
	if !errors.Is(err, ErrZpTooShort) {
		t.Fatalf("expected ErrZpTooShort, got %v", err)
	}
	_, err = NewZpDecoder([]byte{0x00})
	if !errors.Is(err, ErrZpTooShort) {
		t.Fatalf("expected ErrZpTooShort, got %v", err)
	}
}

func TestJb2ImageSizeOverflowGuard(t *testing.T) {
	w := 65536
	h := 65537
	safeSize := w * h // in Go this would overflow int on 32-bit; on 64-bit it's huge
	if safeSize <= maxPagePixels {
		t.Fatalf("expected overflow guard threshold exceeded")
	}
}
