package apng

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math/rand/v2"
	"slices"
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

func TestEncode_NegativeCanvas(t *testing.T) {
	a := &APNG{
		Width:  -1,
		Height: 8,
		Frames: []Frame{
			{Image: solidImage(1, 1, color.RGBA{255, 0, 0, 255}), BlendOp: BlendOpSource},
		},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); !errors.Is(err, ErrNegativeDimension) {
		t.Fatalf("got %v, want ErrNegativeDimension", err)
	}
	if buf.Len() != 0 {
		t.Errorf("Encode wrote %d bytes before returning an error", buf.Len())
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

func TestEncode_BackgroundMultipleFrames(t *testing.T) {
	bg := checkerboardImage(8, 8, 2, color.NRGBA{64, 64, 64, 255}, color.NRGBA{192, 192, 192, 255})
	a := &APNG{
		Width:      8,
		Height:     8,
		Background: bg,
		Frames: []Frame{
			{Image: solidImage(8, 8, color.NRGBA{255, 0, 0, 255}), BlendOp: BlendOpSource},
			{Image: solidImage(4, 4, color.NRGBA{0, 255, 0, 255}), XOffset: 4, YOffset: 4, BlendOp: BlendOpSource},
			{
				Image:   checkerboardImage(4, 4, 1, color.NRGBA{0, 0, 255, 255}, color.NRGBA{255, 255, 0, 255}),
				XOffset: 2, YOffset: 2,
				BlendOp: BlendOpSource,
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
	if got.Background == nil {
		t.Fatal("Background is nil after decode")
	}
	if !imagesEqual(toNRGBA(got.Background), bg) {
		t.Error("background pixels differ")
	}
	gotFrames := got.CompositeFrames()
	wantFrames := a.CompositeFrames()
	if len(gotFrames) != len(wantFrames) {
		t.Fatalf("composited frame count: got %d, want %d", len(gotFrames), len(wantFrames))
	}
	for i := range wantFrames {
		if !imagesEqual(gotFrames[i], wantFrames[i]) {
			t.Errorf("composited frame %d pixels differ", i)
		}
	}
}

func chunkLayout(t *testing.T, data []byte) (types []string, seqs []uint32) {
	t.Helper()
	r := bytes.NewReader(data[8:])
	for {
		typ, payload, err := readChunk(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("readChunk: %v", err)
		}
		types = append(types, typ)
		if typ == chunkFCTL || typ == chunkFDAT {
			seqs = append(seqs, binary.BigEndian.Uint32(payload[0:4]))
		}
	}
	return types, seqs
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
	types, seqs := chunkLayout(t, buf.Bytes())
	wantTypes := []string{"IHDR", "acTL", "IDAT", "fcTL", "fdAT", "fcTL", "fdAT", "IEND"}
	if !slices.Equal(types, wantTypes) {
		t.Fatalf("chunk order: got %v, want %v", types, wantTypes)
	}
	if !slices.Equal(seqs, []uint32{0, 1, 2, 3}) {
		t.Fatalf("sequence numbers: got %v, want [0 1 2 3]", seqs)
	}

	// A non-APNG PNG decoder must still see the default image.
	img, err := png.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("stdlib png.Decode: %v", err)
	}
	if got := img.Bounds(); got.Dx() != 8 || got.Dy() != 8 {
		t.Errorf("default image bounds: got %v, want 8x8", got)
	}
}

func TestEncode_BackgroundSizeMismatch(t *testing.T) {
	tests := []struct {
		name     string
		canvasW  int
		canvasH  int
		bgW, bgH int
	}{
		{"smaller background", 8, 8, 4, 4},
		{"larger background", 4, 4, 8, 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &APNG{
				Width:      tt.canvasW,
				Height:     tt.canvasH,
				Background: solidImage(tt.bgW, tt.bgH, color.RGBA{128, 128, 128, 255}),
				Frames:     []Frame{{Image: solidImage(1, 1, color.RGBA{255, 0, 0, 255})}},
			}
			var buf bytes.Buffer
			if err := Encode(a, &buf); !errors.Is(err, ErrBackgroundSize) {
				t.Fatalf("got %v, want ErrBackgroundSize", err)
			}
			if buf.Len() != 0 {
				t.Errorf("Encode wrote %d bytes before returning an error", buf.Len())
			}
		})
	}
}

func TestEncode_FrameOutsideCanvas(t *testing.T) {
	a := &APNG{
		Width:  4,
		Height: 4,
		Frames: []Frame{{
			Image:   solidImage(2, 2, color.RGBA{255, 0, 0, 255}),
			XOffset: 3,
			YOffset: 3,
		}},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); !errors.Is(err, ErrFrameOutsideCanvas) {
		t.Fatalf("got %v, want ErrFrameOutsideCanvas", err)
	}
	if buf.Len() != 0 {
		t.Errorf("Encode wrote %d bytes before returning an error", buf.Len())
	}
}

func TestEncode_ChunkOrderWithoutBackground(t *testing.T) {
	a := &APNG{
		Width:  4,
		Height: 4,
		Frames: []Frame{
			{Image: solidImage(4, 4, color.RGBA{255, 0, 0, 255})},
			{Image: solidImage(4, 4, color.RGBA{0, 255, 0, 255})},
		},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatal(err)
	}
	types, seqs := chunkLayout(t, buf.Bytes())
	wantTypes := []string{"IHDR", "acTL", "fcTL", "IDAT", "fcTL", "fdAT", "IEND"}
	if !slices.Equal(types, wantTypes) {
		t.Fatalf("chunk order: got %v, want %v", types, wantTypes)
	}
	if !slices.Equal(seqs, []uint32{0, 1, 2}) {
		t.Fatalf("sequence numbers: got %v, want [0 1 2]", seqs)
	}
}

func noiseImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = uint8(r.Uint32())
		img.Pix[i+1] = uint8(r.Uint32())
		img.Pix[i+2] = uint8(r.Uint32())
		img.Pix[i+3] = 255
	}
	return img
}

func TestEncode_SplitsLargeIDAT(t *testing.T) {
	a := &APNG{
		Width:  640,
		Height: 640,
		Frames: []Frame{{Image: noiseImage(640, 640)}},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatal(err)
	}
	types, _ := chunkLayout(t, buf.Bytes())
	idatCount := 0
	for _, typ := range types {
		if typ == chunkIDAT {
			idatCount++
		}
	}
	if idatCount < 2 {
		t.Fatalf("got %d IDAT chunks, want at least 2", idatCount)
	}
	got, err := Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got.Width != 640 || got.Height != 640 {
		t.Errorf("canvas: got %dx%d, want 640x640", got.Width, got.Height)
	}
}

func TestEncode_NilAPNG(t *testing.T) {
	var buf bytes.Buffer
	if err := Encode(nil, &buf); !errors.Is(err, ErrNilAPNG) {
		t.Fatalf("got %v, want ErrNilAPNG", err)
	}
	if buf.Len() != 0 {
		t.Errorf("wrote %d bytes", buf.Len())
	}
}

func TestEncode_InvalidOps(t *testing.T) {
	tests := []struct {
		name string
		set  func(*Frame)
		want error
	}{
		{"dispose", func(f *Frame) { f.DisposeOp = DisposeOp(3) }, ErrInvalidDisposeOp},
		{"blend", func(f *Frame) { f.BlendOp = BlendOp(2) }, ErrInvalidBlendOp},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := Frame{Image: solidImage(1, 1, color.RGBA{255, 0, 0, 255})}
			tt.set(&f)
			a := &APNG{Width: 1, Height: 1, Frames: []Frame{f}}
			var buf bytes.Buffer
			if err := Encode(a, &buf); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if buf.Len() != 0 {
				t.Errorf("wrote %d bytes before returning an error", buf.Len())
			}
		})
	}
}
