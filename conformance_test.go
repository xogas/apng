package apng

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// These fixtures were produced by ffmpeg from raw source frames, not by this
// package. See testdata/README.md for provenance.
type conformanceFrame struct {
	color    color.NRGBA
	delayNum uint16
	delayDen uint16
}

type conformanceCase struct {
	name          string
	file          string
	width, height int
	loop          uint32
	frames        []conformanceFrame
}

func solidConformanceFrames(colors ...color.NRGBA) []conformanceFrame {
	frames := make([]conformanceFrame, len(colors))
	for i, c := range colors {
		frames[i] = conformanceFrame{color: c, delayNum: 1, delayDen: 2}
	}
	return frames
}

func conformanceCases() []conformanceCase {
	return []conformanceCase{
		{
			name:  "rgba8",
			file:  "ffmpeg-rgba8-8x8.apng",
			width: 8, height: 8,
			frames: solidConformanceFrames(
				color.NRGBA{R: 255, A: 255},
				color.NRGBA{G: 255, A: 255},
				color.NRGBA{B: 255, A: 255},
			),
		},
		{
			name:  "rgba8 loop3",
			file:  "ffmpeg-rgba8-loop3-8x8.apng",
			width: 8, height: 8,
			loop: 3,
			frames: solidConformanceFrames(
				color.NRGBA{R: 255, A: 255},
				color.NRGBA{G: 255, A: 255},
				color.NRGBA{B: 255, A: 255},
			),
		},
		{
			name:  "rgb8",
			file:  "ffmpeg-rgb8-4x4.apng",
			width: 4, height: 4,
			frames: solidConformanceFrames(
				color.NRGBA{R: 255, A: 255},
				color.NRGBA{G: 255, A: 255},
				color.NRGBA{B: 255, A: 255},
			),
		},
		{
			name:  "gray8",
			file:  "ffmpeg-gray8-4x4.apng",
			width: 4, height: 4,
			frames: solidConformanceFrames(
				color.NRGBA{R: 17, G: 17, B: 17, A: 255},
				color.NRGBA{R: 128, G: 128, B: 128, A: 255},
				color.NRGBA{R: 240, G: 240, B: 240, A: 255},
			),
		},
		{
			name:  "gray16",
			file:  "ffmpeg-gray16-4x4.apng",
			width: 4, height: 4,
			frames: solidConformanceFrames(
				color.NRGBA{R: 0x12, G: 0x12, B: 0x12, A: 255},
				color.NRGBA{R: 0xab, G: 0xab, B: 0xab, A: 255},
				color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 255},
			),
		},
		{
			name:  "rgba16",
			file:  "ffmpeg-rgba16-4x4.apng",
			width: 4, height: 4,
			frames: solidConformanceFrames(
				color.NRGBA{R: 0x12, A: 255},
				color.NRGBA{G: 0x56, A: 255},
				color.NRGBA{B: 0x9a, A: 255},
			),
		},
	}
}

func decodeConformanceAPNG(t *testing.T, file string) *APNG {
	t.Helper()
	path := filepath.Join("testdata", file)
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close() //nolint: errcheck

	a, err := Decode(f)
	if err != nil {
		t.Fatalf("Decode(%s): %v", path, err)
	}
	return a
}

