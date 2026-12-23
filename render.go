package djvu

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"

	"golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/tiff"

)

// RenderDPI is the default rasterization DPI (aligned with pdf/render).
const RenderDPI = 150.0

func decodeJPEGBytes(data []byte) (image.Image, error) {
	return jpeg.Decode(bytes.NewReader(data))
}

// RenderPage renders a single page (0-based) at dpi.
func (f *File) RenderPage(pageIndex int, format string, dpi float64) ([]byte, error) {
	img, err := f.RenderPageImage(pageIndex, dpi)
	if err != nil {
		return nil, err
	}
	format = strings.ToLower(format)
	// 与 render.RasterDevice.Bytes / ooxml.RenderDeviceWithSetup / pdf.Pdf.RenderPage
	// 同一份位图格式词表（png/jpg/gif/bmp/tiff）。这里不复用 RasterDevice，因为
	// 整页就是一整张已解码位图，直接编码比"再造一个设备回放一遍"少一步拷贝；
	// 代价是这份 switch 要跟着那份词表一起改。
	switch format {
	case "png":
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	case "jpg", "jpeg":
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 92}); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	case "gif":
		var buf bytes.Buffer
		// GIF 只有 256 色：量化由标准库做，扫描页的灰阶会有色带（格式硬边界）。
		if err := gif.Encode(&buf, img, nil); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	case "bmp":
		var buf bytes.Buffer
		if err := bmp.Encode(&buf, img); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	case "tiff", "tif":
		var buf bytes.Buffer
		if err := tiff.Encode(&buf, img, &tiff.Options{Compression: tiff.Deflate}); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	case "svg":
		return pageImageToSVG(img), nil
	default:
		return nil, fmt.Errorf("unsupported render format: %s", format)
	}
}

// RenderPageImage rasterizes a page at the given dpi (native INFO dpi when dpi<=0 uses RenderDPI).
func (f *File) RenderPageImage(pageIndex int, dpi float64) (image.Image, error) {
	p, err := f.Page(pageIndex)
	if err != nil {
		return nil, err
	}
	img, err := p.Compose()
	if err != nil {
		return nil, err
	}
	if dpi <= 0 {
		dpi = RenderDPI
	}
	native := float64(p.Info.DPI)
	if native <= 0 {
		native = 300
	}
	scale := dpi / native
	if scale > 0.999 && scale < 1.001 {
		return img, nil
	}
	b := img.Bounds()
	dw := int(float64(b.Dx())*scale + 0.5)
	dh := int(float64(b.Dy())*scale + 0.5)
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	return scaleImage(img, dw, dh), nil
}

func scaleImage(src image.Image, dw, dh int) *image.RGBA {
	b := src.Bounds()
	if b.Dx() == dw && b.Dy() == dh {
		if rgba, ok := src.(*image.RGBA); ok {
			return rgba
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

func pageImageToSVG(img image.Image) []byte {
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	b64 := base64.StdEncoding.EncodeToString(pngBuf.Bytes())
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	svg := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>`+
		`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" `+
		`width="%d" height="%d" viewBox="0 0 %d %d">`+
		`<image width="%d" height="%d" xlink:href="data:image/png;base64,%s"/></svg>`,
		w, h, w, h, w, h, b64)
	return []byte(svg)
}
