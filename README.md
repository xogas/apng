# apng

A pure Go APNG (Animated PNG) encoder and decoder. Standard library only, no cgo.

> Status: early-stage. Opaque RGBA images are the best-supported path; see [Behavior and limitations](#behavior-and-limitations).

## Install

```bash
go get github.com/xogas/apng
```

## Quick start

### Decode

```go
f, err := os.Open("input.png")
if err != nil {
    log.Fatal(err)
}
defer f.Close()

a, err := apng.Decode(f)
if err != nil {
    log.Fatal(err)
}

fmt.Printf("%d frames, canvas %dx%d, loops %d\n",
    len(a.Frames), a.Width, a.Height, a.LoopCount)
```

### Encode

```go
// first and second are image.Image values. Each frame is a fragment
// placed at (XOffset, YOffset); it does not need to be the full canvas.
a := &apng.APNG{
    Width:     32,
    Height:    32,
    LoopCount: 0, // 0 = loop forever
    Frames: []apng.Frame{
        {Image: first, DelayNum: 1, DelayDen: 10, BlendOp: apng.BlendOpSource},
        {Image: second, XOffset: 8, YOffset: 8, DelayNum: 1, DelayDen: 10, BlendOp: apng.BlendOpOver},
    },
}

f, err := os.Create("output.png")
if err != nil {
    log.Fatal(err)
}
defer f.Close()

if err := apng.Encode(a, f); err != nil {
    log.Fatal(err)
}
```

### Composite frames

`CompositeFrames` renders every frame onto the full canvas. The returned images are independent `*image.RGBA` values.

```go
for i, img := range a.CompositeFrames() {
    fmt.Println(i, img.Bounds())
}
```

## Behavior and limitations

- `Decode` returns 8-bit RGBA. PNG color types 0, 2, 3, 4, and 6 are supported, including their valid bit depths; 16-bit samples are downscaled to 8-bit.
- `Encode` always writes RGBA8. It does not choose palette or grayscale output.
- The encoder writes only the changed rectangle of each frame. As a result, `Frame.Image` after `Decode` is a minimal fragment, not necessarily the original frame image. Use `CompositeFrames` when you need a full canvas.
- If `APNG.Width` or `APNG.Height` is zero, `Encode` computes the canvas size from the frame bounds and writes it back to the `APNG`.
- `DelayDen == 0` is treated as 100, as required by APNG.
- Frames must have a non-nil `Image` and non-negative offsets. Frames that extend outside the canvas are not currently rejected.
- Semi-transparent pixels are not yet converted between PNG's non-premultiplied alpha and Go's premultiplied `image.RGBA`. Opaque images are unaffected; semi-transparent output is not yet interoperable with other PNG/APNG decoders.
- `Background` is not recommended yet. When animation frames are present, the default-image path currently produces a chunk order that other APNG decoders may reject.
- `DisposeOpBackground` can be wrong when a frame changes only part of its rectangle.
- An `APNG` value is not safe for concurrent mutation. In particular, `Encode` writes computed `Width` and `Height` back to the value.

## License

MIT. See [LICENSE](./LICENSE).
