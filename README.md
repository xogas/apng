# apng

A pure Go APNG (Animated PNG) encoder and decoder. Standard library only, no cgo.

> Status: early-stage. The API may change.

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

To override individual decoder resource limits, use `DecodeWithOptions`.
Zero fields keep their defaults:

```go
a, err := apng.DecodeWithOptions(f, apng.DecodeOptions{
    MaxFrames:      1000,
    MaxTotalPixels: 1 << 28,
})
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

`CompositeFrames` renders every frame onto the full canvas. The returned images are independent `*image.NRGBA` values.

```go
for i, img := range a.CompositeFrames() {
    fmt.Println(i, img.Bounds())
}
```

## Behavior and limitations

- `Decode` returns 8-bit `*image.NRGBA`. PNG color types 0, 2, 3, 4, and 6 are supported, including their valid bit depths; 16-bit samples are downscaled to 8-bit.
- `Encode` always writes RGBA8. It does not choose palette or grayscale output.
- The encoder writes only the changed rectangle of each frame. As a result, `Frame.Image` after `Decode` is a minimal `*image.NRGBA` fragment, not necessarily the original frame image. Use `CompositeFrames` when you need a full canvas.
- If `APNG.Width` or `APNG.Height` is zero, `Encode` computes the canvas size from the frame bounds and the optional `Background`. `Encode` does not modify the `APNG`.
- `DelayDen == 0` is treated as 100, as required by APNG.
- Frames must have a non-nil `Image`, non-negative offsets, and fit inside the canvas.
- `Background` is written as the APNG default image and must match the canvas size. Animation frames then use `fdAT` chunks. Animation frames are composited from a transparent canvas; `Background` is only the fallback for non-APNG viewers.
- `Decode` enforces default limits on canvas size, frame size, frame count, compressed image data, chunk size, and total decoded pixels. `DecodeWithOptions` overrides individual limits; zero fields keep their defaults. Inputs outside the active limits return `ErrImageTooLarge` or `ErrTooManyFrames`.
- An `APNG` value must not be mutated concurrently with `Encode` or `CompositeFrames`.

## License

MIT. See [LICENSE](./LICENSE).
