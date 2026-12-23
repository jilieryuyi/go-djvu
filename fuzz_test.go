package djvu

import (
	"bytes"
	"testing"
)

func FuzzParseIFF(f *testing.F) {
	f.Add([]byte("AT&TFORM\x00\x00\x00\x04DJVU"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseIFF(data)
	})
}

func FuzzParseDocument(f *testing.F) {
	f.Add([]byte("AT&TFORM\x00\x00\x00\x04DJVU"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Parse(bytes.NewReader(data))
	})
}

func FuzzBzzDecode(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = BzzDecode(data)
	})
}

func FuzzParseTextLayer(f *testing.F) {
	f.Add([]byte{0, 0, 0})
	f.Add([]byte{0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseTextLayer(data, 1000)
	})
}

func FuzzIW44DecodeChunk(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		dec := NewIW44Decoder()
		_ = dec.DecodeChunk(data)
	})
}

func FuzzParseDIRM(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseDIRM(data)
	})
}

func FuzzDecodeJB2(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = DecodeJb2(data, nil)
		_, _ = DecodeJb2Dict(data)
	})
}
