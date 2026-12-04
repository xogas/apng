package apng

import (
	"fmt"
)

func paethPredictor(a, b, c byte) byte {
	pi := int(a) + int(b) - int(c)
	pa := pi - int(a)
	if pa < 0 {
		pa = -pa
	}
	pb := pi - int(b)
	if pb < 0 {
		pb = -pb
	}
	pc := pi - int(c)
	if pc < 0 {
		pc = -pc
	}
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

// filterRow writes one PNG-filtered row: dst[0] is the filter type and dst[1:]
// is the encoded row. prev is the previous unfiltered row, or nil for the first
// row. bpp is the filter distance in bytes.
func filterRow(dst, src, prev []byte, filter uint8, bpp int) {
	dst[0] = filter
	if bpp < 1 {
		bpp = 1
	}

	switch filter {
	case 0: // None
		copy(dst[1:], src)

	case 1: // Sub
		copy(dst[1:1+bpp], src[:bpp])
		for i := bpp; i < len(src); i++ {
			dst[1+i] = src[i] - src[i-bpp]
		}

	case 2: // Up
		if prev == nil {
			copy(dst[1:], src)
		} else {
			for i := range src {
				dst[1+i] = src[i] - prev[i]
			}
		}

	case 3: // Average
		if prev == nil {
			copy(dst[1:1+bpp], src[:bpp])
			for i := bpp; i < len(src); i++ {
				dst[1+i] = src[i] - uint8(int(src[i-bpp])/2)
			}
		} else {
			for i := 0; i < bpp && i < len(src); i++ {
				dst[1+i] = src[i] - uint8(int(prev[i])/2)
			}
			for i := bpp; i < len(src); i++ {
				dst[1+i] = src[i] - uint8((int(src[i-bpp])+int(prev[i]))/2)
			}
		}

	case 4: // Paeth
		if prev == nil {
			copy(dst[1:1+bpp], src[:bpp])
			for i := bpp; i < len(src); i++ {
				dst[1+i] = src[i] - paethPredictor(src[i-bpp], 0, 0)
			}
		} else {
			for i := 0; i < bpp && i < len(src); i++ {
				dst[1+i] = src[i] - paethPredictor(0, prev[i], 0)
			}
			for i := bpp; i < len(src); i++ {
				dst[1+i] = src[i] - paethPredictor(src[i-bpp], prev[i], prev[i-bpp])
			}
		}
	}
}

func revertFilter(dst, filtered, prev []byte, bpp int) error {
	if len(filtered) == 0 {
		return fmt.Errorf("%w: empty filtered row", ErrInvalidFilter)
	}
	filter := filtered[0]
	src := filtered[1:]
	if len(dst) != len(src) {
		return fmt.Errorf("%w: row length mismatch", ErrInvalidChunk)
	}
	if bpp < 1 {
		return fmt.Errorf("%w: invalid bytes per pixel %d", ErrInvalidChunk, bpp)
	}
	if len(src) < bpp {
		return fmt.Errorf("%w: row shorter than bytes per pixel", ErrInvalidChunk)
	}
	if prev != nil && len(prev) != len(src) {
		return fmt.Errorf("%w: previous row length mismatch", ErrInvalidChunk)
	}

	switch filter {
	case 0: // None
		copy(dst, src)

	case 1: // Sub
		copy(dst[:bpp], src[:bpp])
		for i := bpp; i < len(src); i++ {
			dst[i] = src[i] + dst[i-bpp]
		}

	case 2: // Up
		if prev == nil {
			copy(dst, src)
		} else {
			for i := range src {
				dst[i] = src[i] + prev[i]
			}
		}

	case 3: // Average
		if prev == nil {
			copy(dst[:bpp], src[:bpp])
			for i := bpp; i < len(src); i++ {
				dst[i] = src[i] + uint8(int(dst[i-bpp])/2)
			}
		} else {
			for i := 0; i < bpp && i < len(src); i++ {
				dst[i] = src[i] + uint8(int(prev[i])/2)
			}
			for i := bpp; i < len(src); i++ {
				dst[i] = src[i] + uint8((int(dst[i-bpp])+int(prev[i]))/2)
			}
		}

	case 4: // Paeth
		if prev == nil {
			copy(dst[:bpp], src[:bpp])
			for i := bpp; i < len(src); i++ {
				dst[i] = src[i] + paethPredictor(dst[i-bpp], 0, 0)
			}
		} else {
			for i := 0; i < bpp && i < len(src); i++ {
				dst[i] = src[i] + paethPredictor(0, prev[i], 0)
			}
			for i := bpp; i < len(src); i++ {
				dst[i] = src[i] + paethPredictor(dst[i-bpp], prev[i], prev[i-bpp])
			}
		}

	default:
		return fmt.Errorf("%w: filter type %d", ErrInvalidFilter, filter)
	}
	return nil
}

// sumAbsDiff treats each byte as a signed (two's complement) value.
func sumAbsDiff(b []byte) int {
	s := 0
	for _, v := range b {
		sv := int(int8(v))
		if sv < 0 {
			s -= sv
		} else {
			s += sv
		}
	}
	return s
}

// chooseFilter applies all five PNG filters and returns the one with the
// smallest sum of absolute signed bytes. scratch is caller-provided reuse.
func chooseFilter(row, prev []byte, bpp int, scratch []byte) uint8 {
	best := uint8(0)
	bestSum := int(^uint(0) >> 1)

	dst := scratch
	if len(dst) < len(row)+1 {
		dst = make([]byte, len(row)+1)
	}
	dst = dst[:len(row)+1]
	for f := range uint8(5) {
		filterRow(dst, row, prev, f, bpp)
		s := sumAbsDiff(dst[1:])
		if s < bestSum {
			bestSum = s
			best = f
		}
	}
	return best
}

// encodeFiltered returns height rows of (filter byte + filtered scanline).
func encodeFiltered(pix []byte, height, stride, bpp int) []byte {
	out := make([]byte, height*(stride+1))
	scratch := make([]byte, stride+1)
	var prev []byte
	for y := range height {
		row := pix[y*stride : (y+1)*stride]
		dst := out[y*(stride+1) : (y+1)*(stride+1)]
		f := chooseFilter(row, prev, bpp, scratch)
		filterRow(dst, row, prev, f, bpp)
		prev = row
	}
	return out
}

func decodeFiltered(filtered []byte, height, stride, bpp int) ([]byte, error) {
	if height <= 0 || stride <= 0 {
		return nil, fmt.Errorf("%w: invalid frame dimensions", ErrInvalidChunk)
	}
	rowBytes := uint64(stride) + 1
	if uint64(height)*rowBytes != uint64(len(filtered)) {
		return nil, fmt.Errorf("%w: filtered data length mismatch", ErrInvalidChunk)
	}
	if uint64(height)*uint64(stride) > uint64(int(^uint(0)>>1)) {
		return nil, fmt.Errorf("%w: frame data too large", ErrImageTooLarge)
	}

	pix := make([]byte, height*stride)
	var prev []byte
	for y := range height {
		filtRow := filtered[y*(stride+1) : (y+1)*(stride+1)]
		row := pix[y*stride : (y+1)*stride]
		if err := revertFilter(row, filtRow, prev, bpp); err != nil {
			return nil, fmt.Errorf("apng: row %d: %w", y, err)
		}
		prev = row
	}
	return pix, nil
}
