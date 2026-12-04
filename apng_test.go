package apng

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"testing"
	"time"
)

func solidImage(w, h int, c color.Color) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	return img
}

func checkerboardImage(w, h, size int, c1, c2 color.Color) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if (x/size+y/size)%2 == 0 {
				img.Set(x, y, c1)
			} else {
				img.Set(x, y, c2)
			}
		}
	}
	return img
}

func imagesEqual(a, b *image.NRGBA) bool {
	if !a.Rect.Eq(b.Rect) {
		return false
	}
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return false
		}
	}
	return true
}

func framesEqual(a, b Frame) bool {
	if a.XOffset != b.XOffset || a.YOffset != b.YOffset {
		return false
	}
	if a.DelayNum != b.DelayNum || a.DelayDen != b.DelayDen {
		return false
	}
	if a.DisposeOp != b.DisposeOp || a.BlendOp != b.BlendOp {
		return false
	}
	// Compare images pixel by pixel.
	imgA := toNRGBA(a.Image)
	imgB := toNRGBA(b.Image)
	return imagesEqual(imgA, imgB)
}

// roundTrip encodes a, decodes the result, and verifies the frames match.
func roundTrip(t *testing.T, a *APNG) {
	t.Helper()

	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatalf("Encode: %v", err)
	}

	got, err := Decode(&buf)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	if got.Width != a.Width || got.Height != a.Height {
		t.Errorf("canvas size: got %dx%d, want %dx%d",
			got.Width, got.Height, a.Width, a.Height)
	}

	if got.LoopCount != a.LoopCount {
		t.Errorf("LoopCount: got %d, want %d", got.LoopCount, a.LoopCount)
	}

	if len(got.Frames) != len(a.Frames) {
		t.Fatalf("frame count: got %d, want %d", len(got.Frames), len(a.Frames))
	}

	for i := range a.Frames {
		if !framesEqual(a.Frames[i], got.Frames[i]) {
			t.Errorf("frame %d differs", i)
		}
	}
}

// roundTripComposite encodes a, decodes the result, and compares the
// composited canvases pixel by pixel.
func roundTripComposite(t *testing.T, a *APNG) {
	t.Helper()

	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatalf("Encode: %v", err)
	}

	got, err := Decode(&buf)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	wantFrames := a.CompositeFrames()
	gotFrames := got.CompositeFrames()

	if len(gotFrames) != len(wantFrames) {
		t.Fatalf("composited frame count: got %d, want %d", len(gotFrames), len(wantFrames))
	}

	for i := range wantFrames {
		if !imagesEqual(gotFrames[i], wantFrames[i]) {
			t.Errorf("composited frame %d pixels differ", i)
		}
	}
}

func TestRoundTrip_SingleFrame(t *testing.T) {
	roundTrip(t, &APNG{
		Width:  16,
		Height: 16,
		Frames: []Frame{
			{
				Image:    solidImage(16, 16, color.RGBA{255, 128, 64, 255}),
				BlendOp:  BlendOpSource,
				DelayNum: 100,
				DelayDen: 1000,
			},
		},
	})
}

func TestRoundTrip_MultipleFramesSource(t *testing.T) {
	roundTrip(t, &APNG{
		Width:  32,
		Height: 32,
		Frames: []Frame{
			{
				Image:   solidImage(32, 32, color.RGBA{255, 0, 0, 255}),
				BlendOp: BlendOpSource,
			},
			{
				Image:   solidImage(16, 16, color.RGBA{0, 255, 0, 200}),
				XOffset: 8, YOffset: 8,
				BlendOp: BlendOpSource,
			},
		},
	})
}

func TestRoundTrip_BlendOver(t *testing.T) {
	roundTripComposite(t, &APNG{
		Width:  32,
		Height: 32,
		Frames: []Frame{
			{
				Image:   solidImage(32, 32, color.RGBA{0, 0, 255, 255}),
				BlendOp: BlendOpSource,
			},
			{
				Image:   solidImage(16, 16, color.NRGBA{255, 0, 0, 128}),
				XOffset: 8, YOffset: 8,
				BlendOp: BlendOpOver,
			},
		},
	})
}

