package apng

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
)

type dataKind uint8

const (
	dataNone dataKind = iota
	dataIDAT
	dataFDAT
)

type decoder struct {
	r    io.Reader
	ihdr *ihdrData
	apng *APNG

	limits decodeLimits

	seenIHDR bool
	seenACTL bool
	seenPLTE bool
	seenTRNS bool
	seenIDAT bool

	numFrames   uint32
	frameCount  uint32
	totalPixels uint64
	nextSeq     uint32

	defaultData    [][]byte
	defaultDataLen int
	frameData      [][]byte
	frameDataLen   int

	curRawFrame   *rawFrame
	frameUsesIDAT bool
	curDataKind   dataKind
}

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

func newDecoder(r io.Reader, opts DecodeOptions) (*decoder, error) {
	sig := make([]byte, 8)
	if _, err := io.ReadFull(r, sig); err != nil {
		return nil, fmt.Errorf("apng: read PNG signature: %w", err)
	}
	if !bytes.Equal(sig, pngHeader) {
		return nil, ErrInvalidSignature
	}
	return &decoder{r: bufio.NewReader(r), limits: opts.limits()}, nil
}

func (d *decoder) decode() (*APNG, error) {
	first := true
	for {
		typ, data, err := readChunk(d.r)
		if err == io.EOF {
			return nil, fmt.Errorf("apng: missing IEND: %w", io.ErrUnexpectedEOF)
		}
		if err != nil {
			return nil, fmt.Errorf("apng: read chunk: %w", err)
		}
		if first && typ != chunkIHDR {
			return nil, fmt.Errorf("%w: first chunk is %q, want IHDR", ErrInvalidChunk, typ)
		}
		first = false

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
			if err := d.parseIEND(data); err != nil {
				return nil, fmt.Errorf("apng: parse IEND: %w", err)
			}
			if d.apng == nil {
				return nil, ErrNotAPNG
			}
			return d.apng, nil
		default:
			if isCriticalChunk(typ) {
				return nil, fmt.Errorf("%w: unknown critical chunk %q", ErrInvalidChunk, typ)
			}
		}
	}
}

func isCriticalChunk(typ string) bool {
	return len(typ) == 4 && typ[0] >= 'A' && typ[0] <= 'Z'
}

func (d *decoder) parseIHDR(data []byte) error {
	if d.seenIHDR {
		return fmt.Errorf("%w: multiple IHDR chunks found", ErrInvalidChunk)
	}
	if len(data) != 13 {
		return fmt.Errorf("%w: IHDR length must be 13, got %d", ErrInvalidChunk, len(data))
	}
	if data[10] != 0 || data[11] != 0 {
		return fmt.Errorf("%w: unsupported compression/filter method", ErrInvalidChunk)
	}
	if data[12] != 0 {
		return fmt.Errorf("%w: interlaced PNG is not a valid APNG", ErrInvalidChunk)
	}

	width := binary.BigEndian.Uint32(data[0:4])
	height := binary.BigEndian.Uint32(data[4:8])
	colorType := data[9]
	bitDepth := data[8]
	if width == 0 || height == 0 {
		return fmt.Errorf("%w: zero image dimensions", ErrInvalidChunk)
	}
	if width > d.limits.dimension || height > d.limits.dimension {
		return fmt.Errorf("%w: image is %dx%d", ErrImageTooLarge, width, height)
	}
	if uint64(width)*uint64(height) > d.limits.pixels {
		return fmt.Errorf("%w: image is %dx%d", ErrImageTooLarge, width, height)
	}
	if !validBitDepth(colorType, bitDepth) {
		return fmt.Errorf("%w: invalid color type %d / bit depth %d", ErrInvalidChunk, colorType, bitDepth)
	}

	d.ihdr = &ihdrData{
		width:     width,
		height:    height,
		bitDepth:  bitDepth,
		colorType: colorType,
	}
	d.seenIHDR = true
	return nil
}

func validBitDepth(colorType, bitDepth uint8) bool {
	switch colorType {
	case 0:
		return bitDepth == 1 || bitDepth == 2 || bitDepth == 4 || bitDepth == 8 || bitDepth == 16
	case 2, 4, 6:
		return bitDepth == 8 || bitDepth == 16
	case 3:
		return bitDepth == 1 || bitDepth == 2 || bitDepth == 4 || bitDepth == 8
	default:
		return false
	}
}

