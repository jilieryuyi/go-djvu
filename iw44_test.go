package djvu

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
)

func TestIW44DecodeEmptyChunk(t *testing.T) {
	d := NewIW44Decoder()
	if err := d.DecodeChunk(nil); !errors.Is(err, ErrIW44ChunkTooShort) {
		t.Fatalf("got %v, want ErrIW44ChunkTooShort", err)
	}
}

func TestIW44DecodeTruncatedHeader(t *testing.T) {
	d := NewIW44Decoder()
	err := d.DecodeChunk([]byte{0x00, 0x01})
	if !errors.Is(err, ErrIW44HeaderTooShort) {
		t.Fatalf("got %v, want ErrIW44HeaderTooShort", err)
	}
}

func TestIW44ImageBeforeDecode(t *testing.T) {
	d := NewIW44Decoder()
	_, err := d.Image()
	if !errors.Is(err, ErrIW44MissingCodec) {
		t.Fatalf("got %v, want ErrIW44MissingCodec", err)
	}
}

func TestIW44PixmapSubsampleZero(t *testing.T) {
	d := NewIW44Decoder()
	_, err := d.PixmapSubsample(0)
	if !errors.Is(err, ErrIW44InvalidSubsample) {
		t.Fatalf("got %v, want ErrIW44InvalidSubsample", err)
	}
}

func TestIW44DecodeChunkRejectsSerialSkip(t *testing.T) {
	d := NewIW44Decoder()
	header := []byte{0x00, 0x00, 0x00, 0x02, 0x00, 0x01, 0x00, 0x01, 0x00}
	if err := d.DecodeChunk(header); err != nil {
		t.Fatalf("first chunk: %v", err)
	}
	err := d.DecodeChunk([]byte{0x03, 0x04})
	if !errors.Is(err, ErrIW44UnexpectedSerial) {
		t.Fatalf("got %v, want ErrIW44UnexpectedSerial", err)
	}
}

func TestIW44DecodeChunkRejectsSerialRepeat(t *testing.T) {
	d := NewIW44Decoder()
	header := []byte{0x00, 0x00, 0x00, 0x02, 0x00, 0x01, 0x00, 0x01, 0x00}
	if err := d.DecodeChunk(header); err != nil {
		t.Fatalf("first chunk: %v", err)
	}
	if err := d.DecodeChunk([]byte{0x01, 0x04}); err != nil {
		t.Fatalf("serial=1: %v", err)
	}
	err := d.DecodeChunk([]byte{0x01, 0x04})
	if !errors.Is(err, ErrIW44UnexpectedSerial) {
		t.Fatalf("got %v, want ErrIW44UnexpectedSerial", err)
	}
}

func TestIW44DecodeChunkZpShortTolerance(t *testing.T) {
	d := NewIW44Decoder()
	header := []byte{0x00, 0x00, 0x00, 0x02, 0x00, 0x01, 0x00, 0x01, 0x00}
	if err := d.DecodeChunk(header); err != nil {
		t.Fatalf("first chunk: %v", err)
	}
	if err := d.DecodeChunk([]byte{0x01, 0x04}); err != nil {
		t.Fatalf("serial=1 empty payload: %v", err)
	}
	if err := d.DecodeChunk([]byte{0x02, 0x04}); err != nil {
		t.Fatalf("serial=2 empty payload: %v", err)
	}
	if _, err := d.Pixmap(); err != nil {
		t.Fatalf("pixmap: %v", err)
	}
}

func TestIW44ZeroDimensionRejected(t *testing.T) {
	d := NewIW44Decoder()
	// 1×0 image
	chunk := []byte{0x00, 0x00, 0x00, 0x02, 0x00, 0x01, 0x00, 0x00, 0x00, 0xff, 0xff}
	err := d.DecodeChunk(chunk)
	if !errors.Is(err, ErrIW44ZeroDimension) {
		t.Fatalf("got %v, want ErrIW44ZeroDimension", err)
	}
}

func TestIW44ImageTooLargeRejected(t *testing.T) {
	d := NewIW44Decoder()
	// 8193×8193 > 64MP
	chunk := []byte{
		0x00, 0x00, 0x00, 0x02,
		0x20, 0x01, // w=8193
		0x20, 0x01, // h=8193
		0x00,
		0xff, 0xff,
	}
	err := d.DecodeChunk(chunk)
	if !errors.Is(err, ErrIW44ImageTooLarge) {
		t.Fatalf("got %v, want ErrIW44ImageTooLarge", err)
	}
}

