package apng

import (
	"bytes"
	"image"
	"image/draw"
)

func compositeOnto(prev *image.RGBA, canvasW, canvasH int, frame Frame) *image.RGBA {
	var dst *image.RGBA
	if prev != nil {
		dst = cloneRGBA(prev)
	} else {
		dst = image.NewRGBA(image.Rect(0, 0, canvasW, canvasH))
	}
	if frame.Image == nil {
		return dst
	}

	region := frame.Bounds()
	switch frame.BlendOp {
	case BlendOpOver:
		draw.Draw(dst, region, frame.Image, frame.Image.Bounds().Min, draw.Over)
	default: // BlendOpSource
		draw.Draw(dst, region, frame.Image, frame.Image.Bounds().Min, draw.Src)
	}
	return dst
}

func diffRegion(prev, curr *image.RGBA) image.Rectangle {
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

func deriveNextPrevCanvas(frame Frame, prevCanvas, currCanvas *image.RGBA) *image.RGBA {
	switch frame.DisposeOp {
	case DisposeOpBackground:
		cloned := cloneRGBA(currCanvas)
		clearRegionRGBA(cloned, frame.Bounds())
		return cloned
	case DisposeOpPrevious:
		return prevCanvas
	default: // DisposeOpNone
		return currCanvas
	}
}

func cropImage(src *image.RGBA, r image.Rectangle) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), src, r.Min, draw.Src)
	return dst
}

func toRGBA(src image.Image) *image.RGBA {
	if rgba, ok := src.(*image.RGBA); ok &&
		rgba.Bounds().Min == (image.Point{}) &&
		rgba.Stride == rgba.Bounds().Dx()*4 {
		return rgba
	}
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	return dst
}

func clearRegionRGBA(img *image.RGBA, r image.Rectangle) {
	draw.Draw(img, r, image.Transparent, image.Point{}, draw.Src)
}
