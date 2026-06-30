package apng

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

// --- error cases ------------------------------------------------------------

func TestEncode_NoFrames(t *testing.T) {
	a := &APNG{
		Width:  8,
		Height: 8,
		Frames: []Frame{},
	}
	err := Encode(a, &bytes.Buffer{})
	if err != ErrNoFrames {
		t.Errorf("got %v, want ErrNoFrames", err)
	}
}

func TestEncode_NilImage(t *testing.T) {
	a := &APNG{
		Width:  8,
		Height: 8,
		Frames: []Frame{
			{Image: nil, BlendOp: BlendOpSource},
		},
	}
	err := Encode(a, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected error for nil image")
	}
}

func TestEncode_NegativeOffset(t *testing.T) {
	a := &APNG{
		Width:  8,
		Height: 8,
		Frames: []Frame{
			{Image: solidImage(4, 4, color.RGBA{255, 0, 0, 255}), XOffset: -1, BlendOp: BlendOpSource},
		},
	}
	err := Encode(a, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected error for negative offset")
	}
}

func TestEncode_ZeroCanvas(t *testing.T) {
	a := &APNG{
		Frames: []Frame{
			{Image: image.NewRGBA(image.Rect(0, 0, 0, 0)), BlendOp: BlendOpSource},
		},
	}
	err := Encode(a, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected error for zero canvas")
	}
}

// --- header structure -------------------------------------------------------

func TestEncode_IHDRContent(t *testing.T) {
	var buf bytes.Buffer
	a := &APNG{
		Width:  32,
		Height: 16,
		Frames: []Frame{
			{Image: solidImage(32, 16, color.RGBA{255, 0, 0, 255}), BlendOp: BlendOpSource},
		},
	}
	if err := Encode(a, &buf); err != nil {
		t.Fatal(err)
	}

	// Decode manually to inspect header.
	got, err := Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got.Width != 32 {
		t.Errorf("Width = %d, want 32", got.Width)
	}
	if got.Height != 16 {
		t.Errorf("Height = %d, want 16", got.Height)
	}
}

func TestEncode_LoopCount(t *testing.T) {
	var buf bytes.Buffer
	a := &APNG{
		Width:     8,
		Height:    8,
		LoopCount: 5,
		Frames: []Frame{
			{Image: solidImage(8, 8, color.RGBA{255, 0, 0, 255}), BlendOp: BlendOpSource},
		},
	}
	if err := Encode(a, &buf); err != nil {
		t.Fatal(err)
	}

	got, err := Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got.LoopCount != 5 {
		t.Errorf("LoopCount = %d, want 5", got.LoopCount)
	}
}

// --- round-trip -------------------------------------------------------------

func TestEncode_DecodeRoundTrip(t *testing.T) {
	a := &APNG{
		Width:  16,
		Height: 16,
		Frames: []Frame{
			{
				Image:    solidImage(16, 16, color.RGBA{50, 100, 150, 200}),
				BlendOp:  BlendOpSource,
				DelayNum: 1,
				DelayDen: 25,
			},
		},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatal(err)
	}
	got, err := Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Frames) != 1 {
		t.Fatalf("frames: got %d, want 1", len(got.Frames))
	}
	// Check pixel content via composited frames.
	comp := got.CompositeFrames()
	if len(comp) != 1 {
		t.Fatalf("composited frames: got %d, want 1", len(comp))
	}
	pr, pg, pb, pa := comp[0].At(0, 0).RGBA()
	if pr != 0x3232 || pg != 0x6464 || pb != 0x9696 || pa != 0xC8C8 {
		t.Errorf("pixel (0,0): got %d,%d,%d,%d, want 0x3232,0x6464,0x9696,0xC8C8", pr, pg, pb, pa)
	}
}

// --- Background image -------------------------------------------------------

func TestEncode_Background(t *testing.T) {
	bg := solidImage(8, 8, color.RGBA{128, 128, 128, 255})
	a := &APNG{
		Width:      8,
		Height:     8,
		Background: bg,
		Frames: []Frame{
			{Image: solidImage(4, 4, color.RGBA{255, 0, 0, 255}), BlendOp: BlendOpSource},
		},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatal(err)
	}
	got, err := Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got.Background == nil {
		t.Fatal("Background is nil after decode")
	}
	// Background should survive the round-trip (it's the default image before acTL).
	bgR, bgG, bgB, bgA := got.Background.(*image.RGBA).At(0, 0).RGBA()
	if bgR != 0x8080 || bgG != 0x8080 || bgB != 0x8080 || bgA != 0xFFFF {
		t.Errorf("background pixel: got %d,%d,%d,%d, want 0x8080,0x8080,0x8080,0xFFFF", bgR, bgG, bgB, bgA)
	}
}

// --- fdAT sequence numbers --------------------------------------------------

func TestEncode_FDATSequence(t *testing.T) {
	// Multiple frames produce fdAT chunks with sequential sequence numbers.
	a := &APNG{
		Width:  8,
		Height: 8,
		Frames: []Frame{
			{Image: solidImage(8, 8, color.RGBA{255, 0, 0, 255}), BlendOp: BlendOpSource},
			{Image: solidImage(8, 8, color.RGBA{0, 255, 0, 255}), BlendOp: BlendOpSource},
			{Image: solidImage(8, 8, color.RGBA{0, 0, 255, 255}), BlendOp: BlendOpSource},
		},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatal(err)
	}
	got, err := Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Frames) != 3 {
		t.Fatalf("got %d frames, want 3", len(got.Frames))
	}
}