func TestIW44MissingFirstChunk(t *testing.T) {
	d := NewIW44Decoder()
	err := d.DecodeChunk([]byte{0x01, 0x01, 0xff, 0xff})
	if !errors.Is(err, ErrIW44MissingFirstChunk) {
		t.Fatalf("got %v, want ErrIW44MissingFirstChunk", err)
	}
}

func TestIW44ColorHeaderUsesFullResolutionChroma(t *testing.T) {
	d := NewIW44Decoder()
	// Major-version high bit clear means three color components.
	// IW44 v1.2 stores Cb/Cr at the same dimensions as Y.
	chunk := []byte{0x00, 0x00, 0x02, 0x02, 0x00, 0x23, 0x00, 0x25, 0x00, 0xff, 0xff}
	if err := d.DecodeChunk(chunk); err != nil {
		t.Fatalf("decode color header: %v", err)
	}
	if !d.isColor {
		t.Fatal("color header initialized grayscale decoder")
	}
	if d.chromaHalf {
		t.Fatal("IW44 v1.2 color header unexpectedly enabled half-resolution chroma")
	}
	if d.cb == nil || d.cr == nil {
		t.Fatal("color header did not initialize chroma planes")
	}
	wantW, wantH := d.Width, d.Height
	if d.cb.width != wantW || d.cb.height != wantH {
		t.Fatalf("Cb dimensions %dx%d, want %dx%d", d.cb.width, d.cb.height, wantW, wantH)
	}
	if d.cr.width != wantW || d.cr.height != wantH {
		t.Fatalf("Cr dimensions %dx%d, want %dx%d", d.cr.width, d.cr.height, wantW, wantH)
	}
}

func TestIW44GrayscaleHeaderDimensions(t *testing.T) {
	d := NewIW44Decoder()
	// majver bit7 set → grayscale 4×4
	chunk := []byte{0x00, 0x00, 0x80, 0x02, 0x00, 0x04, 0x00, 0x04, 0x00, 0xff, 0xff}
	if err := d.DecodeChunk(chunk); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if d.Width != 4 || d.Height != 4 {
		t.Fatalf("dims %dx%d, want 4x4", d.Width, d.Height)
	}
	pm, err := d.Pixmap()
	if err != nil {
		t.Fatalf("pixmap: %v", err)
	}
	if pm.W != 4 || pm.H != 4 || len(pm.Data) != 64 {
		t.Fatalf("pixmap %dx%d len=%d", pm.W, pm.H, len(pm.Data))
	}
}

func TestIW44YCbCrRow(t *testing.T) {
	y := []int16{0, 64, -64}
	cb := []int16{0, 32, -32}
	cr := []int16{0, 16, -16}
	out := make([]byte, 12)
	ycbcrRowFromI16(y, cb, cr, out)
	for i := 0; i < 3; i++ {
		if out[i*4+3] != 255 {
			t.Fatalf("alpha[%d]=%d", i, out[i*4+3])
		}
	}
}

func TestIW44ZigzagInvBijection(t *testing.T) {
	seen := make(map[uint16]bool)
	for i := 0; i < 1024; i++ {
		r := zigzagRow(i)
		c := zigzagCol(i)
		idx := zigzagInv[r*32+c]
		if seen[idx] {
			t.Fatalf("duplicate zigzag index %d", idx)
		}
		seen[idx] = true
		if int(idx) != i {
			t.Fatalf("zigzagInv mismatch at %d: got %d", i, idx)
		}
	}
}

func TestIW44PixmapToRGBA(t *testing.T) {
	pm := NewPixmap(2, 2, 10, 20, 30, 255)
	img := pm.ToRGBA()
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 2 {
		t.Fatalf("bounds %v", img.Bounds())
	}
	c := img.RGBAAt(0, 0)
	if c.R != 10 || c.G != 20 || c.B != 30 || c.A != 255 {
		t.Fatalf("pixel %v", c)
	}
}