func TestRoundTrip_DisposeOps(t *testing.T) {
	for _, disposeOp := range []DisposeOp{DisposeOpNone, DisposeOpBackground, DisposeOpPrevious} {
		t.Run(fmt.Sprintf("DisposeOp_%d", disposeOp), func(t *testing.T) {
			roundTripComposite(t, &APNG{
				Width:  16,
				Height: 16,
				Frames: []Frame{
					{
						Image:     solidImage(16, 16, color.RGBA{255, 0, 0, 255}),
						BlendOp:   BlendOpSource,
						DisposeOp: disposeOp,
					},
					{
						Image:   solidImage(8, 8, color.RGBA{0, 255, 0, 255}),
						XOffset: 4, YOffset: 4,
						BlendOp:   BlendOpSource,
						DisposeOp: disposeOp,
					},
				},
			})
		})
	}
}

func TestRoundTrip_Transparent(t *testing.T) {
	roundTrip(t, &APNG{
		Width:  8,
		Height: 8,
		Frames: []Frame{
			{
				Image:   solidImage(8, 8, color.NRGBA{255, 0, 0, 0}), // fully transparent
				BlendOp: BlendOpSource,
			},
		},
	})
}

func TestRoundTrip_PartialAlpha(t *testing.T) {
	roundTripComposite(t, &APNG{
		Width:  8,
		Height: 8,
		Frames: []Frame{
			{
				Image:   solidImage(8, 8, color.NRGBA{100, 150, 200, 60}),
				BlendOp: BlendOpSource,
			},
		},
	})
}

func TestRoundTrip_AutoCanvas(t *testing.T) {
	a := &APNG{
		Frames: []Frame{
			{
				Image:   solidImage(10, 20, color.RGBA{255, 0, 0, 255}),
				BlendOp: BlendOpSource,
			},
			{
				Image:   solidImage(5, 5, color.RGBA{0, 255, 0, 255}),
				XOffset: 15, YOffset: 10,
				BlendOp: BlendOpSource,
			},
		},
	}
	// Auto canvas should expand to cover the union of frame bounds.
	// frame[0]: (0,0)-(10,20), frame[1]: (15,10)-(20,15) -> union: 20x20
	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if a.Width != 0 || a.Height != 0 {
		t.Errorf("Encode mutated canvas: got %dx%d, want 0x0", a.Width, a.Height)
	}
	got, err := Decode(&buf)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got.Width != 20 || got.Height != 20 {
		t.Errorf("auto canvas: got %dx%d, want 20x20", got.Width, got.Height)
	}
}

func TestRoundTrip_SinglePixel(t *testing.T) {
	roundTrip(t, &APNG{
		Width:  1,
		Height: 1,
		Frames: []Frame{
			{
				Image:   solidImage(1, 1, color.RGBA{42, 0, 0, 255}),
				BlendOp: BlendOpSource,
			},
		},
	})
}

func TestRoundTrip_LoopCount(t *testing.T) {
	roundTrip(t, &APNG{
		Width:     8,
		Height:    8,
		LoopCount: 3,
		Frames: []Frame{
			{
				Image:   solidImage(8, 8, color.RGBA{255, 0, 0, 255}),
				BlendOp: BlendOpSource,
			},
		},
	})
}

func TestRoundTrip_LoopForever(t *testing.T) {
	roundTrip(t, &APNG{
		Width:     8,
		Height:    8,
		LoopCount: 0,
		Frames: []Frame{
			{
				Image:   solidImage(8, 8, color.RGBA{255, 0, 0, 255}),
				BlendOp: BlendOpSource,
			},
		},
	})
}

func TestRoundTrip_FrameDelay(t *testing.T) {
	roundTrip(t, &APNG{
		Width:  8,
		Height: 8,
		Frames: []Frame{
			{
				Image:    solidImage(8, 8, color.RGBA{255, 0, 0, 255}),
				BlendOp:  BlendOpSource,
				DelayNum: 1,
				DelayDen: 50,
			},
			{
				Image:    solidImage(8, 8, color.RGBA{0, 255, 0, 255}),
				BlendOp:  BlendOpSource,
				DelayNum: 2,
				DelayDen: 100,
			},
		},
	})
}

