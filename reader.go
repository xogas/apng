package apng

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
)

type decodeState byte

const (
	stateHaveIHDR decodeState = iota
	stateDefaultImage
	stateInFrame
)

type decoder struct {
	r    io.Reader
	apng *APNG
	ihdr *ihdrData

	state       decodeState
	idatBuffs   [][]byte
	curRawFrame *rawFrame
}

type ihdrData struct {
	width, height       uint32
	bitDepth, colorType uint8
	palette             color.Palette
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
		return 1
	}
}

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
		return width
	}
}

func newDecoder(r io.Reader) (*decoder, error) {
	sig := make([]byte, 8)
	if _, err := io.ReadFull(r, sig); err != nil {
		return nil, fmt.Errorf("apng: read PNG signature: %w", err)
	}
	if !bytes.Equal(sig, pngHeader) {
		return nil, ErrInvalidSignature
	}
	return &decoder{r: r}, nil
}

func (d *decoder) decode() (*APNG, error) {
loop:
	for {
		typ, data, err := readChunk(d.r)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("apng: read chunk: %w", err)
		}

		switch typ {
		case chunkIHDR:
			if err := d.parseIHDR(data); err != nil {
				return nil, fmt.Errorf("apng: parse IHDR: %w", err)
			}
		case chunkPLTE:
			if err := d.parsePLTE(data); err != nil {
				return nil, fmt.Errorf("apng: parse PLTE: %w", err)
			}
		case chunkTRNS:
			if err := d.parseTRNS(data); err != nil {
				return nil, fmt.Errorf("apng: parse tRNS: %w", err)
			}
		case chunkACTL:
			if err := d.parseACTL(data); err != nil {
				return nil, fmt.Errorf("apng: parse acTL: %w", err)
			}
		case chunkFCTL:
			if err := d.parseFCTL(data); err != nil {
				return nil, fmt.Errorf("apng: parse fcTL: %w", err)
			}
		case chunkIDAT:
			if err := d.parseIDAT(data); err != nil {
				return nil, fmt.Errorf("apng: parse IDAT: %w", err)
			}
		case chunkFDAT:
			if err := d.parseFDAT(data); err != nil {
				return nil, fmt.Errorf("apng: parse fdAT: %w", err)
			}
		case chunkIEND:
			if err := d.parseIEND(); err != nil {
				return nil, fmt.Errorf("apng: parse IEND: %w", err)
			}
			break loop
		default:
		}
	}

	if d.apng == nil {
		return nil, ErrNotAPNG
	}
	return d.apng, nil
}

func (d *decoder) parseIHDR(data []byte) error {
	if len(data) != 13 {
		return fmt.Errorf("%w: IHDR length must be 13, got %d", ErrInvalidChunk, len(data))
	}
	if d.ihdr != nil {
		return fmt.Errorf("%w: multiple IHDR chunks found", ErrInvalidChunk)
	}
	compress := data[10]
	filter := data[11]
	interlace := data[12]
	if compress != 0 || filter != 0 {
		return fmt.Errorf("%w: unsupported compression/filter method", ErrInvalidChunk)
	}
	if interlace != 0 {
		return fmt.Errorf("%w: interlaced PNG is not a valid APNG", ErrInvalidChunk)
	}

	d.ihdr = &ihdrData{
		width:     binary.BigEndian.Uint32(data[0:4]),
		height:    binary.BigEndian.Uint32(data[4:8]),
		bitDepth:  data[8],
		colorType: data[9],
	}
	d.state = stateHaveIHDR
	return nil
}

func (d *decoder) parsePLTE(data []byte) error {
	if d.ihdr == nil {
		return fmt.Errorf("%w: PLTE before IHDR", ErrInvalidChunk)
	}
	if len(data)%3 != 0 {
		return fmt.Errorf("%w: PLTE length must be a multiple of 3, got %d", ErrInvalidChunk, len(data))
	}
	n := len(data) / 3
	d.ihdr.palette = make(color.Palette, n)
	for i := range n {
		d.ihdr.palette[i] = color.RGBA{
			R: data[i*3],
			G: data[i*3+1],
			B: data[i*3+2],
			A: 0xFF,
		}
	}
	return nil
}

func (d *decoder) parseTRNS(data []byte) error {
	if d.ihdr == nil {
		return fmt.Errorf("%w: tRNS before IHDR", ErrInvalidChunk)
	}
	ih := d.ihdr
	switch ih.colorType {
	case 0: // Grayscale
		if len(data) < 2 {
			return fmt.Errorf("%w: tRNS too short for grayscale", ErrInvalidChunk)
		}
		ih.trnsGray = binary.BigEndian.Uint16(data[0:2])
		// Normalize: the PNG spec puts sub-16-bit tRNS values in the
		// least-significant bits. Left-shift so that the downstream >>8
		// extraction works uniformly across all bit depths.
		if ih.bitDepth < 16 {
			ih.trnsGray <<= 8
		}
	case 2: // RGB
		if len(data) < 6 {
			return fmt.Errorf("%w: tRNS too short for RGB", ErrInvalidChunk)
		}
		ih.trnsR = binary.BigEndian.Uint16(data[0:2])
		ih.trnsG = binary.BigEndian.Uint16(data[2:4])
		ih.trnsB = binary.BigEndian.Uint16(data[4:6])
		if ih.bitDepth < 16 {
			ih.trnsR <<= 8
			ih.trnsG <<= 8
			ih.trnsB <<= 8
		}
	case 3: // Indexed --- apply alpha values directly to the palette.
		for i := range data {
			if i < len(ih.palette) {
				if c, ok := ih.palette[i].(color.RGBA); ok {
					c.A = data[i]
					ih.palette[i] = c
				}
			}
		}
	}
	ih.hasTRNS = true
	return nil
}