func TestIW44PixmapSubsampleDimensionsAndPixels(t *testing.T) {
	dec := benchmarkIW44Decoder(35, 37)

	full, err := dec.Pixmap()
	if err != nil {
		t.Fatalf("full pixmap: %v", err)
	}
	oneX, err := dec.PixmapSubsample(1)
	if err != nil {
		t.Fatalf("1x pixmap: %v", err)
	}
	if oneX.W != full.W || oneX.H != full.H || !bytes.Equal(oneX.Data, full.Data) {
		t.Fatal("1x subsample differs from Pixmap")
	}

	for _, subsample := range []int{2, 4, 8} {
		t.Run(fmt.Sprintf("%dx", subsample), func(t *testing.T) {
			pm, err := dec.PixmapSubsample(subsample)
			if err != nil {
				t.Fatalf("PixmapSubsample(%d): %v", subsample, err)
			}
			wantW := divCeil(dec.Width, subsample)
			wantH := divCeil(dec.Height, subsample)
			if pm.W != wantW || pm.H != wantH {
				t.Fatalf("dimensions %dx%d, want %dx%d", pm.W, pm.H, wantW, wantH)
			}
			if got, want := len(pm.Data), wantW*wantH*4; got != want {
				t.Fatalf("pixel buffer length %d, want %d", got, want)
			}
			for i := 3; i < len(pm.Data); i += 4 {
				if pm.Data[i] != 255 {
					t.Fatalf("alpha at pixel %d = %d, want 255", i/4, pm.Data[i])
				}
			}
		})
	}
}


func TestIW44ChromaHalfPixmapSubsampleDimensionsAndPixels(t *testing.T) {
	dec := benchmarkIW44ChromaHalfDecoder(35, 37)

	full, err := dec.Pixmap()
	if err != nil {
		t.Fatalf("full pixmap: %v", err)
	}
	oneX, err := dec.PixmapSubsample(1)
	if err != nil {
		t.Fatalf("1x pixmap: %v", err)
	}
	if oneX.W != full.W || oneX.H != full.H || !bytes.Equal(oneX.Data, full.Data) {
		t.Fatal("1x chroma-half subsample differs from Pixmap")
	}

	for _, subsample := range []int{2, 4, 8} {
		t.Run(fmt.Sprintf("%dx", subsample), func(t *testing.T) {
			pm, err := dec.PixmapSubsample(subsample)
			if err != nil {
				t.Fatalf("PixmapSubsample(%d): %v", subsample, err)
			}
			wantW := divCeil(dec.Width, subsample)
			wantH := divCeil(dec.Height, subsample)
			if pm.W != wantW || pm.H != wantH {
				t.Fatalf("dimensions %dx%d, want %dx%d", pm.W, pm.H, wantW, wantH)
			}
			if got, want := len(pm.Data), wantW*wantH*4; got != want {
				t.Fatalf("pixel buffer length %d, want %d", got, want)
			}
			for i := 3; i < len(pm.Data); i += 4 {
				if pm.Data[i] != 255 {
					t.Fatalf("alpha at pixel %d = %d, want 255", i/4, pm.Data[i])
				}
			}
		})
	}
}

func TestIW44ColorPixmapSubsampleDimensionsAndPixels(t *testing.T) {
	dec := benchmarkIW44ColorDecoder(35, 37)

	full, err := dec.Pixmap()
	if err != nil {
		t.Fatalf("full pixmap: %v", err)
	}
	oneX, err := dec.PixmapSubsample(1)
	if err != nil {
		t.Fatalf("1x pixmap: %v", err)
	}
	if oneX.W != full.W || oneX.H != full.H || !bytes.Equal(oneX.Data, full.Data) {
		t.Fatal("1x color subsample differs from Pixmap")
	}

	for _, subsample := range []int{2, 4, 8} {
		t.Run(fmt.Sprintf("%dx", subsample), func(t *testing.T) {
			pm, err := dec.PixmapSubsample(subsample)
			if err != nil {
				t.Fatalf("PixmapSubsample(%d): %v", subsample, err)
			}
			wantW := divCeil(dec.Width, subsample)
			wantH := divCeil(dec.Height, subsample)
			if pm.W != wantW || pm.H != wantH {
				t.Fatalf("dimensions %dx%d, want %dx%d", pm.W, pm.H, wantW, wantH)
			}
			if got, want := len(pm.Data), wantW*wantH*4; got != want {
				t.Fatalf("pixel buffer length %d, want %d", got, want)
			}
			for i := 3; i < len(pm.Data); i += 4 {
				if pm.Data[i] != 255 {
					t.Fatalf("alpha at pixel %d = %d, want 255", i/4, pm.Data[i])
				}
			}
		})
	}
}
