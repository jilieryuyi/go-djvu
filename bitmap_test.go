package djvu

import "testing"

func TestBitmapNewIsWhite(t *testing.T) {
	bm := NewBitmap(10, 5)
	for y := 0; y < 5; y++ {
		for x := 0; x < 10; x++ {
			if bm.Get(x, y) {
				t.Fatalf("pixel (%d,%d) should be white", x, y)
			}
		}
	}
}

func TestBitmapSetGet(t *testing.T) {
	bm := NewBitmap(16, 8)
	bm.Set(0, 0, true)
	bm.Set(15, 0, true)
	bm.Set(7, 3, true)

	if !bm.Get(0, 0) || !bm.Get(15, 0) || !bm.Get(7, 3) {
		t.Fatal("expected black pixels")
	}
	if bm.Get(1, 0) || bm.Get(6, 3) {
		t.Fatal("adjacent pixels should remain white")
	}
}

func TestBitmapBlit(t *testing.T) {
	dst := NewBitmap(8, 8)
	src := NewBitmap(2, 2)
	src.Set(0, 0, true)
	src.Set(1, 1, true)

	dst.Blit(3, 4, src)

	if !dst.Get(3, 4) || !dst.Get(4, 5) {
		t.Fatal("blit should copy black pixels to offset")
	}
	if dst.Get(4, 4) || dst.Get(3, 5) {
		t.Fatal("white src pixels should not paint dst")
	}
}

func TestBitmapToPBM(t *testing.T) {
	bm := NewBitmap(8, 2)
	bm.Set(0, 0, true)
	bm.Set(7, 0, true)
	for x := 0; x < 8; x++ {
		bm.Set(x, 1, true)
	}
	pbm := bm.ToPBM()
	hdr := "P4\n8 2\n"
	if string(pbm[:len(hdr)]) != hdr {
		t.Fatalf("header = %q", pbm[:len(hdr)])
	}
	if pbm[len(hdr)] != 0x81 || pbm[len(hdr)+1] != 0xff {
		t.Fatalf("payload = %#x %#x", pbm[len(hdr)], pbm[len(hdr)+1])
	}
}
