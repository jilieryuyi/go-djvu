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
| PERF-001 | Benchmarks | Establish synthetic benchmarks for rotation, Pixmap scaling/conversion, Bitmap Blit and Dilate; add decoder/page benchmarks only when valid fixtures are available. | P0 | Partial — synthetic benchmarks executed; initial baseline recorded; comparative pre-optimization data and fixture metadata still pending |
| PERF-002 | Rotation | Replace per-pixel `image.Image.At` / `Set` calls in 180° and 90° rotations with stride-aware RGBA byte copies. Preserve non-zero source bounds and pixel orientation. | P1 | Implemented; correctness/race/vet passed, benchmark comparison pending |
| PERF-003 | Compose | Profile mask compositing; precompute row/column coordinate mapping and avoid repeated `Bitmap.Get` overhead where it measurably helps. | P1 | Implemented; correctness/race/vet passed, benchmark comparison pending |
| PERF-004 | Pixmap scaling | Remove avoidable intermediate RGBA allocations/copies in `scalePixmap`; preserve the current resampling algorithm and output. | P1 | Implemented; reference-equivalence tests and user validation pass; latest zero-fill experiment showed no measurable benefit and remains unproven |
| PERF-005 | Image conversion | Add direct fast paths for common `*image.RGBA` / `*image.NRGBA` inputs in `pixmapFromImage`, retaining a generic fallback. | P2 | Implemented; correctness/race/vet passed, benchmark comparison pending |
| PERF-006 | Render DPI | Investigate using IW44 subsampling for reduced-DPI rendering before full-resolution reconstruction. Verify output quality and dimensions against the existing path. | P1 | Grayscale/color synthetic subsampling coverage and benchmarks captured; full-resolution chroma header regression test now passes user-local tests/race/vet; production RenderDPI integration, mask alignment, and real-document quality validation remain pending |
| PERF-007 | Bitmap Blit | Optimize packed-bit OR blitting by bytes/words, including clipped edges and unaligned offsets. | P2 | Implemented; reference tests passed, race/vet passed, benchmark comparison pending |
| PERF-008 | Bitmap Dilate | Replace per-pixel dilation with packed-row operations while preserving 4-connected semantics and padding behavior. | P3 | Implemented; reference tests, full tests, race, and vet passed; measured ~5.52x faster on the recorded benchmark |
| PERF-009 | End-to-end | Add/extend benchmarks for Parse, BZZ, JB2, IW44, Compose and RenderPageImage using valid representative fixtures. | P2 | Pending |

## Benchmark and result log

Record each measurement here with Go version, OS/architecture, benchmark command, input dimensions/fixture, and results. PERF-008 now has comparable before/after results from the same reported machine.

### PERF-001

