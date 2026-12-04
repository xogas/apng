package apng

import (
	"bytes"
	"image"
	"image/color"
	"math/rand/v2"
	"strconv"
	"testing"
)

func benchImage(w, h int, kind string) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	switch kind {
	case "gradient":
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: 255})
			}
		}
	case "noise":
		r := rand.New(rand.NewPCG(1, 2))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i] = uint8(r.Uint32())
			img.Pix[i+1] = uint8(r.Uint32())
			img.Pix[i+2] = uint8(r.Uint32())
			img.Pix[i+3] = 255
		}
	default:
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i] = 40
			img.Pix[i+1] = 120
			img.Pix[i+2] = 200
			img.Pix[i+3] = 255
		}
	}
	return img
}

func benchAPNG(w, h int, kind string) *APNG {
	return &APNG{Width: uint32(w), Height: uint32(h), Frames: []Frame{{Image: benchImage(w, h, kind)}}}
}

func BenchmarkEncode(b *testing.B) {
	for _, kind := range []string{"solid", "gradient", "noise"} {
		for _, size := range []int{256, 1024} {
			a := benchAPNG(size, size, kind)
			b.Run(kind+"/"+strconv.Itoa(size), func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(size * size * 4))
				for b.Loop() {
					var buf bytes.Buffer
					if err := Encode(a, &buf); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func BenchmarkDecode(b *testing.B) {
	for _, kind := range []string{"solid", "gradient", "noise"} {
		for _, size := range []int{256, 1024} {
			var buf bytes.Buffer
			if err := Encode(benchAPNG(size, size, kind), &buf); err != nil {
				b.Fatal(err)
			}
			data := buf.Bytes()
			b.Run(kind+"/"+strconv.Itoa(size), func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(size * size * 4))
				for b.Loop() {
					if _, err := Decode(bytes.NewReader(data)); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func BenchmarkEncodeMultiFrame(b *testing.B) {
	for _, size := range []int{512, 1024} {
		frames := make([]Frame, 60)
		for i := range frames {
			frames[i] = Frame{
				Image:   benchImage(32, 32, "solid"),
				XOffset: (i * 7) % (size - 32),
				YOffset: (i * 11) % (size - 32),
				BlendOp: BlendOpSource,
			}
		}
		a := &APNG{Width: uint32(size), Height: uint32(size), Frames: frames}
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var buf bytes.Buffer
				if err := Encode(a, &buf); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
