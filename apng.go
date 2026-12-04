/*
Package apng provides a zero-dependency encoder and decoder for Animated PNG (APNG) files.

Usage --- decode:

	a, err := apng.Decode(r)
	fmt.Printf("%d frames, canvas %d×%d\n", len(a.Frames), a.Width, a.Height)

Usage --- encode:

	a := &apng.APNG{Frames: frames, LoopCount: 0}
	err := apng.Encode(a, w)

The encoder operates directly on zlib-compressed, PNG-filtered scanlines without
the image/png round-trip. It always produces RGBA8 output. The decoder handles
all PNG color types (0-6) and bit depths.
*/
package apng

import (
	"image"
	"io"
	"time"
)

// APNG represents an animated PNG image.
//
// Encode: if Width or Height is zero, the encoder computes the canvas size
// from the union of all frame bounds and writes it back to the struct.
//
// Decode: Width and Height are populated from the IHDR chunk.
type APNG struct {
	Width, Height uint32
	Frames        []Frame
	LoopCount     uint32      // 0 = loop forever
	Background    image.Image // optional static fallback for non-APNG viewers
}

// CompositeFrames returns the fully composited canvas for each display frame.
// The returned images are independent copies.
func (a *APNG) CompositeFrames() []*image.NRGBA {
	canvasW, canvasH := int(a.Width), int(a.Height)
	if canvasW == 0 || canvasH == 0 {
		for _, f := range a.Frames {
			if f.Image == nil {
				continue
			}
			if r := f.XOffset + f.Image.Bounds().Dx(); r > canvasW {
				canvasW = r
			}
			if b := f.YOffset + f.Image.Bounds().Dy(); b > canvasH {
				canvasH = b
			}
		}
	}

	result := make([]*image.NRGBA, len(a.Frames))
	var prevCanvas *image.NRGBA
	for i, frame := range a.Frames {
		canvas := compositeOnto(prevCanvas, canvasW, canvasH, frame)
		result[i] = cloneNRGBA(canvas)
		prevCanvas = deriveNextPrevCanvas(frame, prevCanvas, canvas)
	}
	return result
}

// Frame represents one animation frame. Image stores the raw pixel fragment ---
// the encoder composites, diffs, and crops it automatically. On Decode, Image
// is an *image.NRGBA holding the fragment written by the encoder.
type Frame struct {
	Image    image.Image
	XOffset  int
	YOffset  int
	DelayNum uint16
	DelayDen uint16 // 0 is treated as 100 per APNG spec

	DisposeOp DisposeOp
	BlendOp   BlendOp
}

type DisposeOp uint8

const (
	DisposeOpNone       DisposeOp = iota // leave canvas unchanged
	DisposeOpBackground                  // clear frame region to transparent
	DisposeOpPrevious                    // restore to pre-render state
)

type BlendOp uint8

const (
	BlendOpSource BlendOp = iota // replace canvas pixels
	BlendOpOver                  // alpha-blend onto canvas
)

// Bounds returns the frame's region in canvas coordinates.
func (f *Frame) Bounds() image.Rectangle {
	if f.Image == nil {
		return image.Rectangle{}
	}
	w := f.XOffset + f.Image.Bounds().Dx()
	h := f.YOffset + f.Image.Bounds().Dy()
	return image.Rect(f.XOffset, f.YOffset, w, h)
}

// Delay returns the frame display duration. DelayDen of 0 is treated as 100.
func (f *Frame) Delay() time.Duration {
	den := f.DelayDen
	if den == 0 {
		den = 100
	}
	return time.Duration(f.DelayNum) * time.Second / time.Duration(den)
}

// Decode reads an APNG from r.
//
// Returns ErrInvalidSignature, ErrNotAPNG, or a wrapped ErrCRCMismatch on failure.
func Decode(r io.Reader) (*APNG, error) {
	decoder, err := newDecoder(r)
	if err != nil {
		return nil, err
	}
	return decoder.decode()
}

// Encode writes a to w in APNG format.
//
// All frames must have non-nil Image and non-negative offsets.
// On return, apng.Width and apng.Height hold the canvas dimensions used.
func Encode(apng *APNG, w io.Writer) error {
	encoder, err := newEncoder(apng, w)
	if err != nil {
		return err
	}
	return encoder.encode()
}
