package apng

import "fmt"

type dataKind uint8

const (
	dataNone dataKind = iota
	dataIDAT
	dataFDAT
)

// frameBuffers tracks the compressed chunk slices for the default image and the
// frame currently being assembled. The slices reference input buffers and are
// not copied.
type frameBuffers struct {
	defaultData    [][]byte
	defaultDataLen int
	frameData      [][]byte
	frameDataLen   int

	curRawFrame   *rawFrame
	frameUsesIDAT bool
	curDataKind   dataKind
}

// beginFrame starts a new fcTL. frameUsesIDAT is true only for the first frame
// when no default image preceded it.
func (b *frameBuffers) beginFrame(rf *rawFrame, firstFrame, seenIDAT bool) {
	b.curRawFrame = rf
	b.frameUsesIDAT = firstFrame && !seenIDAT
	b.frameData = nil
	b.frameDataLen = 0
	b.curDataKind = dataNone
}

func (b *frameBuffers) clearFrame() {
	b.curRawFrame = nil
	b.frameData = nil
	b.frameDataLen = 0
	b.curDataKind = dataNone
}

func (b *frameBuffers) clearDefault() {
	b.defaultData = nil
	b.defaultDataLen = 0
}

func (b *frameBuffers) appendDefault(ihdr *ihdrData, data []byte, maxData uint64) error {
	return b.append(&b.defaultData, &b.defaultDataLen, ihdr, data, maxData)
}

func (b *frameBuffers) appendFrame(ihdr *ihdrData, data []byte, maxData uint64) error {
	return b.append(&b.frameData, &b.frameDataLen, ihdr, data, maxData)
}

func (b *frameBuffers) append(buffers *[][]byte, total *int, ihdr *ihdrData, data []byte, maxData uint64) error {
	limit := b.dataLimit(ihdr, maxData)
	if limit == 0 || uint64(*total)+uint64(len(data)) > limit {
		return fmt.Errorf("%w: frame data exceeds limit %d", ErrImageTooLarge, limit)
	}
	*buffers = append(*buffers, data)
	*total += len(data)
	return nil
}

// dataLimit bounds compressed data for the active image. Deflate can expand
// incompressible input slightly, so allow modest slack before applying the
// configured hard cap.
func (b *frameBuffers) dataLimit(ihdr *ihdrData, maxData uint64) uint64 {
	width, height := ihdr.width, ihdr.height
	if b.curRawFrame != nil {
		width, height = b.curRawFrame.width, b.curRawFrame.height
	}
	stride := ihdr.stride(int(width))
	if stride <= 0 {
		return 0
	}
	raw := uint64(height) * (uint64(stride) + 1)
	limit := raw + raw/8 + (1 << 20)
	if limit > maxData {
		limit = maxData
	}
	return limit
}
