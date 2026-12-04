package apng

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestEncode_SemiTransparentInterop(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 128})

	var apngBuf bytes.Buffer
	if err := Encode(&APNG{Width: 1, Height: 1, Frames: []Frame{{Image: src}}}, &apngBuf); err != nil {
		t.Fatal(err)
	}

	// A PNG decoder must see the same non-premultiplied color that was encoded.
	got, err := png.Decode(bytes.NewReader(apngBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if want := (color.NRGBA{R: 255, G: 0, B: 0, A: 128}); got.At(0, 0) != want {
		t.Errorf("decoded pixel: got %v, want %v", got.At(0, 0), want)
	}
}

func TestComposite_AlphaOver(t *testing.T) {
	bg := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	bg.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	fg := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	fg.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 128})

	a := &APNG{Width: 1, Height: 1, Frames: []Frame{
		{Image: bg, BlendOp: BlendOpSource},
		{Image: fg, BlendOp: BlendOpOver},
	}}

	got := a.CompositeFrames()[1].NRGBAAt(0, 0)
	want := color.NRGBA{R: 128, G: 0, B: 127, A: 255}
	if got != want {
		t.Errorf("composited pixel: got %v, want %v", got, want)
	}
}
