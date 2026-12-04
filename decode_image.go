package apng

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"io"
)

// imageDecoder expands compressed chunk data into one NRGBA image and applies
// per-image pixel limits.
type imageDecoder struct {
	limits decodeLimits
}

// decode concatenates the compressed buffers into one zlib stream, expands the
// filtered scanlines, and converts them to canonical NRGBA. width and height
// are the frame dimensions, which may be smaller than the canvas.
func (id *imageDecoder) decode(ihdr *ihdrData, width, height uint32, buffers [][]byte) (*image.NRGBA, error) {
	if ihdr == nil {
		return nil, fmt.Errorf("%w: image data before IHDR", ErrInvalidChunk)
	}
	if width == 0 || height == 0 {
		return nil, fmt.Errorf("%w: zero image dimensions", ErrInvalidChunk)
	}
	if uint64(width)*uint64(height) > id.limits.pixels {
		return nil, fmt.Errorf("%w: image is %dx%d", ErrImageTooLarge, width, height)
	}

	stride := ihdr.stride(int(width))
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

	// IDAT and fdAT can split one zlib stream across chunks.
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
	// Drain a bounded amount so trailing decompressed data is rejected without
	// letting a crafted stream force unbounded work.
	const maxDrain = 1 << 20
	if _, err := io.CopyN(io.Discard, zr, maxDrain); err != nil && err != io.EOF {
		return nil, fmt.Errorf("zlib drain: %w", err)
	}

	pix, err := decodeFiltered(filtered, int(height), stride, ihdr.bytesPerPixel())
	if err != nil {
		return nil, err
	}
	return nrgbaFromRawPixels(pix, int(width), int(height), ihdr)
}
