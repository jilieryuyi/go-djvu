package djvu

import "errors"

const (
	// MaxDocumentBytes is the maximum input size accepted by Parse.
	// Applications handling larger trusted files can use a future streaming API;
	// the current parser retains the complete document in memory.
	MaxDocumentBytes int64 = 512 << 20

	// MaxRasterPixels bounds allocations made while composing or scaling pages.
	MaxRasterPixels = 64 * 1024 * 1024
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
