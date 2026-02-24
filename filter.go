package apng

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

func revertFilter(dst, filtered, prev []byte, bpp int) {
	filter := filtered[0]
	src := filtered[1:]
	if bpp < 1 {
		bpp = 1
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
	}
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

func chooseFilter(row, prev []byte, bpp int) uint8 {
	best := uint8(0)
	bestSum := int(^uint(0) >> 1)

	dst := make([]byte, len(row)+1)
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

func encodeFiltered(pix []byte, height, stride, bpp int) []byte {
	out := make([]byte, height*(stride+1))
	var prev []byte
	for y := range height {
		row := pix[y*stride : (y+1)*stride]
		dst := out[y*(stride+1) : (y+1)*(stride+1)]
		f := chooseFilter(row, prev, bpp)
		filterRow(dst, row, prev, f, bpp)
		prev = row
	}
	return out
}

func decodeFiltered(filtered []byte, height, stride, bpp int) []byte {
	pix := make([]byte, height*stride)
	var prev []byte
	for y := range height {
		filtRow := filtered[y*(stride+1) : (y+1)*(stride+1)]
		row := pix[y*stride : (y+1)*stride]
		revertFilter(row, filtRow, prev, bpp)
		prev = row
	}
	return pix
}