- Status: initial local baseline captured; comparative pre-optimization measurements are not yet available.
- Environment reported by user: Go go1.26.5, Windows/amd64, Intel(R) Xeon(R) Gold 6230R CPU @ 2.10GHz. Benchmark fixture dimensions were not included in the report.
- Command: `go test -run '^

### PERF-002 — direct RGBA rotation

- Replaced per-pixel `At`/`Set` calls with direct 4-byte copies using source and destination strides.
- Added coverage for 180°, clockwise 90°, counter-clockwise 90°, and non-zero source bounds.
- User-reported full local test, race, and vet checks pass. Comparable before/after benchmark measurements remain pending; do not treat the item as fully performance-validated.

### PERF-004 — direct Pixmap scaling buffers

- The BiLinear scaler reads directly from the source Pixmap backing bytes and writes directly to the destination Pixmap backing bytes, removing the source `ToRGBA` copy, temporary destination RGBA allocation, and final copy-back.
- Added a pixel-for-pixel test against the previous RGBA reference path; the previously reported full local test, race, and vet checks passed.
- Follow-up inspection found that `scalePixmap` initialized its destination to opaque white even though BiLinear `draw.Src` overwrites every destination pixel. It now allocates zeroed storage instead; `NewPixmap` also avoids explicitly rewriting the zeroed allocation.
- User re-ran `go test ./...`, `go test -race ./...`, and `go vet ./...` after the zero-fill change; all passed.
- Repeat `BenchmarkScalePixmap` on the same reported Windows/amd64 machine: 163,129,786 ns/op, 92,652,590 B/op, 11 allocs/op, versus the prior recorded 161,121,029 ns/op, 92,651,856 B/op, 10 allocs/op. This single run does not establish a regression, but it provides no evidence of improvement; the zero-fill experiment is not counted as a demonstrated optimization.

### PERF-003 — mask compositing

- Precomputed destination-to-mask x/y coordinate maps to remove division from the inner pixel loop.
- Read packed mask bytes directly rather than calling `Bitmap.Get` for every pixel.
- Moved fallback palette lookup out of the pixel loop and use row-based destination/foreground offsets.
- Added defensive handling for empty mask dimensions and truncated mask storage.

### PERF-005 — RGBA/NRGBA conversion

- Added direct row/pixel paths for `*image.RGBA` and `*image.NRGBA`, retaining the generic `image.Image` fallback.
- The NRGBA path premultiplies RGB by alpha to match `Color.RGBA()` semantics; both fast paths produce the same opaque Pixmap representation as before.
- An initial one-byte rounding mismatch was fixed by matching `color.NRGBA.RGBA()` 16-bit expansion and truncation exactly.
- Added generic-reference equivalence tests using non-zero image bounds and non-opaque pixels, plus an NRGBA benchmark.
- Correctness/race/vet validation has passed in the user-reported full local test run. Comparable before/after benchmark measurements remain pending.

### PERF-007 — byte-oriented Bitmap Blit

- Replaced per-pixel `Get`/`SetBlack` calls with clipped destination-byte assembly from aligned source bits.
- Preserves OR compositing and handles negative offsets, odd widths, unaligned source/destination positions, and right/bottom clipping.
- Added exhaustive offset/width combinations against a simple pixel-by-pixel reference implementation.
- Correctness/race/vet validation has passed in the user-reported full local test run. Comparable before/after benchmark measurements remain pending.
 -bench . -benchmem ./...`
- Results (ns/op, B/op, allocs/op):

| Benchmark | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| BenchmarkComposeRotation | 7,316,339 | 14,082,112 | 2 |
| BenchmarkComposeRotationCW | 19,093,048 | 14,082,112 | 2 |
| BenchmarkScalePixmap | 161,121,029 | 92,651,856 | 10 |
| BenchmarkPixmapFromRGBA | 18,550,628 | 14,082,096 | 2 |
| BenchmarkPixmapFromNRGBA | 29,764,984 | 14,082,102 | 2 |
| BenchmarkBitmapBlit | 725,710 | 0 | 0 |
| BenchmarkBitmapDilate | 6,764,247 | 245,808 | 2 |

- Decoder and full-page benchmarks remain pending until suitable valid fixtures are identified.
- `BenchmarkScalePixmap` follow-up measurement after the zero-fill experiment: 163,129,786 ns/op, 92,652,590 B/op, 11 allocs/op. Compared with the immediately preceding run (161,121,029 ns/op, 92,651,856 B/op, 10 allocs/op), this is approximately +1.25% time, +734 B/op, and +1 alloc/op. Treat as inconclusive single-run variation, not a proven regression or speedup.
- This is a same-code-path follow-up measurement, not a pre-original-optimization measurement.
- These are current-implementation measurements only. They do not establish speedup or regression without comparable measurements from the prior implementation on the same environment and inputs.

### PERF-002 — direct RGBA rotation

- Replaced per-pixel `At`/`Set` calls with direct 4-byte copies using source and destination strides.
- Added coverage for 180°, clockwise 90°, counter-clockwise 90°, and non-zero source bounds.
- User-reported full local test, race, and vet checks pass. Comparable before/after benchmark measurements remain pending; do not treat the item as fully performance-validated.