func (d *decoder) parsePLTE(data []byte) error {
	if !d.seenIHDR {
		return fmt.Errorf("%w: PLTE before IHDR", ErrInvalidChunk)
	}
	if d.seenPLTE {
		return fmt.Errorf("%w: multiple PLTE chunks found", ErrInvalidChunk)
	}
	if d.seenIDAT {
		return fmt.Errorf("%w: PLTE after IDAT", ErrInvalidChunk)
	}
	switch d.ihdr.colorType {
	case 2, 3, 6:
	default:
		return fmt.Errorf("%w: PLTE is not allowed for color type %d", ErrInvalidChunk, d.ihdr.colorType)
	}
	if len(data) == 0 || len(data)%3 != 0 {
		return fmt.Errorf("%w: invalid PLTE length %d", ErrInvalidChunk, len(data))
	}
	n := len(data) / 3
	if n > 256 {
		return fmt.Errorf("%w: PLTE has %d entries, max 256", ErrInvalidChunk, n)
	}
	if d.ihdr.colorType == 3 && n > 1<<d.ihdr.bitDepth {
		return fmt.Errorf("%w: PLTE has %d entries for bit depth %d", ErrInvalidChunk, n, d.ihdr.bitDepth)
	}
	d.ihdr.palette = make([]color.NRGBA, n)
	for i := range n {
		d.ihdr.palette[i] = color.NRGBA{
			R: data[i*3],
			G: data[i*3+1],
			B: data[i*3+2],
			A: 0xFF,
		}
	}
	d.seenPLTE = true
	return nil
}

func (d *decoder) parseTRNS(data []byte) error {
	if !d.seenIHDR {
		return fmt.Errorf("%w: tRNS before IHDR", ErrInvalidChunk)
	}
	if d.seenTRNS {
		return fmt.Errorf("%w: multiple tRNS chunks found", ErrInvalidChunk)
	}
	if d.seenIDAT {
		return fmt.Errorf("%w: tRNS after IDAT", ErrInvalidChunk)
	}

	ih := d.ihdr
	switch ih.colorType {
	case 0:
		if len(data) != 2 {
			return fmt.Errorf("%w: invalid tRNS length %d for grayscale", ErrInvalidChunk, len(data))
		}
		ih.trnsGray = binary.BigEndian.Uint16(data)
		if ih.bitDepth < 16 {
			ih.trnsGray <<= 8
		}
	case 2:
		if len(data) != 6 {
			return fmt.Errorf("%w: invalid tRNS length %d for RGB", ErrInvalidChunk, len(data))
		}
		ih.trnsR = binary.BigEndian.Uint16(data[0:2])
		ih.trnsG = binary.BigEndian.Uint16(data[2:4])
		ih.trnsB = binary.BigEndian.Uint16(data[4:6])
		if ih.bitDepth < 16 {
			ih.trnsR <<= 8
			ih.trnsG <<= 8
			ih.trnsB <<= 8
		}
	case 3:
		if !d.seenPLTE {
			return fmt.Errorf("%w: tRNS before PLTE for indexed color", ErrInvalidChunk)
		}
		if len(data) == 0 {
			return fmt.Errorf("%w: empty tRNS for indexed color", ErrInvalidChunk)
		}
		if len(data) > len(ih.palette) {
			return fmt.Errorf("%w: tRNS has %d entries, palette has %d", ErrInvalidChunk, len(data), len(ih.palette))
		}
		for i := range data {
			ih.palette[i].A = data[i]
		}
	default:
		return fmt.Errorf("%w: tRNS is not allowed for color type %d", ErrInvalidChunk, ih.colorType)
	}
	ih.hasTRNS = true
	d.seenTRNS = true
	return nil
}

