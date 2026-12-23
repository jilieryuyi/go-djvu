# go-djvu

A pure-Go DjVu document parser, decoder, and rasterizer.

## Install

```sh
go get github.com/jilieryuyi/go-djvu
```

## Basic usage

```go
package main

import (
    "os"

    djvu "github.com/jilieryuyi/go-djvu"
)

func main() {
    f, err := os.Open("document.djvu")
    if err != nil { panic(err) }
    defer f.Close()

    doc, err := djvu.Parse(f)
    if err != nil { panic(err) }

    println("pages:", doc.GetPages())
    image, err := doc.RenderPageImage(0, 150)
    if err != nil { panic(err) }
    _ = image
}
```

The package name is `djvu`. Page indices are zero-based. `RenderPageImage`
uses the default `RenderDPI` (150 DPI) when the requested DPI is non-positive.

## Supported features

- Single-page DJVU and bundled DJVM documents.
- IFF chunk parsing and bundled DIRM metadata.
- BZZ, ZP, JB2, and IW44 decoding.
- Page composition, rotation, OCR/text-layer extraction, and raster export
  (PNG, JPEG, GIF, BMP, TIFF, and SVG).
- JPEG-backed page backgrounds and foregrounds.

Indirect DJVM documents and Smmr/G4 mask decoding are not currently supported.

## Resource limits

The parser retains the complete source document in memory. To bound memory use,
`Parse` rejects inputs larger than `MaxDocumentBytes` (512 MiB).
Page composition and output scaling are limited to `MaxRasterPixels` (16 Mi
pixels); oversized pages return `ErrRasterTooLarge` rather than attempting an
unbounded raster allocation. These are package-wide safety limits, not
per-request tuning options.

## API overview

- `Parse(io.Reader) (*File, error)`
- `(*File).GetPages() int`
- `(*File).Page(index) (*Page, error)`
- `(*File).RenderPageImage(index int, dpi float64) (image.Image, error)`
- `(*File).RenderPage(index int, format string, dpi float64) ([]byte, error)`
- `(*Page).Compose() (image.Image, error)`
- `(*Page).TextLayer() (*TextLayer, error)`
- `(*Page).PlainText() (string, error)`

This module has no dependency on Penpilot application packages.
