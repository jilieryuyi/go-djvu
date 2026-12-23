package djvu

import "errors"

const (
	// MaxDocumentBytes is the maximum input size accepted by Parse.
	// The parser retains the complete source buffer for zero-copy chunks.
	MaxDocumentBytes int64 = 512 << 20

	// MaxRasterPixels bounds allocations made while composing or scaling pages.
	// The conservative limit accounts for simultaneous source and destination buffers.
	MaxRasterPixels = 16 * 1024 * 1024
)

var (
	ErrDocumentTooLarge = errors.New("DjVu document exceeds the maximum input size")
	ErrRasterTooLarge   = errors.New("DjVu raster exceeds the maximum pixel count")
)

func checkRasterSize(width, height int) error {
	if width <= 0 || height <= 0 {
		return ErrINFOZeroSize
	}
	if width > MaxRasterPixels/height {
		return ErrRasterTooLarge
	}
	return nil
}
