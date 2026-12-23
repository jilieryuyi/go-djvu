package djvu

import (
	"fmt"
	"image"
	"testing"
)

func benchmarkRGBA(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*img.Stride + x*4
			img.Pix[i] = byte(x)
			img.Pix[i+1] = byte(y)
			img.Pix[i+2] = byte(x + y)
			img.Pix[i+3] = 255
		}
	}
	return img
}

func BenchmarkComposeRotation(b *testing.B) {
	src := benchmarkRGBA(1600, 2200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = rotate180(src)
	}
}

func BenchmarkComposeRotationCW(b *testing.B) {
	src := benchmarkRGBA(1600, 2200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = rotateCW90(src)
	}
}

func BenchmarkScalePixmap(b *testing.B) {
	src := NewPixmap(1600, 2200, 80, 120, 160, 255)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = scalePixmap(src, 1200, 1650)
	}
}

func BenchmarkPixmapFromRGBA(b *testing.B) {
	src := benchmarkRGBA(1600, 2200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = pixmapFromImage(src, 1600, 2200)
	}
}

func BenchmarkPixmapFromNRGBA(b *testing.B) {
	src := image.NewNRGBA(image.Rect(0, 0, 1600, 2200))
	for i := 3; i < len(src.Pix); i += 4 {
		src.Pix[i] = 192
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = pixmapFromImage(src, 1600, 2200)
	}
}

func BenchmarkBitmapBlit(b *testing.B) {
	src := NewBitmap(1023, 768)
	for y := 0; y < src.H; y++ {
		for x := 0; x < src.W; x += 3 {
			src.SetBlack(x, y)
		}
	}
	dst := NewBitmap(1600, 1200)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		clear(dst.Data)
		dst.Blit(137, 91, src)
	}
}

func BenchmarkBitmapDilate(b *testing.B) {
	src := NewBitmap(1600, 1200)
	for y := 0; y < src.H; y += 3 {
		for x := 0; x < src.W; x += 3 {
			src.SetBlack(x, y)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = src.Dilate()
	}
}

func benchmarkIW44Decoder(w, h int) *IW44Decoder {
	d := &IW44Decoder{
		Width:  w,
		Height: h,
		y:      newPlaneDecoder(w, h),
	}
	for blockIndex := range d.y.blocks {
		block := &d.y.blocks[blockIndex]
		for i := range block {
			// Deterministic bounded coefficients exercise inverse wavelet
			// reconstruction without depending on an external fixture.
			block[i] = int16((i*17+blockIndex*29)%511 - 255)
		}
	}
	return d
}

func benchmarkIW44ColorDecoder(w, h int) *IW44Decoder {
	d := benchmarkIW44Decoder(w, h)
	d.isColor = true
	d.cb = newPlaneDecoder(w, h)
	d.cr = newPlaneDecoder(w, h)
	for blockIndex := range d.cb.blocks {
		for i := range d.cb.blocks[blockIndex] {
			d.cb.blocks[blockIndex][i] = int16((i*11+blockIndex*7)%257 - 128)
			d.cr.blocks[blockIndex][i] = int16((i*13+blockIndex*5)%257 - 128)
		}
	}
	return d
}

func benchmarkIW44ChromaHalfDecoder(w, h int) *IW44Decoder {
	d := benchmarkIW44Decoder(w, h)
	d.isColor = true
	d.chromaHalf = true
	cw, ch := divCeil(w, 2), divCeil(h, 2)
	d.cb = newPlaneDecoder(cw, ch)
	d.cr = newPlaneDecoder(cw, ch)
	for blockIndex := range d.cb.blocks {
		for i := range d.cb.blocks[blockIndex] {
			d.cb.blocks[blockIndex][i] = int16((i*11+blockIndex*7)%257 - 128)
			d.cr.blocks[blockIndex][i] = int16((i*13+blockIndex*5)%257 - 128)
		}
	}
	return d
}

func BenchmarkIW44ChromaHalfPixmapSubsample(b *testing.B) {
	for _, subsample := range []int{1, 2, 4, 8} {
		b.Run(fmt.Sprintf("%dx", subsample), func(b *testing.B) {
			dec := benchmarkIW44ChromaHalfDecoder(1600, 2200)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = dec.PixmapSubsample(subsample)
			}
		})
	}
}

func BenchmarkIW44ColorPixmapSubsample(b *testing.B) {
	for _, subsample := range []int{1, 2, 4, 8} {
		b.Run(fmt.Sprintf("%dx", subsample), func(b *testing.B) {
			dec := benchmarkIW44ColorDecoder(1600, 2200)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = dec.PixmapSubsample(subsample)
			}
		})
	}
}

func BenchmarkIW44PixmapSubsample(b *testing.B) {
	for _, subsample := range []int{1, 2, 4, 8} {
		b.Run(fmt.Sprintf("%dx", subsample), func(b *testing.B) {
			dec := benchmarkIW44Decoder(1600, 2200)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = dec.PixmapSubsample(subsample)
			}
		})
	}
}