### PERF-004 — direct Pixmap scaling buffers

- The BiLinear scaler now reads directly from the source Pixmap backing bytes and writes directly to the destination Pixmap backing bytes.
- This removes the source `ToRGBA` copy, temporary destination RGBA allocation, and final copy-back.
- Added a pixel-for-pixel test against the previous RGBA reference path.
- User-reported full local test, race, and vet checks pass. Comparable before/after benchmark measurements remain pending.

### PERF-003 — mask compositing

- Precomputed destination-to-mask x/y coordinate maps to remove division from the inner pixel loop.
- Read packed mask bytes directly rather than calling `Bitmap.Get` for every pixel.
- Moved fallback palette lookup out of the pixel loop and use row-based destination/foreground offsets.
- Added defensive handling for empty mask dimensions and truncated mask storage.

### PERF-005 — RGBA/NRGBA conversion

- Added direct row/pixel paths for `*image.RGBA` and `*image.NRGBA`, retaining the generic `image.Image` fallback.
- The NRGBA path premultiplies RGB by alpha to match `Color.RGBA()` semantics; both fast paths produce the same opaque Pixmap representation as before.
- An initial one-byte rounding mismatch was fixed by matching `color.NRGBA.RGBA()` 16-bit expansion and truncation exactly.
- Added generic-reference equivalence tests using non-zero image bounds and non-opaque pixels, plus an NRGBA benchmark.
- Correctness/race/vet validation has passed in the user-reported full local test run. Comparable before/after benchmark measurements remain pending.

### PERF-007 — byte-oriented Bitmap Blit

- Replaced per-pixel `Get`/`SetBlack` calls with clipped destination-byte assembly from aligned source bits.
- Preserves OR compositing and handles negative offsets, odd widths, unaligned source/destination positions, and right/bottom clipping.
- Added exhaustive offset/width combinations against a simple pixel-by-pixel reference implementation.
- Correctness/race/vet validation has passed in the user-reported full local test run. Comparable before/after benchmark measurements remain pending.


### PERF-008 — packed-row Bitmap dilation

- Replaced per-pixel Get/SetBlack dilation with byte-oriented operations over packed MSB-first rows.
- Each output byte combines the source byte, its horizontal bit neighbors (including cross-byte carries), and the corresponding bytes from the preceding/following rows.
- The final partial byte is masked during expansion so padding bits cannot bleed into valid pixels; original padding bits remain preserved as in the pixel-reference behavior.
- Added reference-equivalence tests across boundary widths, multiple heights, deliberately set padding bits, source immutability, independent result storage, and empty dimensions.
- User-reported validation after the change: `go test ./...`, `go test -race ./...`, and `go vet ./...` all passed.
- Same-machine benchmark comparison (Windows/amd64, Intel Xeon Gold 6230R): 6,764,247 ns/op before and 1,224,584 ns/op after, approximately 5.52x faster / 81.9% lower time. Allocation results: 245,808 B/op and 2 allocs/op before; 245,815 B/op and 2 allocs/op after. The 7-byte difference is negligible; allocation count is unchanged.
- Benchmark command: `go test -run '^
 -bench '^BenchmarkBitmapDilate
 -benchmem ./...`.


### PERF-006 — IW44 reduced-resolution reconstruction investigation

- Added `BenchmarkIW44PixmapSubsample` with deterministic synthetic 1600x2200 grayscale coefficient planes and 1x, 2x, 4x, and 8x subsampling cases. This isolates IW44 reconstruction and output Pixmap creation without requiring a document fixture.
- The benchmark is exploratory: it does not yet prove end-to-end RenderDPI improvement or image-quality equivalence. Rendering integration remains gated on benchmark results and tests against representative decoded content.


#### PERF-006 — synthetic IW44 subsampling baseline