func (d *decoder) parseACTL(data []byte) error {
	if !d.seenIHDR {
		return fmt.Errorf("%w: acTL before IHDR", ErrInvalidChunk)
	}
	if d.seenACTL {
		return fmt.Errorf("%w: multiple acTL chunks found", ErrInvalidChunk)
	}
	if d.seenIDAT {
		return fmt.Errorf("%w: acTL after IDAT", ErrInvalidChunk)
	}
	if len(data) != 8 {
		return fmt.Errorf("%w: acTL length must be 8, got %d", ErrInvalidChunk, len(data))
	}
	numFrames := binary.BigEndian.Uint32(data[0:4])
	if numFrames == 0 {
		return fmt.Errorf("%w: acTL num_frames is zero", ErrInvalidChunk)
	}
	if numFrames > d.limits.frames {
		return fmt.Errorf("%w: %d frames", ErrTooManyFrames, numFrames)
	}
	capHint := frameCapHint
	if numFrames < frameCapHint {
		capHint = int(numFrames)
	}
	d.apng = &APNG{
		Width:     d.ihdr.width,
		Height:    d.ihdr.height,
		LoopCount: binary.BigEndian.Uint32(data[4:8]),
		Frames:    make([]Frame, 0, capHint),
	}
	d.numFrames = numFrames
	d.seenACTL = true
	return nil
}