func TestConformance_FFmpeg(t *testing.T) {
	for _, tc := range conformanceCases() {
		t.Run(tc.name, func(t *testing.T) {
			a := decodeConformanceAPNG(t, tc.file)
			if a.Width != tc.width || a.Height != tc.height {
				t.Errorf("canvas: got %dx%d, want %dx%d", a.Width, a.Height, tc.width, tc.height)
			}
			if a.LoopCount != tc.loop {
				t.Errorf("LoopCount: got %d, want %d", a.LoopCount, tc.loop)
			}
			if a.Background != nil {
				t.Error("Background: got non-nil, want nil (ffmpeg frame 0 is animated)")
			}
			if len(a.Frames) != len(tc.frames) {
				t.Fatalf("frames: got %d, want %d", len(a.Frames), len(tc.frames))
			}

			composited := a.CompositeFrames()
			if len(composited) != len(tc.frames) {
				t.Fatalf("composited frames: got %d, want %d", len(composited), len(tc.frames))
			}
			wantBounds := image.Rect(0, 0, tc.width, tc.height)
			for i, want := range tc.frames {
				frame := a.Frames[i]
				if frame.Bounds() != wantBounds {
					t.Errorf("frame %d bounds: got %v, want %v", i, frame.Bounds(), wantBounds)
				}
				if frame.Image == nil {
					t.Fatalf("frame %d: nil Image", i)
				}
				if _, ok := frame.Image.(*image.NRGBA); !ok {
					t.Errorf("frame %d: image type %T, want *image.NRGBA", i, frame.Image)
				}
				if frame.DelayNum != want.delayNum || frame.DelayDen != want.delayDen {
					t.Errorf("frame %d delay: got %d/%d, want %d/%d",
						i, frame.DelayNum, frame.DelayDen, want.delayNum, want.delayDen)
				}
				wantDelay := time.Duration(want.delayNum) * time.Second / time.Duration(want.delayDen)
				if got := frame.Delay(); got != wantDelay {
					t.Errorf("frame %d Delay(): got %v, want %v", i, got, wantDelay)
				}
				if frame.DisposeOp != DisposeOpNone {
					t.Errorf("frame %d DisposeOp: got %d, want DisposeOpNone", i, frame.DisposeOp)
				}
				if frame.BlendOp != BlendOpSource {
					t.Errorf("frame %d BlendOp: got %d, want BlendOpSource", i, frame.BlendOp)
				}
				if !imagesEqual(composited[i], solidImage(tc.width, tc.height, want.color)) {
					t.Errorf("frame %d: composited pixels differ from source frame", i)
				}
			}
		})
	}
}

func checkConformanceFrame(t *testing.T, index int, frame Frame, bounds image.Rectangle, dispose DisposeOp, blend BlendOp) {
	t.Helper()
	if frame.Bounds() != bounds {
		t.Errorf("frame %d bounds: got %v, want %v", index, frame.Bounds(), bounds)
	}
	if frame.DisposeOp != dispose {
		t.Errorf("frame %d DisposeOp: got %d, want %d", index, frame.DisposeOp, dispose)
	}
	if frame.BlendOp != blend {
		t.Errorf("frame %d BlendOp: got %d, want %d", index, frame.BlendOp, blend)
	}
	if frame.DelayNum != 1 || frame.DelayDen != 2 {
		t.Errorf("frame %d delay: got %d/%d, want 1/2", index, frame.DelayNum, frame.DelayDen)
	}
}

func expectedRedSquare() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 2; y < 6; y++ {
		for x := 2; x < 6; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	return img
}

func expectedBlueWithOverSquare() *image.NRGBA {
	img := solidImage(8, 8, color.NRGBA{B: 255, A: 255})
	for y := 2; y < 6; y++ {
		for x := 2; x < 6; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, A: 128})
		}
	}
	return img
}

func expectedPaletteFrame(square color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	img.SetNRGBA(2, 0, color.NRGBA{B: 255, A: 255})
	for y := 2; y < 4; y++ {
		for x := 2; x < 4; x++ {
			img.SetNRGBA(x, y, square)
		}
	}
	return img
}

