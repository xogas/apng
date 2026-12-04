// Package apng provides a zero-dependency encoder and decoder for Animated PNG
// (APNG) files.
//
// Usage --- decode:
//
//	a, err := apng.Decode(r)
//	fmt.Printf("%d frames, canvas %dx%d\n", len(a.Frames), a.Width, a.Height)
//
// Usage --- encode:
//
//	a := &apng.APNG{Frames: frames, LoopCount: 0}
//	err := apng.Encode(a, w)
//
// Decode applies default resource limits. DecodeWithOptions overrides them.
//
// The encoder operates directly on zlib-compressed, PNG-filtered scanlines
// without the image/png round-trip. It always produces 8-bit RGBA PNG data.
// Decoded frames are *image.NRGBA. The decoder supports PNG color types 0, 2,
// 3, 4, and 6, with 16-bit samples downscaled to 8-bit.
package apng
