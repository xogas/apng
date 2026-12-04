# Independent APNG conformance fixtures

These files were encoded by ffmpeg n9.1 from synthetic frames. They were not
produced by this package and are used to test the decoder against an independent
APNG encoder.

They are committed so `go test` does not require ffmpeg or netpbm.

## Fixtures

| File | Frames | Canvas | Pixel formats |
| --- | --- | --- | --- |
| ffmpeg-rgba8-8x8.apng | 3 | 8x8 | RGBA8 |
| ffmpeg-rgba8-loop3-8x8.apng | 3 | 8x8 | RGBA8, loop count 3 |
| ffmpeg-rgb8-4x4.apng | 3 | 4x4 | RGB8 |
| ffmpeg-gray8-4x4.apng | 3 | 4x4 | grayscale 8-bit |
| ffmpeg-gray16-4x4.apng | 3 | 4x4 | grayscale 16-bit |
| ffmpeg-rgba16-4x4.apng | 3 | 4x4 | RGBA16 |
| ffmpeg-dispose-background-8x8.apng | 3 | 8x8 | RGBA8, `DisposeOpBackground`, partial frame |
| ffmpeg-dispose-previous-blend-over-8x8.apng | 3 | 8x8 | RGBA8, `DisposeOpPrevious`, `BlendOpOver`, partial frame |
| ffmpeg-palette-trns-8x8.apng | 3 | 8x8 | palette color type, tRNS transparency, partial frame |

The simple fixtures contain three solid-color frames with a 1/2 second delay.
ffmpeg chooses disposal, blend, and partial-frame rectangles from its encoded
size optimizer; the feature fixtures use frame sequences that select the wanted
operations.

## Regeneration

Regeneration requires a POSIX shell, ffmpeg, and `pnmtopng` from netpbm. The
palette fixture uses `pnmtopng` to create palette PNGs with tRNS, then ffmpeg
encodes those PNG frames as APNG. Regenerate all fixtures with:

```bash
./testdata/generate.sh
```

The source frames are defined in `generate.sh`. The 4x4 fixtures use the same
three-solid-frame pattern:

- `rgb8`: RGB triples in red, green, blue.
- `gray8`: gray samples 17, 128, 240.
- `gray16`: gray samples 0x1234, 0xabcd, 0xffff, big-endian.
- `rgba16`: RGBA samples (0x1234, 0, 0, 0xffff), (0, 0x5678, 0, 0xffff),
  (0, 0, 0x9abc, 0xffff), big-endian.

The test expectations are in `conformance_test.go` and come from these source
frames, not from decoding the fixtures with this package.