func (d *decoder) parseACTL(data []byte) error {
	if len(data) != 8 {
		return fmt.Errorf("%w: acTL length must be 8, got %d", ErrInvalidChunk, len(data))
	}
	if d.apng != nil {
		return fmt.Errorf("%w: multiple acTL chunks found", ErrInvalidChunk)
	}
	numFrames := binary.BigEndian.Uint32(data[0:4])
	numPlays := binary.BigEndian.Uint32(data[4:8])
	d.apng = &APNG{
		Frames:    make([]Frame, 0, numFrames),
		LoopCount: numPlays,
	}

	if d.ihdr != nil {
		d.apng.Width = d.ihdr.width
		d.apng.Height = d.ihdr.height
	}
	return nil
}

func (d *decoder) parseFCTL(data []byte) error {
	if len(data) != 26 {
		return fmt.Errorf("%w: fcTL length must be 26, got %d", ErrInvalidChunk, len(data))
	}
	if err := d.commitFrame(); err != nil {
		return err
	}
	d.curRawFrame = &rawFrame{
		seqNum:   binary.BigEndian.Uint32(data[0:4]),
		width:    binary.BigEndian.Uint32(data[4:8]),
		height:   binary.BigEndian.Uint32(data[8:12]),
		xOffset:  binary.BigEndian.Uint32(data[12:16]),
		yOffset:  binary.BigEndian.Uint32(data[16:20]),
		delayNum: binary.BigEndian.Uint16(data[20:22]),
		delayDen: binary.BigEndian.Uint16(data[22:24]),
		dispOp:   data[24],
		blendOp:  data[25],
	}
	d.state = stateInFrame
	return nil
}

func (d *decoder) parseIDAT(data []byte) error {
	switch d.state {
	case stateHaveIHDR:
		d.state = stateDefaultImage
		fallthrough
	case stateDefaultImage, stateInFrame:
		d.idatBuffs = append(d.idatBuffs, data)
	}
	return nil
}

func (d *decoder) parseFDAT(data []byte) error {
	if d.state != stateInFrame {
		return nil
	}
	if len(data) < 4 {
		return fmt.Errorf("%w: fdAT length must be at least 4, got %d", ErrInvalidChunk, len(data))
	}
	d.idatBuffs = append(d.idatBuffs, data[4:])
	return nil
}

func (d *decoder) parseIEND() error {
	return d.commitFrame()
}

func (d *decoder) commitFrame() error {
	if len(d.idatBuffs) == 0 {
		d.curRawFrame = nil
		return nil
	}

	img, err := d.decodeImageFromIDAT()
	if err != nil {
		return fmt.Errorf("apng: decode frame image: %w", err)
	}

	if d.curRawFrame == nil {
		if d.apng != nil {
			d.apng.Background = img
		}
	} else {
		rf := d.curRawFrame
		if d.apng != nil {
			d.apng.Frames = append(d.apng.Frames, Frame{
				Image:     img,
				XOffset:   int(rf.xOffset),
				YOffset:   int(rf.yOffset),
				DelayNum:  rf.delayNum,
				DelayDen:  rf.delayDen,
				DisposeOp: DisposeOp(rf.dispOp),
				BlendOp:   BlendOp(rf.blendOp),
			})
		}
	}

	d.curRawFrame = nil
	d.idatBuffs = nil
	return nil
}

func (d *decoder) decodeImageFromIDAT() (image.Image, error) {
	if d.ihdr == nil {
		return nil, fmt.Errorf("%w: image data before IHDR", ErrInvalidChunk)
	}

	var merged []byte
	for _, b := range d.idatBuffs {
		merged = append(merged, b...)
	}

	width := int(d.ihdr.width)
	height := int(d.ihdr.height)
	if d.curRawFrame != nil {
		width = int(d.curRawFrame.width)
		height = int(d.curRawFrame.height)
	}

	if width == 0 || height == 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1)), nil
	}

	r, err := zlib.NewReader(bytes.NewReader(merged))
	if err != nil {
		return nil, fmt.Errorf("zlib init: %w", err)
	}
	defer r.Close() //nolint: errcheck

	stride := d.ihdr.stride(width)
	filtered := make([]byte, height*(stride+1))
	if _, err := io.ReadFull(r, filtered); err != nil {
		return nil, fmt.Errorf("zlib read: %w", err)
	}
	// Drain the trailing Adler-32 checksum (4 bytes). Cap at a small limit
	// to guard against decompression bombs that inflate after the frame data.
	const maxDrain = 1 << 20 // 1 MiB
	if _, err := io.CopyN(io.Discard, r, maxDrain); err != nil && err != io.EOF {
		return nil, fmt.Errorf("zlib drain: %w", err)
	}

	pix := decodeFiltered(filtered, height, stride, d.ihdr.bytesPerPixel())
	return rgbaFromRawPixels(pix, width, height, d.ihdr)
}
