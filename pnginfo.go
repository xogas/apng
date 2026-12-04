package apng

import "image/color"

// ihdrData is the PNG image description needed to decode scanlines. palette
// and tRNS fields are populated before the first IDAT or fdAT payload.
type ihdrData struct {
	width, height       uint32
	bitDepth, colorType uint8
	palette             []color.NRGBA
	hasTRNS             bool
	trnsGray            uint16 // color type 0
	trnsR, trnsG, trnsB uint16 // color type 2
}

func (ih *ihdrData) bytesPerPixel() int {
	switch ih.colorType {
	case 0:
		return int((ih.bitDepth + 7) / 8)
	case 2:
		return 3 * int(ih.bitDepth/8)
	case 3:
		return 1
	case 4:
		return 2 * int(ih.bitDepth/8)
	case 6:
		return 4 * int(ih.bitDepth/8)
	default:
		return 0
	}
}

// stride returns the number of packed bytes per row before PNG filtering.
func (ih *ihdrData) stride(width int) int {
	switch ih.colorType {
	case 0:
		return (int(ih.bitDepth)*width + 7) / 8
	case 2:
		return 3 * int(ih.bitDepth/8) * width
	case 3:
		return (int(ih.bitDepth)*width + 7) / 8
	case 4:
		return 2 * int(ih.bitDepth/8) * width
	case 6:
		return 4 * int(ih.bitDepth/8) * width
	default:
		return 0
	}
}
