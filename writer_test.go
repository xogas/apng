package apng

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io"
	"testing"
)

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

func TestEncode_DecodeRoundTrip(t *testing.T) {
	a := &APNG{
		Width:  16,
		Height: 16,
		Frames: []Frame{
			{
				Image:    solidImage(16, 16, color.NRGBA{50, 100, 150, 200}),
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
	if got := comp[0].NRGBAAt(0, 0); got != (color.NRGBA{R: 50, G: 100, B: 150, A: 200}) {
		t.Errorf("pixel (0,0): got %v, want {50 100 150 200}", got)
	}
}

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
	// Background should survive the round-trip as the default image.
	decodedBG := got.Background.(*image.NRGBA)
	if got := decodedBG.NRGBAAt(0, 0); got != (color.NRGBA{R: 128, G: 128, B: 128, A: 255}) {
		t.Errorf("background pixel: got %v, want {128 128 128 255}", got)
	}
}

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

func TestEncode_BackgroundChunkOrder(t *testing.T) {
	a := &APNG{
		Width:      8,
		Height:     8,
		Background: solidImage(8, 8, color.RGBA{128, 128, 128, 255}),
		Frames: []Frame{
			{Image: solidImage(4, 4, color.RGBA{255, 0, 0, 255})},
			{Image: solidImage(4, 4, color.RGBA{0, 255, 0, 255}), XOffset: 4, YOffset: 4},
		},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatal(err)
	}
	r := bytes.NewReader(buf.Bytes()[8:])
	var types []string
	idat := 0
	for {
		typ, _, err := readChunk(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		types = append(types, typ)
		if typ == "IDAT" {
			idat++
		}
	}
	want := []string{"IHDR", "acTL", "IDAT", "fcTL", "fdAT", "fcTL", "fdAT", "IEND"}
	if len(types) != len(want) {
		t.Fatalf("chunk order: got %v, want %v", types, want)
	}
	for i := range want {
		if types[i] != want[i] {
			t.Fatalf("chunk order: got %v, want %v", types, want)
		}
	}
	if idat != 1 {
		t.Errorf("got %d IDAT chunks, want 1", idat)
	}
}

func TestEncode_BackgroundSizeMismatch(t *testing.T) {
	a := &APNG{
		Width:      8,
		Height:     8,
		Background: solidImage(4, 4, color.RGBA{128, 128, 128, 255}),
		Frames:     []Frame{{Image: solidImage(1, 1, color.RGBA{255, 0, 0, 255})}},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); !errors.Is(err, ErrBackgroundSize) {
		t.Fatalf("got %v, want ErrBackgroundSize", err)
	}
}
