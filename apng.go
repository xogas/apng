package apng

import (
	"image"
	"time"
)

// APNG represents an animated PNG image.
//
// Width and Height are the canvas size. Encode computes a missing dimension
// from frame bounds and Background and never modifies the value. Decode fills
// them from the IHDR chunk.
type APNG struct {
	Width, Height int
	Frames        []Frame
	LoopCount     uint32      // 0 = loop forever
	Background    image.Image // optional default image for non-APNG viewers
}

// CompositeFrames returns the fully composited canvas for each display frame.
// The returned images are independent copies. Animation starts from a
// transparent canvas; Background is a default-image fallback for non-APNG
// viewers and is not composited into these frames.
func (a *APNG) CompositeFrames() []*image.NRGBA {
	canvasW, canvasH := a.Width, a.Height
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

// Frame represents one animation frame. Image is a pixel fragment placed at
// (XOffset, YOffset); Encode composites, diffs, and crops it. After Decode,
// Image is an *image.NRGBA fragment.
type Frame struct {
	Image    image.Image
	XOffset  int
	YOffset  int
	DelayNum uint16
	DelayDen uint16 // 0 is treated as 100 per APNG spec

	DisposeOp DisposeOp
	BlendOp   BlendOp
}

// DisposeOp controls how a frame's region is treated before the next frame.
type DisposeOp uint8

const (
	DisposeOpNone       DisposeOp = iota // leave canvas unchanged
	DisposeOpBackground                  // clear frame region to transparent
	DisposeOpPrevious                    // restore to pre-render state
)

// BlendOp controls how a frame's pixels are combined with the canvas.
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
