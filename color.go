package apng

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
)

func rgbaFromRawPixels(pix []byte, width, height int, ihdr *ihdrData) (*image.RGBA, error) {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	if width == 0 || height == 0 {
		return dst, nil
	}

	switch ihdr.colorType {

	case 0: // Grayscale
		switch ihdr.bitDepth {
		case 8:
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
		case 16:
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
		case 1, 2, 4:
			rowStride := (int(ihdr.bitDepth)*width + 7) / 8
			return rgbaFromGrayBits(pix, width, height, int(ihdr.bitDepth),
				rowStride, ihdr.hasTRNS, ihdr.trnsGray), nil
		default:
			return nil, fmt.Errorf("apng: unsupported bit depth %d for color type %d", ihdr.bitDepth, ihdr.colorType)
		}

	case 2: // RGB
		switch ihdr.bitDepth {
		case 8:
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
		case 16:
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
		default:
			return nil, fmt.Errorf("apng: unsupported bit depth %d for color type %d", ihdr.bitDepth, ihdr.colorType)
		}

	case 3: // Indexed
		if ihdr.palette == nil {
			return nil, fmt.Errorf("apng: indexed color requires PLTE chunk")
		}
		switch ihdr.bitDepth {
		case 8:
			for y := range height {
				di := dst.PixOffset(0, y)
				for x := range width {
					idx := pix[y*width+x]
					if int(idx) >= len(ihdr.palette) {
						di += 4
						continue
					}
					r, g, b, a := ihdr.palette[idx].RGBA()
					dst.Pix[di] = uint8(r >> 8)
					dst.Pix[di+1] = uint8(g >> 8)
					dst.Pix[di+2] = uint8(b >> 8)
					dst.Pix[di+3] = uint8(a >> 8)
					di += 4
				}
			}
		case 1, 2, 4:
			rowStride := (int(ihdr.bitDepth)*width + 7) / 8
			return rgbaFromIndexedBits(pix, width, height, int(ihdr.bitDepth),
				rowStride, ihdr.palette), nil
		default:
			return nil, fmt.Errorf("apng: unsupported bit depth %d for color type %d", ihdr.bitDepth, ihdr.colorType)
		}

	case 4: // Grayscale + Alpha
		switch ihdr.bitDepth {
		case 8:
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
		case 16:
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
		default:
			return nil, fmt.Errorf("apng: unsupported bit depth %d for color type %d", ihdr.bitDepth, ihdr.colorType)
		}

	case 6: // RGBA
		switch ihdr.bitDepth {
		case 8:
			copy(dst.Pix, pix)
		case 16:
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
		default:
			return nil, fmt.Errorf("apng: unsupported bit depth %d for color type %d", ihdr.bitDepth, ihdr.colorType)
		}

	default:
		return nil, fmt.Errorf("apng: unsupported color type %d", ihdr.colorType)
	}

	return dst, nil
}

func rgbaFromGrayBits(pix []byte, width, height, depth, rowStride int, hasTRNS bool, trnsGray uint16) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	mask := byte(1<<depth - 1)
	trns := byte(trnsGray >> 8) // normalized by parseTRNS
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

func rgbaFromIndexedBits(pix []byte, width, height, depth, rowStride int, palette color.Palette) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	mask := byte(1<<depth - 1)
	for y := range height {
		di := dst.PixOffset(0, y)
		bitOff := y * rowStride * 8
		for range width {
			byteIdx := bitOff / 8
			bitIdx := 8 - depth - (bitOff % 8)
			idx := int((pix[byteIdx] >> bitIdx) & mask)
			if idx < len(palette) {
				r, g, b, a := palette[idx].RGBA()
				dst.Pix[di] = uint8(r >> 8)
				dst.Pix[di+1] = uint8(g >> 8)
				dst.Pix[di+2] = uint8(b >> 8)
				dst.Pix[di+3] = uint8(a >> 8)
			}
			di += 4
			bitOff += depth
		}
	}
	return dst
}