- User-reported environment: Go go1.26.5, Windows/amd64, Intel(R) Xeon(R) Gold 6230R CPU @ 2.10GHz.
- Fixture: deterministic synthetic grayscale coefficient planes, 1600x2200; this isolates plane reconstruction and Pixmap generation, not entropy decoding or full page composition.
- Command: `go test -run '^$' -bench '^BenchmarkIW44PixmapSubsample$' -benchmem ./...`
- User-reported results:

| Subsample | ns/op | B/op | allocs/op | Relative to 1x |
|---|---:|---:|---:|---:|
| 1x | 68,990,289 | 21,171,667 | 6 | 1.00x |
| 2x | 17,422,184 | 5,301,684 | 6 | 3.96x faster |
| 4x | 4,390,284 | 1,332,529 | 6 | 15.72x faster |
| 8x | 1,154,481 | 338,608 | 6 | 59.76x faster |

- `go test ./...` passed in the same user report.
- Added regression coverage: 1x output must match `Pixmap()` byte-for-byte; 2x/4x/8x must return ceil-divided dimensions, correctly sized RGBA storage, and opaque alpha on an odd 35x37 synthetic image.
- These results establish the cost advantage of the subsampling API on synthetic grayscale coefficient data only. They do not establish visual quality equivalence, color-plane correctness, mask alignment, or end-to-end page-rendering gains. Keep production integration gated on representative real DjVu documents and output comparisons.


- Extended synthetic coverage to color IW44 planes: the 1x color path is checked byte-for-byte against `Pixmap()`, and 2x/4x/8x outputs are checked for dimensions, RGBA storage length, and opaque alpha on odd dimensions. Added `BenchmarkIW44ColorPixmapSubsample` to measure the color reconstruction path separately. These synthetic checks do not replace validation against real decoded color documents.


#### PERF-006 — synthetic IW44 color subsampling baseline

- User-reported validation after adding color-plane coverage: `gofmt -w iw44_test.go performance_bench_test.go`, `go test ./...`, `go test -race ./...`, and `go vet ./...` all completed successfully. The test package reported 1.565s for the normal run and 2.510s for the race run; vet emitted no diagnostics.
- Environment: Go go1.26.5, Windows/amd64, Intel(R) Xeon(R) Gold 6230R CPU @ 2.10GHz.
- Fixture: deterministic synthetic 1600x2200 IW44 planes; color benchmark constructs Y/Cb/Cr planes. This measures reconstruction/output allocation only, not entropy decoding, chroma-half document behavior, mask alignment, or complete page rendering.
- Command: `go test -run '^$' -bench '^BenchmarkIW44(Color)?PixmapSubsample$' -benchmem ./...`
- User-reported grayscale results:

| Subsample | ns/op | B/op | allocs/op | Relative to 1x |
|---|---:|---:|---:|---:|
| 1x | 66,520,512 | 21,171,376 | 6 | 1.00x |
| 2x | 16,873,757 | 5,301,681 | 6 | 3.94x faster |
| 4x | 4,387,456 | 1,332,528 | 6 | 15.17x faster |
| 8x | 1,131,296 | 338,608 | 6 | 58.8x faster |

- User-reported color results:

| Subsample | ns/op | B/op | allocs/op | Relative to 1x |
|---|---:|---:|---:|---:|
| 1x | 144,084,629 | 35,356,361 | 16 | 1.00x |
| 2x | 38,837,342 | 8,859,825 | 14 | 3.71x faster |
| 4x | 10,320,905 | 2,228,016 | 14 | 13.96x faster |
| 8x | 2,642,790 | 573,360 | 14 | 54.5x faster |