func (d *decoder) parseFCTL(data []byte) error {
	if !d.seenACTL {
		return fmt.Errorf("%w: fcTL before acTL", ErrInvalidChunk)
	}
	if len(data) != 26 {
		return fmt.Errorf("%w: fcTL length must be 26, got %d", ErrInvalidChunk, len(data))
	}
	if err := d.expectSequence(binary.BigEndian.Uint32(data[0:4])); err != nil {
		return err
	}
	if err := d.commitCurrentFrame(); err != nil {
		return err
	}
	if d.frameCount >= d.numFrames {
		return fmt.Errorf("%w: fcTL exceeds acTL num_frames", ErrTooManyFrames)
	}

	if d.frameCount == 0 && d.seenIDAT {
		if err := d.commitDefaultImage(); err != nil {
			return err
		}
	}

	rf := &rawFrame{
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
	if err := d.validateFrame(rf); err != nil {
		return err
	}

	d.curRawFrame = rf
	d.frameUsesIDAT = d.frameCount == 0 && !d.seenIDAT
	d.frameData = nil
	d.frameDataLen = 0
	d.curDataKind = dataNone
	return nil
}

func (d *decoder) validateFrame(rf *rawFrame) error {
	if rf.width == 0 || rf.height == 0 {
		return fmt.Errorf("%w: zero frame dimensions", ErrInvalidChunk)
	}
	if rf.dispOp > uint8(DisposeOpPrevious) {
		return fmt.Errorf("%w: dispose_op %d", ErrInvalidChunk, rf.dispOp)
	}
	if rf.blendOp > uint8(BlendOpOver) {
		return fmt.Errorf("%w: blend_op %d", ErrInvalidChunk, rf.blendOp)
	}
	if uint64(rf.xOffset)+uint64(rf.width) > uint64(d.ihdr.width) ||
		uint64(rf.yOffset)+uint64(rf.height) > uint64(d.ihdr.height) {
		return fmt.Errorf("%w: frame %dx%d at (%d,%d) exceeds canvas %dx%d",
			ErrFrameOutsideCanvas, rf.width, rf.height, rf.xOffset, rf.yOffset, d.ihdr.width, d.ihdr.height)
	}
	pixels := uint64(rf.width) * uint64(rf.height)
	if pixels > d.limits.pixels {
		return fmt.Errorf("%w: frame is %dx%d", ErrImageTooLarge, rf.width, rf.height)
	}
	if d.totalPixels+pixels > d.limits.totalPixels {
		return fmt.Errorf("%w: total decoded pixels exceed limit", ErrImageTooLarge)
	}
	return nil
}

func (d *decoder) parseIDAT(data []byte) error {
	if !d.seenIHDR {
		return fmt.Errorf("%w: IDAT before IHDR", ErrInvalidChunk)
	}
	if d.ihdr.colorType == 3 && !d.seenPLTE {
		return fmt.Errorf("%w: indexed image requires PLTE before IDAT", ErrInvalidChunk)
	}

	if d.curRawFrame == nil {
		if d.apng != nil && d.frameCount > 0 {
			return fmt.Errorf("%w: IDAT after animation frames", ErrInvalidChunk)
		}
		if err := d.appendData(&d.defaultData, &d.defaultDataLen, data); err != nil {
			return err
		}
		d.seenIDAT = true
		return nil
	}

	if d.frameCount != 0 || !d.frameUsesIDAT {
		return fmt.Errorf("%w: IDAT is only valid for the first frame", ErrInvalidChunk)
	}
	if d.curDataKind == dataFDAT {
		return fmt.Errorf("%w: frame mixes IDAT and fdAT", ErrInvalidChunk)
	}
	if err := d.appendData(&d.frameData, &d.frameDataLen, data); err != nil {
		return err
	}
	d.curDataKind = dataIDAT
	d.seenIDAT = true
	return nil
}

func (d *decoder) parseFDAT(data []byte) error {
	if !d.seenACTL {
		return fmt.Errorf("%w: fdAT before acTL", ErrInvalidChunk)
	}
	if d.ihdr.colorType == 3 && !d.seenPLTE {
		return fmt.Errorf("%w: indexed image requires PLTE before fdAT", ErrInvalidChunk)
	}
	if d.curRawFrame == nil {
		return fmt.Errorf("%w: fdAT outside a frame", ErrInvalidChunk)
	}
	if len(data) < 4 {
		return fmt.Errorf("%w: fdAT length must be at least 4, got %d", ErrInvalidChunk, len(data))
	}
	if d.curDataKind == dataIDAT {
		return fmt.Errorf("%w: frame mixes IDAT and fdAT", ErrInvalidChunk)
	}
	if d.frameCount == 0 && d.frameUsesIDAT {
		return fmt.Errorf("%w: first frame must use IDAT", ErrInvalidChunk)
	}
	if err := d.expectSequence(binary.BigEndian.Uint32(data[0:4])); err != nil {
		return err
	}
	if err := d.appendData(&d.frameData, &d.frameDataLen, data[4:]); err != nil {
		return err
	}
	d.curDataKind = dataFDAT
	return nil
}

func (d *decoder) appendData(buffers *[][]byte, total *int, data []byte) error {
	limit := d.frameDataLimit()
	if limit == 0 || uint64(*total)+uint64(len(data)) > limit {
		return fmt.Errorf("%w: frame data exceeds limit %d", ErrImageTooLarge, limit)
	}
	*buffers = append(*buffers, data)
	*total += len(data)
	return nil
}

func (d *decoder) frameDataLimit() uint64 {
	width, height := d.ihdr.width, d.ihdr.height
	if d.curRawFrame != nil {
		width, height = d.curRawFrame.width, d.curRawFrame.height
	}
	stride := d.ihdr.stride(int(width))
	if stride <= 0 {
		return 0
	}
	raw := uint64(height) * (uint64(stride) + 1)
	// Deflate can expand incompressible input slightly. Leave generous slack
	// for zlib framing and pathological but valid streams.
	limit := raw + raw/8 + (1 << 20)
	if limit > d.limits.frameData {
		limit = d.limits.frameData
	}
	return limit
}

func (d *decoder) expectSequence(seq uint32) error {
	if seq != d.nextSeq {
		return fmt.Errorf("%w: sequence number %d, want %d", ErrInvalidChunk, seq, d.nextSeq)
	}
	d.nextSeq++
	return nil
}

func (d *decoder) commitDefaultImage() error {
	if len(d.defaultData) == 0 {
		return fmt.Errorf("%w: default image has no IDAT data", ErrInvalidChunk)
	}
	pixels := uint64(d.ihdr.width) * uint64(d.ihdr.height)
	if d.totalPixels+pixels > d.limits.totalPixels {
		return fmt.Errorf("%w: total decoded pixels exceed limit", ErrImageTooLarge)
	}
	img, err := d.decodeImageData(d.ihdr.width, d.ihdr.height, d.defaultData)
	if err != nil {
		return fmt.Errorf("apng: decode default image: %w", err)
	}
	d.apng.Background = img
	d.totalPixels += pixels
	d.defaultData = nil
	d.defaultDataLen = 0
	return nil
}

func (d *decoder) commitCurrentFrame() error {
	if d.curRawFrame == nil {
		return nil
	}
	if len(d.frameData) == 0 {
		return fmt.Errorf("%w: frame has no image data", ErrInvalidChunk)
	}
	if d.frameCount >= d.numFrames {
		return fmt.Errorf("%w: more fcTL chunks than acTL num_frames", ErrTooManyFrames)
	}
	img, err := d.decodeImageData(d.curRawFrame.width, d.curRawFrame.height, d.frameData)
	if err != nil {
		return fmt.Errorf("apng: decode frame image: %w", err)
	}
	rf := d.curRawFrame
	d.apng.Frames = append(d.apng.Frames, Frame{
		Image:     img,
		XOffset:   int(rf.xOffset),
		YOffset:   int(rf.yOffset),
		DelayNum:  rf.delayNum,
		DelayDen:  rf.delayDen,
		DisposeOp: DisposeOp(rf.dispOp),
		BlendOp:   BlendOp(rf.blendOp),
	})
	d.frameCount++
	d.totalPixels += uint64(rf.width) * uint64(rf.height)
	d.curRawFrame = nil
	d.frameData = nil
	d.frameDataLen = 0
	d.curDataKind = dataNone
	return nil
}

func (d *decoder) parseIEND(data []byte) error {
	if len(data) != 0 {
		return fmt.Errorf("%w: IEND length must be 0, got %d", ErrInvalidChunk, len(data))
	}
	if d.apng == nil {
		return nil
	}
	if err := d.commitCurrentFrame(); err != nil {
		return err
	}
	if len(d.defaultData) > 0 {
		if err := d.commitDefaultImage(); err != nil {
			return err
		}
	}
	if d.frameCount != d.numFrames {
		return fmt.Errorf("%w: acTL advertises %d frames, decoded %d", ErrInvalidChunk, d.numFrames, d.frameCount)
	}
	if d.frameCount == 0 {
		return fmt.Errorf("%w: APNG has no frames", ErrInvalidChunk)
	}
	return nil
}

func (d *decoder) decodeImageData(width, height uint32, buffers [][]byte) (*image.NRGBA, error) {
	if d.ihdr == nil {
		return nil, fmt.Errorf("%w: image data before IHDR", ErrInvalidChunk)
	}
	if width == 0 || height == 0 {
		return nil, fmt.Errorf("%w: zero image dimensions", ErrInvalidChunk)
	}
	if uint64(width)*uint64(height) > d.limits.pixels {
		return nil, fmt.Errorf("%w: image is %dx%d", ErrImageTooLarge, width, height)
	}

	stride := d.ihdr.stride(int(width))
	if stride <= 0 {
		return nil, fmt.Errorf("%w: invalid row stride", ErrInvalidChunk)
	}
	rowBytes := uint64(stride) + 1
	total := uint64(height) * rowBytes
	if total > uint64(int(^uint(0)>>1)) {
		return nil, fmt.Errorf("%w: filtered image too large", ErrImageTooLarge)
	}
	if uint64(height)*uint64(stride) > uint64(int(^uint(0)>>1)) {
		return nil, fmt.Errorf("%w: image too large", ErrImageTooLarge)
	}

	readers := make([]io.Reader, len(buffers))
	for i, b := range buffers {
		readers[i] = bytes.NewReader(b)
	}
	zr, err := zlib.NewReader(io.MultiReader(readers...))
	if err != nil {
		return nil, fmt.Errorf("zlib init: %w", err)
	}
	defer zr.Close() //nolint: errcheck

	filtered := make([]byte, int(total))
	if _, err := io.ReadFull(zr, filtered); err != nil {
		return nil, fmt.Errorf("zlib read: %w", err)
	}
	const maxDrain = 1 << 20
	if _, err := io.CopyN(io.Discard, zr, maxDrain); err != nil && err != io.EOF {
		return nil, fmt.Errorf("zlib drain: %w", err)
	}

	pix, err := decodeFiltered(filtered, int(height), stride, d.ihdr.bytesPerPixel())
	if err != nil {
		return nil, err
	}
	return nrgbaFromRawPixels(pix, int(width), int(height), d.ihdr)
}
