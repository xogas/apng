package apng

import (
	"bytes"
	"image"
	"image/draw"
)

func compositeOnto(prev *image.NRGBA, canvasW, canvasH int, frame Frame) *image.NRGBA {
	var dst *image.NRGBA
	if prev != nil {
		dst = cloneNRGBA(prev)
	} else {
		dst = image.NewNRGBA(image.Rect(0, 0, canvasW, canvasH))
	}
	if frame.Image == nil {
		return dst
	}

	drawFrame(dst, frame, frame.Image)
	return dst
}

// drawFrame applies the frame blend operation to the destination rectangle.
// src may have a non-zero Bounds().Min; image/draw maps it into dst.
func drawFrame(dst *image.NRGBA, frame Frame, src image.Image) {
	op := draw.Src
	switch frame.BlendOp {
	case BlendOpOver:
		op = draw.Over
	}
	draw.Draw(dst, frame.Bounds(), src, src.Bounds().Min, op)
}

// applyDispose implements DisposeOpBackground. Other dispose operations are
// handled by the caller deciding which canvas to keep.
func applyDispose(dst *image.NRGBA, frame Frame) {
	if frame.DisposeOp == DisposeOpBackground {
		clearRegionNRGBA(dst, frame.Bounds())
	}
}

// diffRegion returns the smallest rectangle containing differing pixels.
// Equal rows are skipped before scanning their pixels. If nothing differs, it
// returns a 1x1 rectangle because APNG frames cannot be empty.
func diffRegion(prev, curr *image.NRGBA) image.Rectangle {
	bounds := curr.Bounds()
	if prev == nil {
		return bounds
	}

	stride := curr.Stride
	minX, minY := bounds.Max.X, bounds.Max.Y
	maxX, maxY := bounds.Min.X, bounds.Min.Y

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		rowStart := (y - bounds.Min.Y) * stride
		rowEnd := rowStart + bounds.Dx()*4
		currRow := curr.Pix[rowStart:rowEnd]
		prevRow := prev.Pix[rowStart:rowEnd]

		if bytes.Equal(currRow, prevRow) {
			continue
		}

		if y < minY {
			minY = y
		}
		if y+1 > maxY {
			maxY = y + 1
		}

		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			off := (x - bounds.Min.X) * 4
			if currRow[off] != prevRow[off] ||
				currRow[off+1] != prevRow[off+1] ||
				currRow[off+2] != prevRow[off+2] ||
				currRow[off+3] != prevRow[off+3] {
				if x < minX {
					minX = x
				}
				if x+1 > maxX {
					maxX = x + 1
				}
			}
		}
	}

	if minX >= maxX || minY >= maxY {
		return image.Rect(bounds.Min.X, bounds.Min.Y, bounds.Min.X+1, bounds.Min.Y+1)
	}

	return image.Rect(minX, minY, maxX, maxY)
}

// deriveNextPrevCanvas selects the canvas the next frame starts from.
// DisposeOpPrevious returns the pre-frame canvas.
func deriveNextPrevCanvas(frame Frame, prevCanvas, currCanvas *image.NRGBA) *image.NRGBA {
	switch frame.DisposeOp {
	case DisposeOpBackground:
		cloned := cloneNRGBA(currCanvas)
		applyDispose(cloned, frame)
		return cloned
	case DisposeOpPrevious:
		return prevCanvas
	default: // DisposeOpNone
		return currCanvas
	}
}

func cropNRGBA(src *image.NRGBA, r image.Rectangle) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), src, r.Min, draw.Src)
	return dst
}

// toNRGBA returns src as a zero-origin, tight-stride NRGBA. Canonical NRGBA
// values are returned unchanged to avoid a copy.
func toNRGBA(src image.Image) *image.NRGBA {
	if nrgba, ok := src.(*image.NRGBA); ok &&
		nrgba.Bounds().Min == (image.Point{}) &&
		nrgba.Stride == nrgba.Bounds().Dx()*4 {
		return nrgba
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

func cloneNRGBA(src *image.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	return dst
}

func clearRegionNRGBA(img *image.NRGBA, r image.Rectangle) {
	draw.Draw(img, r, image.Transparent, image.Point{}, draw.Src)
}
