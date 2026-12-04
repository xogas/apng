package apng

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
)

// nrgbaFromRawPixels converts unfiltered PNG pixel bytes to canonical NRGBA.
// Packed low-bit-depth rows are expanded, 16-bit samples are downscaled to
// 8-bit, and tRNS entries become transparent pixels.
func nrgbaFromRawPixels(pix []byte, width, height int, ihdr *ihdrData) (*image.NRGBA, error) {
	switch ihdr.colorType {
	case 0:
		return nrgbaFromGray(pix, width, height, ihdr)
	case 2:
		return nrgbaFromRGB(pix, width, height, ihdr)
	case 3:
		return nrgbaFromIndexed(pix, width, height, ihdr)
	case 4:
		return nrgbaFromGrayAlpha(pix, width, height, ihdr)
	case 6:
		return nrgbaFromRGBA(pix, width, height, ihdr)
	default:
		return nil, fmt.Errorf("apng: unsupported color type %d", ihdr.colorType)
	}
}

func unsupportedBitDepth(ihdr *ihdrData) error {
	return fmt.Errorf("apng: unsupported bit depth %d for color type %d", ihdr.bitDepth, ihdr.colorType)
}

func nrgbaFromGray(pix []byte, width, height int, ihdr *ihdrData) (*image.NRGBA, error) {
	switch ihdr.bitDepth {
	case 1, 2, 4:
		rowStride := (int(ihdr.bitDepth)*width + 7) / 8
		return nrgbaFromGrayBits(pix, width, height, int(ihdr.bitDepth),
			rowStride, ihdr.hasTRNS, ihdr.trnsGray), nil
	case 8:
		return nrgbaFromGray8(pix, width, height, ihdr), nil
	case 16:
		return nrgbaFromGray16(pix, width, height, ihdr), nil
	default:
		return nil, unsupportedBitDepth(ihdr)
	}
}

func nrgbaFromGray8(pix []byte, width, height int, ihdr *ihdrData) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	trns := uint8(ihdr.trnsGray >> 8)
	for y := range height {
		di := dst.PixOffset(0, y)
		si := y * width
		for x := range width {
			g := pix[si+x]
			a := uint8(0xFF)
			if ihdr.hasTRNS && g == trns {
				a = 0
			}
			dst.Pix[di] = g
			dst.Pix[di+1] = g
			dst.Pix[di+2] = g
			dst.Pix[di+3] = a
			di += 4
		}
	}
	return dst
}

func nrgbaFromGray16(pix []byte, width, height int, ihdr *ihdrData) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		di := dst.PixOffset(0, y)
		for x := range width {
			g := binary.BigEndian.Uint16(pix[(y*width+x)*2:])
			g8 := uint8(g >> 8)
			a := uint8(0xFF)
			if ihdr.hasTRNS && g == ihdr.trnsGray {
				a = 0
			}
			dst.Pix[di] = g8
			dst.Pix[di+1] = g8
			dst.Pix[di+2] = g8
			dst.Pix[di+3] = a
			di += 4
		}
	}
	return dst
}

func nrgbaFromRGB(pix []byte, width, height int, ihdr *ihdrData) (*image.NRGBA, error) {
	switch ihdr.bitDepth {
	case 8:
		return nrgbaFromRGB8(pix, width, height, ihdr), nil
	case 16:
		return nrgbaFromRGB16(pix, width, height, ihdr), nil
	default:
		return nil, unsupportedBitDepth(ihdr)
	}
}

func nrgbaFromRGB8(pix []byte, width, height int, ihdr *ihdrData) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	tr := uint8(ihdr.trnsR >> 8)
	tg := uint8(ihdr.trnsG >> 8)
	tb := uint8(ihdr.trnsB >> 8)
	for y := range height {
		di := dst.PixOffset(0, y)
		si := y * width * 3
		for x := range width {
			r := pix[si+x*3]
			g := pix[si+x*3+1]
			b := pix[si+x*3+2]
			a := uint8(0xFF)
			if ihdr.hasTRNS && r == tr && g == tg && b == tb {
				a = 0
			}
			dst.Pix[di] = r
			dst.Pix[di+1] = g
			dst.Pix[di+2] = b
			dst.Pix[di+3] = a
			di += 4
		}
	}
	return dst
}

func nrgbaFromRGB16(pix []byte, width, height int, ihdr *ihdrData) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		di := dst.PixOffset(0, y)
		for x := range width {
			r := binary.BigEndian.Uint16(pix[(y*width+x)*6:])
			g := binary.BigEndian.Uint16(pix[(y*width+x)*6+2:])
			b := binary.BigEndian.Uint16(pix[(y*width+x)*6+4:])
			a := uint8(0xFF)
			if ihdr.hasTRNS && r == ihdr.trnsR && g == ihdr.trnsG && b == ihdr.trnsB {
				a = 0
			}
			dst.Pix[di] = uint8(r >> 8)
			dst.Pix[di+1] = uint8(g >> 8)
			dst.Pix[di+2] = uint8(b >> 8)
			dst.Pix[di+3] = a
			di += 4
		}
	}
	return dst
}