- Compared with 1x, grayscale and color reconstruction costs fall substantially as the output dimensions shrink. Color allocations decrease from 16 to 14 allocs/op at reduced resolutions; grayscale remains at 6 allocs/op. These are isolated synthetic measurements, not end-to-end rendering speedup claims.
- Color regression coverage checks 1x output byte-for-byte against `Pixmap()`, and checks ceil-divided dimensions, RGBA buffer length, and opaque alpha for 2x/4x/8x on odd dimensions (35x37). Chroma-half behavior and real-document output equivalence remain outstanding.
- Next gate: add representative real color/grayscale DjVu fixtures and verify subsampled background/foreground placement against masks and rotation before changing the production RenderDPI/Compose path.


#### PERF-006 — chroma-half synthetic coverage

- Added a deterministic synthetic color decoder whose Cb/Cr planes are half the luma width and height, with odd-size (35x37) tests for 1x/2x/4x/8x output dimensions, buffer lengths, and opaque alpha.
- Added `BenchmarkIW44ChromaHalfPixmapSubsample` for 1600x2200 synthetic input at 1x/2x/4x/8x; user-local benchmark results and full validation are pending.
- This exercises the internal chroma-half reconstruction branch. It does not prove that the DjVu chunk header/parser correctly detects chroma-half streams (the current first-chunk initialization still sets the flag false), nor does it validate real document output or production RenderDPI integration. Those remain separate gates.


- User-reported chroma-half synthetic benchmark (Go go1.26.5, Windows/amd64, Intel Xeon Gold 6230R; 1600x2200 luma with half-size Cb/Cr planes), command `go test -run '^$' -bench '^BenchmarkIW44ChromaHalfPixmapSubsample$' -benchmem ./...`:

| Subsample | ns/op | B/op | allocs/op | Relative to 1x |
|---|---:|---:|---:|---:|
| 1x | 109,387,550 | 24,785,602 | 17 | 1.00x |
| 2x | 38,900,604 | 8,908,976 | 14 | 2.81x faster |
| 4x | 10,564,391 | 2,244,401 | 14 | 10.35x faster |
| 8x | 2,668,996 | 573,360 | 14 | 41.0x faster |

- User-reported `go test ./...`, `go test -race ./...`, and `go vet ./...` all passed after adding this coverage (package test times 1.496s and 2.598s; vet emitted no diagnostics).
- These measurements exercise the manually constructed internal chroma-half decoder state; they do not validate chunk-header signaling or real-file decoding.


#### PERF-006 — IW44 chroma-half format-boundary finding

- Added `TestIW44ColorHeaderUsesFullResolutionChroma`: decoding a color first-chunk header must initialize Cb/Cr planes at the same dimensions as Y and must not enable the internal half-chroma branch.
- Format review indicates that the first-chunk header carries major version/color type, minor version, dimensions, and delay; it does not define a chroma-half selector. The v1.2 format description specifies the standard color-component stream, and current independent IW44 implementation documentation describes half-resolution chroma as a legacy no-op, with v1.2 color streams using full-resolution chroma.
- Therefore do not infer `chromaHalf` from the existing header bytes or turn it on for ordinary decoded documents. The manually constructed half-resolution chroma branch remains useful only as an isolated compatibility/experimental code path until an actual supported legacy format and real fixture demonstrate otherwise.
- The production RenderDPI investigation should focus on the documented full-resolution Y/Cb/Cr streams and on the native subsampling behavior of each layer, rather than assuming chroma-half is a standard stream mode.


#### PERF-006 — full-resolution color-header regression validation

- User-reported after adding `TestIW44ColorHeaderUsesFullResolutionChroma`: `gofmt -w iw44_test.go`, `go test ./...`, `go test -race ./...`, and `go vet ./...` completed successfully. Normal tests: 1.690s; race tests: 2.608s; vet emitted no diagnostics.
- The header test now has user-confirmed local validation. This confirms the parser initializes standard color IW44 Cb/Cr planes at full Y resolution and leaves the legacy internal `chromaHalf` flag disabled for this header form.
- This does not yet validate reduced-resolution pixel quality against a reference decoder or authorize production RenderDPI integration; those remain open gates.