func TestRoundTrip_Checkerboard(t *testing.T) {
	roundTrip(t, &APNG{
		Width:  16,
		Height: 16,
		Frames: []Frame{
			{
				Image:   checkerboardImage(16, 16, 2, color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 0, 255}),
				BlendOp: BlendOpSource,
			},
		},
	})
}

func TestRoundTrip_MultiFrameOffsets(t *testing.T) {
	roundTripComposite(t, &APNG{
		Width:  64,
		Height: 64,
		Frames: []Frame{
			{
				Image:   solidImage(32, 32, color.RGBA{255, 0, 0, 255}),
				BlendOp: BlendOpSource,
			},
			{
				Image:   solidImage(16, 32, color.RGBA{0, 255, 0, 255}),
				XOffset: 32, YOffset: 0,
				BlendOp: BlendOpSource,
			},
			{
				Image:   solidImage(32, 16, color.RGBA{0, 0, 255, 255}),
				XOffset: 0, YOffset: 32,
				BlendOp: BlendOpSource,
			},
		},
	})
}

func TestRoundTrip_DisposePreviousChain(t *testing.T) {
	// A three-frame chain testing DisposeOpPrevious:
	// frame0: red rect at (0,0) → dispose=previous
	// frame1: green rect at (8,8) → dispose=previous
	// frame2: blue rect at (0,0) → dispose=none
	// After frame1 disposes, it should revert to frame0's state.
	roundTripComposite(t, &APNG{
		Width:  32,
		Height: 32,
		Frames: []Frame{
			{
				Image:     solidImage(16, 16, color.RGBA{255, 0, 0, 255}),
				BlendOp:   BlendOpSource,
				DisposeOp: DisposeOpPrevious,
			},
			{
				Image:   solidImage(8, 8, color.RGBA{0, 255, 0, 255}),
				XOffset: 8, YOffset: 8,
				BlendOp:   BlendOpSource,
				DisposeOp: DisposeOpPrevious,
			},
			{
				Image:     solidImage(16, 16, color.RGBA{0, 0, 255, 255}),
				BlendOp:   BlendOpSource,
				DisposeOp: DisposeOpNone,
			},
		},
	})
}

func TestRoundTrip_DisposeBackground(t *testing.T) {
	// Frame 1 clears its region to transparent via DisposeOpBackground.
	// Only compare composited output since frame 1's raw image is preserved.
	roundTripComposite(t, &APNG{
		Width:  16,
		Height: 16,
		Frames: []Frame{
			{
				Image:     solidImage(16, 16, color.RGBA{255, 0, 0, 255}),
				BlendOp:   BlendOpSource,
				DisposeOp: DisposeOpNone,
			},
			{
				Image:   solidImage(8, 8, color.RGBA{0, 255, 0, 255}),
				XOffset: 4, YOffset: 4,
				BlendOp:   BlendOpSource,
				DisposeOp: DisposeOpBackground,
			},
			{
				Image:     solidImage(16, 16, color.NRGBA{0, 0, 255, 128}),
				BlendOp:   BlendOpOver,
				DisposeOp: DisposeOpNone,
			},
		},
	})
}

func TestRoundTrip_DisposeBackgroundPartialChange(t *testing.T) {
	// Frame 1 changes only one pixel, but DisposeOpBackground must clear the
	// full frame rectangle before frame 2 is composited.
	changed := solidImage(4, 4, color.RGBA{255, 0, 0, 255})
	changed.Set(0, 0, color.RGBA{0, 255, 0, 255})
	a := &APNG{
		Width:  4,
		Height: 4,
		Frames: []Frame{
			{
				Image:     solidImage(4, 4, color.RGBA{255, 0, 0, 255}),
				BlendOp:   BlendOpSource,
				DisposeOp: DisposeOpNone,
			},
			{
				Image:     changed,
				BlendOp:   BlendOpSource,
				DisposeOp: DisposeOpBackground,
			},
			{
				Image:     solidImage(4, 4, color.NRGBA{0, 0, 255, 128}),
				BlendOp:   BlendOpOver,
				DisposeOp: DisposeOpNone,
			},
		},
	}
	roundTripComposite(t, a)
}