func TestConformance_FFmpegFeatures(t *testing.T) {
	t.Run("dispose background", func(t *testing.T) {
		a := decodeConformanceAPNG(t, "ffmpeg-dispose-background-8x8.apng")
		if a.Width != 8 || a.Height != 8 || len(a.Frames) != 3 {
			t.Fatalf("canvas/frames: got %dx%d/%d, want 8x8/3", a.Width, a.Height, len(a.Frames))
		}
		checkConformanceFrame(t, 0, a.Frames[0], image.Rect(0, 0, 8, 8), DisposeOpNone, BlendOpSource)
		checkConformanceFrame(t, 1, a.Frames[1], image.Rect(2, 2, 6, 6), DisposeOpBackground, BlendOpSource)
		checkConformanceFrame(t, 2, a.Frames[2], image.Rect(0, 0, 1, 1), DisposeOpNone, BlendOpSource)

		composited := a.CompositeFrames()
		if !imagesEqual(composited[0], image.NewNRGBA(image.Rect(0, 0, 8, 8))) {
			t.Error("frame 0: expected transparent canvas")
		}
		if !imagesEqual(composited[1], expectedRedSquare()) {
			t.Error("frame 1: expected red square")
		}
		if !imagesEqual(composited[2], image.NewNRGBA(image.Rect(0, 0, 8, 8))) {
			t.Error("frame 2: expected transparent canvas after background dispose")
		}
	})

	t.Run("dispose previous and blend over", func(t *testing.T) {
		a := decodeConformanceAPNG(t, "ffmpeg-dispose-previous-blend-over-8x8.apng")
		if a.Width != 8 || a.Height != 8 || len(a.Frames) != 3 {
			t.Fatalf("canvas/frames: got %dx%d/%d, want 8x8/3", a.Width, a.Height, len(a.Frames))
		}
		checkConformanceFrame(t, 0, a.Frames[0], image.Rect(0, 0, 8, 8), DisposeOpNone, BlendOpSource)
		checkConformanceFrame(t, 1, a.Frames[1], image.Rect(2, 2, 6, 6), DisposeOpPrevious, BlendOpSource)
		checkConformanceFrame(t, 2, a.Frames[2], image.Rect(0, 0, 1, 1), DisposeOpNone, BlendOpOver)

		composited := a.CompositeFrames()
		if !imagesEqual(composited[0], solidImage(8, 8, color.NRGBA{B: 255, A: 255})) {
			t.Error("frame 0: expected blue canvas")
		}
		if !imagesEqual(composited[1], expectedBlueWithOverSquare()) {
			t.Error("frame 1: expected blue canvas with semi-transparent red square")
		}
		if !imagesEqual(composited[2], solidImage(8, 8, color.NRGBA{B: 255, A: 255})) {
			t.Error("frame 2: expected blue canvas after previous dispose")
		}
	})

	t.Run("palette with transparency", func(t *testing.T) {
		a := decodeConformanceAPNG(t, "ffmpeg-palette-trns-8x8.apng")
		if a.Width != 8 || a.Height != 8 || len(a.Frames) != 3 {
			t.Fatalf("canvas/frames: got %dx%d/%d, want 8x8/3", a.Width, a.Height, len(a.Frames))
		}
		checkConformanceFrame(t, 0, a.Frames[0], image.Rect(0, 0, 8, 8), DisposeOpNone, BlendOpSource)
		checkConformanceFrame(t, 1, a.Frames[1], image.Rect(2, 2, 4, 4), DisposeOpNone, BlendOpSource)
		checkConformanceFrame(t, 2, a.Frames[2], image.Rect(2, 2, 4, 4), DisposeOpNone, BlendOpSource)

		composited := a.CompositeFrames()
		want := []*image.NRGBA{
			expectedPaletteFrame(color.NRGBA{R: 255, A: 255}),
			expectedPaletteFrame(color.NRGBA{G: 255, A: 255}),
			expectedPaletteFrame(color.NRGBA{B: 255, A: 255}),
		}
		for i := range want {
			if !imagesEqual(composited[i], want[i]) {
				t.Errorf("frame %d: composited pixels differ from palette source frame", i)
			}
		}
		if got := composited[0].NRGBAAt(7, 7); got != (color.NRGBA{}) {
			t.Errorf("transparent tRNS pixel: got %v, want transparent", got)
		}
	})
}