func nrgbaFromIndexed(pix []byte, width, height int, ihdr *ihdrData) (*image.NRGBA, error) {
	if ihdr.palette == nil {
		return nil, fmt.Errorf("apng: indexed color requires PLTE chunk")
	}
	switch ihdr.bitDepth {
	case 8:
		return nrgbaFromIndexed8(pix, width, height, ihdr.palette), nil
	case 1, 2, 4:
		rowStride := (int(ihdr.bitDepth)*width + 7) / 8
		return nrgbaFromIndexedBits(pix, width, height, int(ihdr.bitDepth),
			rowStride, ihdr.palette), nil
	default:
		return nil, unsupportedBitDepth(ihdr)
	}
}

func nrgbaFromIndexed8(pix []byte, width, height int, palette []color.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		di := dst.PixOffset(0, y)
		for x := range width {
			idx := pix[y*width+x]
			if int(idx) >= len(palette) {
				di += 4
				continue
			}
			c := palette[idx]
			dst.Pix[di] = c.R
			dst.Pix[di+1] = c.G
			dst.Pix[di+2] = c.B
			dst.Pix[di+3] = c.A
			di += 4
		}
	}
	return dst
}

func nrgbaFromGrayAlpha(pix []byte, width, height int, ihdr *ihdrData) (*image.NRGBA, error) {
	switch ihdr.bitDepth {
	case 8:
		return nrgbaFromGrayAlpha8(pix, width, height), nil
	case 16:
		return nrgbaFromGrayAlpha16(pix, width, height), nil
	default:
		return nil, unsupportedBitDepth(ihdr)
	}
}

func nrgbaFromGrayAlpha8(pix []byte, width, height int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		di := dst.PixOffset(0, y)
		si := y * width * 2
		for x := range width {
			g := pix[si+x*2]
			a := pix[si+x*2+1]
			dst.Pix[di] = g
			dst.Pix[di+1] = g
			dst.Pix[di+2] = g
			dst.Pix[di+3] = a
			di += 4
		}
	}
	return dst
}

func nrgbaFromGrayAlpha16(pix []byte, width, height int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		di := dst.PixOffset(0, y)
		for x := range width {
			g := binary.BigEndian.Uint16(pix[(y*width+x)*4:])
			a := binary.BigEndian.Uint16(pix[(y*width+x)*4+2:])
			dst.Pix[di] = uint8(g >> 8)
			dst.Pix[di+1] = dst.Pix[di]
			dst.Pix[di+2] = dst.Pix[di]
			dst.Pix[di+3] = uint8(a >> 8)
			di += 4
		}
	}
	return dst
}

func nrgbaFromRGBA(pix []byte, width, height int, ihdr *ihdrData) (*image.NRGBA, error) {
	switch ihdr.bitDepth {
	case 8:
		dst := image.NewNRGBA(image.Rect(0, 0, width, height))
		copy(dst.Pix, pix)
		return dst, nil
	case 16:
		return nrgbaFromRGBA16(pix, width, height), nil
	default:
		return nil, unsupportedBitDepth(ihdr)
	}
}

func nrgbaFromRGBA16(pix []byte, width, height int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		di := dst.PixOffset(0, y)
		for x := range width {
			r := binary.BigEndian.Uint16(pix[(y*width+x)*8:])
			g := binary.BigEndian.Uint16(pix[(y*width+x)*8+2:])
			b := binary.BigEndian.Uint16(pix[(y*width+x)*8+4:])
			a := binary.BigEndian.Uint16(pix[(y*width+x)*8+6:])
			dst.Pix[di] = uint8(r >> 8)
			dst.Pix[di+1] = uint8(g >> 8)
			dst.Pix[di+2] = uint8(b >> 8)
			dst.Pix[di+3] = uint8(a >> 8)
			di += 4
		}
	}
	return dst
}

func nrgbaFromGrayBits(pix []byte, width, height, depth, rowStride int, hasTRNS bool, trnsGray uint16) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	mask := byte(1<<depth - 1)
	// parseTRNS normalizes the tRNS sample to the 16-bit domain.
	trns := byte(trnsGray >> 8)
	for y := range height {
		di := dst.PixOffset(0, y)
		bitOff := y * rowStride * 8
		for range width {
			byteIdx := bitOff / 8
			bitIdx := 8 - depth - (bitOff % 8)
			val := (pix[byteIdx] >> bitIdx) & mask
			g := uint8(int(val) * 255 / (1<<depth - 1))
			a := uint8(0xFF)
			if hasTRNS && val == trns {
				a = 0
			}
			dst.Pix[di] = g
			dst.Pix[di+1] = g
			dst.Pix[di+2] = g
			dst.Pix[di+3] = a
			di += 4
			bitOff += depth
		}
	}
	return dst
}

func nrgbaFromIndexedBits(pix []byte, width, height, depth, rowStride int, palette []color.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	mask := byte(1<<depth - 1)
	for y := range height {
		di := dst.PixOffset(0, y)
		bitOff := y * rowStride * 8
		for range width {
			byteIdx := bitOff / 8
			bitIdx := 8 - depth - (bitOff % 8)
			idx := int((pix[byteIdx] >> bitIdx) & mask)
			if idx < len(palette) {
				c := palette[idx]
				dst.Pix[di] = c.R
				dst.Pix[di+1] = c.G
				dst.Pix[di+2] = c.B
				dst.Pix[di+3] = c.A
			}
			di += 4
			bitOff += depth
		}
	}
	return dst
}