func TestRoundTrip_AllAlphaValues(t *testing.T) {
	alphas := []uint8{0, 1, 64, 127, 128, 192, 255}
	for _, alpha := range alphas {
		t.Run(fmt.Sprintf("alpha_%d", alpha), func(t *testing.T) {
			roundTripComposite(t, &APNG{
				Width:  4,
				Height: 4,
				Frames: []Frame{
					{
						Image:   solidImage(4, 4, color.NRGBA{255, 0, 0, alpha}),
						BlendOp: BlendOpSource,
					},
				},
			})
		})
	}
}

func TestRoundTrip_NonSquare(t *testing.T) {
	roundTrip(t, &APNG{
		Width:  40,
		Height: 10,
		Frames: []Frame{
			{
				Image:   solidImage(40, 10, color.RGBA{0, 200, 100, 255}),
				BlendOp: BlendOpSource,
			},
		},
	})
}

func TestCompositeFrames(t *testing.T) {
	a := &APNG{
		Width:  8,
		Height: 8,
		Frames: []Frame{
			{
				Image:   solidImage(8, 8, color.RGBA{255, 0, 0, 255}),
				BlendOp: BlendOpSource,
			},
			{
				Image:   solidImage(4, 4, color.RGBA{0, 255, 0, 255}),
				XOffset: 2, YOffset: 2,
				BlendOp: BlendOpSource,
			},
		},
	}
	frames := a.CompositeFrames()
	if len(frames) != 2 {
		t.Fatalf("got %d frames, want 2", len(frames))
	}
	// Frame 0 should be all red.
	r0, g0, b0, a0 := frames[0].At(0, 0).RGBA()
	if r0 != 0xffff || g0 != 0 || b0 != 0 || a0 != 0xffff {
		t.Errorf("frame 0 pixel (0,0): got %d,%d,%d,%d, want 65535,0,0,65535", r0, g0, b0, a0)
	}
	// Frame 1 should have green at (2,2).
	r1, g1, b1, a1 := frames[1].At(2, 2).RGBA()
	if r1 != 0 || g1 != 0xffff || b1 != 0 || a1 != 0xffff {
		t.Errorf("frame 1 pixel (2,2): got %d,%d,%d,%d, want 0,65535,0,65535", r1, g1, b1, a1)
	}
	// Frame 1 should still be red at (0,0) (unchanged from frame 0).
	r2, g2, b2, a2 := frames[1].At(0, 0).RGBA()
	if r2 != 0xffff || g2 != 0 || b2 != 0 || a2 != 0xffff {
		t.Errorf("frame 1 pixel (0,0): got %d,%d,%d,%d, want 65535,0,0,65535", r2, g2, b2, a2)
	}
}

func TestFrameBounds(t *testing.T) {
	f := Frame{
		Image:   solidImage(10, 20, color.RGBA{255, 0, 0, 255}),
		XOffset: 5, YOffset: 3,
	}
	b := f.Bounds()
	want := image.Rect(5, 3, 15, 23)
	if !b.Eq(want) {
		t.Errorf("bounds: got %v, want %v", b, want)
	}
}

func TestFrameDelay(t *testing.T) {
	tests := []struct {
		num, den uint16
		want     time.Duration
	}{
		{100, 1000, 100 * time.Millisecond},
		{1, 50, 20 * time.Millisecond},
		{0, 0, 0},
		{0, 100, 0},
		{1, 0, 10 * time.Millisecond}, // den == 0 is treated as 100
	}
	for _, tt := range tests {
		f := Frame{DelayNum: tt.num, DelayDen: tt.den}
		if got := f.Delay(); got != tt.want {
			t.Errorf("Delay(%d,%d) = %s, want %s", tt.num, tt.den, got, tt.want)
		}
	}
}
