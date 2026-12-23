# Performance Optimization Roadmap

This document tracks measurable performance work for go-djvu. Items are completed only after correctness tests and benchmark evidence are recorded. Static inspection identifies candidates, not proven runtime bottlenecks.

## Working method

For each item:

1. Add or extend representative benchmarks before changing the implementation.
2. Record a baseline with `go test -run '^$' -bench <pattern> -benchmem ./...`.
3. Make one focused optimization while preserving API and pixel/format semantics.
4. Run `gofmt`, targeted tests, `go test ./...`, `go test -race ./...`, and `go vet ./...` where practical.
5. Re-run the same benchmarks and record before/after ns/op, B/op, and allocs/op. Do not claim a speedup without comparable measurements.

Benchmark inputs should include small and large dimensions, odd widths, non-zero image bounds where applicable, clipped and unaligned bitmap blits, and representative color/grayscale data. Avoid committing machine-specific performance thresholds to CI.

## Prioritized work

| ID | Area | Candidate / work item | Priority | Status |
|---|---|---|---|---|
| PERF-001 | Benchmarks | Establish synthetic benchmarks for rotation, Pixmap scaling/conversion, Bitmap Blit and Dilate; add decoder/page benchmarks only when valid fixtures are available. | P0 | In progress |
| PERF-002 | Rotation | Replace per-pixel `image.Image.At` / `Set` calls in 180° and 90° rotations with stride-aware RGBA byte copies. Preserve non-zero source bounds and pixel orientation. | P1 | Pending |
| PERF-003 | Compose | Profile mask compositing; precompute row/column coordinate mapping and avoid repeated `Bitmap.Get` overhead where it measurably helps. | P1 | Pending |
| PERF-004 | Pixmap scaling | Remove avoidable intermediate RGBA allocations/copies in `scalePixmap`; preserve the current resampling algorithm and output. | P1 | Pending |
| PERF-005 | Image conversion | Add direct fast paths for common `*image.RGBA` / `*image.NRGBA` inputs in `pixmapFromImage`, retaining a generic fallback. | P2 | Pending |
| PERF-006 | Render DPI | Investigate using IW44 subsampling for reduced-DPI rendering before full-resolution reconstruction. Verify output quality and dimensions against the existing path. | P1 | Pending |
| PERF-007 | Bitmap Blit | Optimize packed-bit OR blitting by bytes/words, including clipped edges and unaligned offsets. | P2 | Pending |
| PERF-008 | Bitmap Dilate | Evaluate row/byte-oriented dilation against the current pixel loop; preserve 4-connected semantics and row padding. | P3 | Pending |
| PERF-009 | End-to-end | Add/extend benchmarks for Parse, BZZ, JB2, IW44, Compose and RenderPageImage using valid representative fixtures. | P2 | Pending |

## Benchmark and result log

No before/after performance claims have been established by this roadmap yet. Record each measurement here with Go version, OS/architecture, benchmark command, input dimensions/fixture, and results.

### PERF-001

- Status: in progress.
- Initial benchmark suite is being added for synthetic image/bitmap operations.
- Decoder and full-page benchmarks remain pending until suitable valid fixtures are identified.
