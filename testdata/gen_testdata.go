// This program generates golden test data files in the testdata/ directory.
// Run it with: go run testdata/gen_testdata.go
//
// The generated files are checked into the repo and used by TestDecode_Golden.
package main

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"

	apng "github.com/xogas/apng"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	tests := []struct {
		name string
		a    *apng.APNG
	}{
		{
			name: "1x1-white",
			a: &apng.APNG{
				Width:  1,
				Height: 1,
				Frames: []apng.Frame{
					{
						Image:   solidImage(1, 1, color.RGBA{255, 255, 255, 255}),
						BlendOp: apng.BlendOpSource,
					},
				},
			},
		},
		{
			name: "1x1-red",
			a: &apng.APNG{
				Width:  1,
				Height: 1,
				Frames: []apng.Frame{
					{
						Image:   solidImage(1, 1, color.RGBA{255, 0, 0, 255}),
						BlendOp: apng.BlendOpSource,
					},
				},
			},
		},
		{
			name: "1x1-transparent",
			a: &apng.APNG{
				Width:  1,
				Height: 1,
				Frames: []apng.Frame{
					{
						Image:   solidImage(1, 1, color.RGBA{0, 0, 0, 0}),
						BlendOp: apng.BlendOpSource,
					},
				},
			},
		},
		{
			name: "4x4-checkerboard",
			a: &apng.APNG{
				Width:  4,
				Height: 4,
				Frames: []apng.Frame{
					{
						Image:   checkerboardImage(4, 4, 1, color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 0, 255}),
						BlendOp: apng.BlendOpSource,
					},
				},
			},
		},
		{
			name: "two-frames-source",
			a: &apng.APNG{
				Width:  16,
				Height: 16,
				Frames: []apng.Frame{
					{
						Image:   solidImage(16, 16, color.RGBA{255, 0, 0, 255}),
						BlendOp: apng.BlendOpSource,
					},
					{
						Image:   solidImage(8, 8, color.RGBA{0, 255, 0, 255}),
						XOffset: 4, YOffset: 4,
						BlendOp: apng.BlendOpSource,
					},
				},
			},
		},
		{
			name: "two-frames-over",
			a: &apng.APNG{
				Width:  16,
				Height: 16,
				Frames: []apng.Frame{
					{
						Image:   solidImage(16, 16, color.RGBA{0, 0, 255, 255}),
						BlendOp: apng.BlendOpSource,
					},
					{
						Image:   solidImage(8, 8, color.RGBA{255, 0, 0, 128}),
						XOffset: 4, YOffset: 4,
						BlendOp: apng.BlendOpOver,
					},
				},
			},
		},
		{
			name: "dispose-background",
			a: &apng.APNG{
				Width:  16,
				Height: 16,
				Frames: []apng.Frame{
					{
						Image:     solidImage(16, 16, color.RGBA{255, 0, 0, 255}),
						BlendOp:   apng.BlendOpSource,
						DisposeOp: apng.DisposeOpNone,
					},
					{
						Image:   solidImage(8, 8, color.RGBA{0, 255, 0, 255}),
						XOffset: 4, YOffset: 4,
						BlendOp:   apng.BlendOpSource,
						DisposeOp: apng.DisposeOpBackground,
					},
				},
			},
		},
		{
			name: "dispose-previous",
			a: &apng.APNG{
				Width:  16,
				Height: 16,
				Frames: []apng.Frame{
					{
						Image:     solidImage(16, 16, color.RGBA{255, 0, 0, 255}),
						BlendOp:   apng.BlendOpSource,
						DisposeOp: apng.DisposeOpPrevious,
					},
					{
						Image:   solidImage(8, 8, color.RGBA{0, 255, 0, 255}),
						XOffset: 4, YOffset: 4,
						BlendOp:   apng.BlendOpSource,
						DisposeOp: apng.DisposeOpPrevious,
					},
				},
			},
		},
		{
			name: "loop-forever",
			a: &apng.APNG{
				Width:     8,
				Height:    8,
				LoopCount: 0,
				Frames: []apng.Frame{
					{
						Image:   solidImage(8, 8, color.RGBA{255, 0, 0, 255}),
						BlendOp: apng.BlendOpSource,
					},
				},
			},
		},
		{
			name: "loop-3-times",
			a: &apng.APNG{
				Width:     8,
				Height:    8,
				LoopCount: 3,
				Frames: []apng.Frame{
					{
						Image:   solidImage(8, 8, color.RGBA{255, 0, 0, 255}),
						BlendOp: apng.BlendOpSource,
					},
				},
			},
		},
		{
			name: "frame-delay",
			a: &apng.APNG{
				Width:  8,
				Height: 8,
				Frames: []apng.Frame{
					{
						Image:    solidImage(8, 8, color.RGBA{255, 0, 0, 255}),
						BlendOp:  apng.BlendOpSource,
						DelayNum: 1,
						DelayDen: 50,
					},
				},
			},
		},
		{
			name: "alpha-gradient",
			a: &apng.APNG{
				Width:  4,
				Height: 4,
				Frames: []apng.Frame{
					{
						Image:   alphaGradientImage(4, 4),
						BlendOp: apng.BlendOpSource,
					},
				},
			},
		},
		{
			name: "large-64x64",
			a: &apng.APNG{
				Width:  64,
				Height: 64,
				Frames: []apng.Frame{
					{
						Image:   checkerboardImage(64, 64, 8, color.RGBA{255, 255, 255, 255}, color.RGBA{128, 128, 128, 255}),
						BlendOp: apng.BlendOpSource,
					},
				},
			},
		},
	}

	for _, tt := range tests {
		path := filepath.Join("testdata", tt.name+".png")
		f, err := os.Create(path)
		if err != nil {
			return fmt.Errorf("create %s: %w", path, err)
		}
		if err := apng.Encode(tt.a, f); err != nil {
			f.Close()
			os.Remove(path)
			return fmt.Errorf("encode %s: %w", path, err)
		}
		f.Close()
		fmt.Printf("created %s\n", path)
	}
	return nil
}

func solidImage(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func checkerboardImage(w, h, size int, c1, c2 color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if (x/size+y/size)%2 == 0 {
				img.SetRGBA(x, y, c1)
			} else {
				img.SetRGBA(x, y, c2)
			}
		}
	}
	return img
}

func alphaGradientImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			alpha := uint8((x + y) * 255 / (w + h - 2))
			img.SetRGBA(x, y, color.RGBA{255, 0, 0, alpha})
		}
	}
	return img
}
