package apng

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

func fuzzDecodeOptions() DecodeOptions {
	return DecodeOptions{
		MaxDimension:   128,
		MaxPixels:      1 << 14,
		MaxFrames:      8,
		MaxFrameData:   1 << 16,
		MaxChunkData:   1 << 16,
		MaxTotalPixels: 1 << 16,
	}
}

func fuzzSeedAPNG(f *testing.F) []byte {
	f.Helper()
	a := &APNG{
		Width:      8,
		Height:     8,
		Background: solidImage(8, 8, color.NRGBA{R: 32, G: 64, B: 96, A: 255}),
		Frames: []Frame{
			{
				Image:     solidImage(8, 8, color.NRGBA{R: 255, A: 255}),
				BlendOp:   BlendOpSource,
				DisposeOp: DisposeOpPrevious,
			},
			{
				Image:   solidImage(4, 4, color.NRGBA{G: 255, A: 128}),
				XOffset: 4,
				YOffset: 4,
				BlendOp: BlendOpOver,
			},
		},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		f.Fatalf("Encode seed: %v", err)
	}
	return buf.Bytes()
}

func FuzzDecode(f *testing.F) {
	opts := fuzzDecodeOptions()
	f.Add([]byte{})
	f.Add([]byte("not a png"))
	f.Add([]byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a})
	f.Add(fuzzSeedAPNG(f))

	fixtures, err := filepath.Glob(filepath.Join("testdata", "*.apng"))
	if err != nil {
		f.Fatalf("list conformance seeds: %v", err)
	}
	for _, path := range fixtures {
		data, err := os.ReadFile(path)
		if err != nil {
			f.Fatalf("read conformance seed %s: %v", path, err)
		}
		f.Add(data)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		a, err := DecodeWithOptions(bytes.NewReader(data), opts)
		if err != nil {
			return
		}
		if a == nil {
			t.Fatal("DecodeWithOptions returned nil APNG and nil error")
		}
		if a.Width <= 0 || a.Height <= 0 {
			t.Fatalf("invalid canvas: %dx%d", a.Width, a.Height)
		}
		if uint64(a.Width) > opts.MaxDimension || uint64(a.Height) > opts.MaxDimension {
			t.Fatalf("canvas exceeds MaxDimension: %dx%d", a.Width, a.Height)
		}
		if uint64(a.Width)*uint64(a.Height) > opts.MaxPixels {
			t.Fatalf("canvas exceeds MaxPixels: %dx%d", a.Width, a.Height)
		}
		if uint64(len(a.Frames)) > opts.MaxFrames {
			t.Fatalf("frame count exceeds MaxFrames: %d", len(a.Frames))
		}
		if len(a.Frames) == 0 {
			t.Fatal("decoded APNG has zero frames")
		}

		totalPixels := uint64(0)
		if a.Background != nil {
			if _, ok := a.Background.(*image.NRGBA); !ok {
				t.Fatalf("background type %T, want *image.NRGBA", a.Background)
			}
			totalPixels += uint64(a.Width) * uint64(a.Height)
		}
		for i, frame := range a.Frames {
			if frame.Image == nil {
				t.Fatalf("frame %d has nil Image", i)
			}
			bounds := frame.Bounds()
			if bounds.Min.X < 0 || bounds.Min.Y < 0 ||
				bounds.Max.X > a.Width || bounds.Max.Y > a.Height {
				t.Fatalf("frame %d bounds %v outside canvas %dx%d", i, bounds, a.Width, a.Height)
			}
			if uint64(bounds.Dx())*uint64(bounds.Dy()) > opts.MaxPixels {
				t.Fatalf("frame %d exceeds MaxPixels: %v", i, bounds)
			}
			totalPixels += uint64(bounds.Dx()) * uint64(bounds.Dy())
		}
		if totalPixels > opts.MaxTotalPixels {
			t.Fatalf("total pixels %d exceeds MaxTotalPixels %d", totalPixels, opts.MaxTotalPixels)
		}

		composited := a.CompositeFrames()
		if len(composited) != len(a.Frames) {
			t.Fatalf("CompositeFrames returned %d frames, want %d", len(composited), len(a.Frames))
		}
	})
}
