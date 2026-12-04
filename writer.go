package apng

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"io"
)

type encoder struct {
	w    io.Writer
	apng *APNG
}

type framePlan struct {
	frame            Frame
	zlibPayload      []byte
	width, height    uint32
	xOffset, yOffset uint32
	nextPrevCanvas   *image.NRGBA
}

func newEncoder(apng *APNG, w io.Writer) (*encoder, error) {
	if _, err := w.Write(pngHeader); err != nil {
		return nil, fmt.Errorf("apng: write PNG signature: %w", err)
	}
	return &encoder{apng: apng, w: w}, nil
}

func (e *encoder) encode() error {
	if len(e.apng.Frames) == 0 {
		return ErrNoFrames
	}
	for i, f := range e.apng.Frames {
		if f.Image == nil {
			return fmt.Errorf("apng: frame %d: %w", i, ErrNilImage)
		}
		if f.XOffset < 0 || f.YOffset < 0 {
			return fmt.Errorf("apng: frame %d: %w (%d, %d)", i, ErrNegativeOffset, f.XOffset, f.YOffset)
		}
	}

	canvasW, canvasH := int(e.apng.Width), int(e.apng.Height)
	if canvasW == 0 || canvasH == 0 {
		for _, f := range e.apng.Frames {
			if f.Image == nil {
				continue
			}
			if r := f.XOffset + f.Image.Bounds().Dx(); r > canvasW {
				canvasW = r
			}
			if b := f.YOffset + f.Image.Bounds().Dy(); b > canvasH {
				canvasH = b
			}
		}
		if e.apng.Background != nil {
			if w := e.apng.Background.Bounds().Dx(); w > canvasW {
				canvasW = w
			}
			if h := e.apng.Background.Bounds().Dy(); h > canvasH {
				canvasH = h
			}
		}
	}
	e.apng.Width, e.apng.Height = uint32(canvasW), uint32(canvasH)
	if canvasW == 0 || canvasH == 0 {
		return ErrZeroCanvas
	}
	if e.apng.Background != nil {
		b := e.apng.Background.Bounds()
		if b.Dx() != canvasW || b.Dy() != canvasH {
			return fmt.Errorf("%w: background is %dx%d, canvas is %dx%d",
				ErrBackgroundSize, b.Dx(), b.Dy(), canvasW, canvasH)
		}
	}

	if err := e.writeHeaderChunks(canvasW, canvasH, uint32(len(e.apng.Frames))); err != nil {
		return fmt.Errorf("apng: write header chunks: %w", err)
	}

	if e.apng.Background != nil {
		payload, err := e.encodeImageToZlib(e.apng.Background)
		if err != nil {
			return fmt.Errorf("apng: encode background image: %w", err)
		}
		if err := writeChunk(e.w, chunkIDAT, payload); err != nil {
			return fmt.Errorf("apng: write background IDAT: %w", err)
		}
	}

	var prevCanvas *image.NRGBA
	var seq uint32

	for i, frame := range e.apng.Frames {
		plan, err := e.planFrame(frame, prevCanvas, canvasW, canvasH)
		if err != nil {
			return fmt.Errorf("apng: plan frame %d: %w", i, err)
		}

		if err := e.writeFCTL(plan, seq); err != nil {
			return fmt.Errorf("apng: write fcTL for frame %d: %w", i, err)
		}
		seq++

		switch {
		case e.apng.Background != nil:
			// The default image is not part of the animation.
			if err := e.writeFDAT(plan.zlibPayload, seq); err != nil {
				return fmt.Errorf("apng: write frame payload for frame %d: %w", i, err)
			}
			seq++
		case i == 0:
			// Frame 0 uses IDAT — no sequence number.
			if err := e.writeIDAT(plan.zlibPayload); err != nil {
				return fmt.Errorf("apng: write frame payload for frame %d: %w", i, err)
			}
		default:
			// Subsequent frames use fdAT with the next sequence number.
			if err := e.writeFDAT(plan.zlibPayload, seq); err != nil {
				return fmt.Errorf("apng: write frame payload for frame %d: %w", i, err)
			}
			seq++
		}

		prevCanvas = plan.nextPrevCanvas
	}

	if err := writeChunk(e.w, chunkIEND, nil); err != nil {
		return fmt.Errorf("apng: write IEND: %w", err)
	}

	return nil
}

func (e *encoder) writeHeaderChunks(canvasW, canvasH int, frameCount uint32) error {
	ihdr := makeIHDR(canvasW, canvasH)
	if err := writeChunk(e.w, chunkIHDR, ihdr); err != nil {
		return fmt.Errorf("apng: write IHDR: %w", err)
	}

	acTL := make([]byte, 8)
	binary.BigEndian.PutUint32(acTL[0:4], frameCount)
	binary.BigEndian.PutUint32(acTL[4:8], e.apng.LoopCount)
	if err := writeChunk(e.w, chunkACTL, acTL); err != nil {
		return fmt.Errorf("apng: write acTL: %w", err)
	}
	return nil
}

func makeIHDR(width, height int) []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], uint32(width))
	binary.BigEndian.PutUint32(ihdr[4:8], uint32(height))
	ihdr[8] = 8 // RGBA8
	ihdr[9] = 6
	ihdr[10] = 0
	ihdr[11] = 0
	ihdr[12] = 0
	return ihdr
}

func (e *encoder) planFrame(frame Frame, prevCanvas *image.NRGBA, canvasW, canvasH int) (*framePlan, error) {
	currCanvas := compositeOnto(prevCanvas, canvasW, canvasH, frame)

	canvasRegion := diffRegion(prevCanvas, currCanvas)

	rgba := toNRGBA(frame.Image)

	localRegion := image.Rect(
		canvasRegion.Min.X-frame.XOffset,
		canvasRegion.Min.Y-frame.YOffset,
		canvasRegion.Max.X-frame.XOffset,
		canvasRegion.Max.Y-frame.YOffset,
	).Intersect(rgba.Bounds())

	if localRegion.Empty() {
		// APNG forbids zero-size frames.
		localRegion = image.Rect(0, 0, 1, 1)
	}

	subImage := cropNRGBA(rgba, localRegion)

	payload, err := e.encodeImageToZlib(subImage)
	if err != nil {
		return nil, fmt.Errorf("encodeImageToZlib: %w", err)
	}

	return &framePlan{
		frame:          frame,
		zlibPayload:    payload,
		width:          uint32(localRegion.Dx()),
		height:         uint32(localRegion.Dy()),
		xOffset:        uint32(frame.XOffset + localRegion.Min.X),
		yOffset:        uint32(frame.YOffset + localRegion.Min.Y),
		nextPrevCanvas: deriveNextPrevCanvas(frame, prevCanvas, currCanvas),
	}, nil
}

func (e *encoder) writeFCTL(plan *framePlan, seq uint32) error {
	payload := make([]byte, 26)
	binary.BigEndian.PutUint32(payload[0:4], seq)
	binary.BigEndian.PutUint32(payload[4:8], plan.width)
	binary.BigEndian.PutUint32(payload[8:12], plan.height)
	binary.BigEndian.PutUint32(payload[12:16], plan.xOffset)
	binary.BigEndian.PutUint32(payload[16:20], plan.yOffset)
	binary.BigEndian.PutUint16(payload[20:22], plan.frame.DelayNum)
	binary.BigEndian.PutUint16(payload[22:24], plan.frame.DelayDen)
	payload[24] = uint8(plan.frame.DisposeOp)
	payload[25] = uint8(plan.frame.BlendOp)

	if err := writeChunk(e.w, chunkFCTL, payload); err != nil {
		return fmt.Errorf("apng: write fcTL: %w", err)
	}
	return nil
}

func (e *encoder) writeIDAT(payload []byte) error {
	return writeChunk(e.w, chunkIDAT, payload)
}

func (e *encoder) writeFDAT(payload []byte, seq uint32) error {
	buf := make([]byte, 4+len(payload))
	binary.BigEndian.PutUint32(buf[0:4], seq)
	copy(buf[4:], payload)
	return writeChunk(e.w, chunkFDAT, buf)
}

func (e *encoder) encodeImageToZlib(img image.Image) ([]byte, error) {
	rgba := toNRGBA(img)
	bounds := rgba.Bounds()
	w, h := bounds.Dx(), bounds.Dy()

	if w == 0 || h == 0 {
		return nil, ErrZeroImage
	}

	const bpp = 4
	stride := rgba.Stride

	filtered := encodeFiltered(rgba.Pix, h, stride, bpp)

	// BestSpeed: diff-cropped frames don't benefit much from higher levels.
	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevel(&buf, flate.BestSpeed)
	if err != nil {
		return nil, fmt.Errorf("zlib init: %w", err)
	}
	if _, err := zw.Write(filtered); err != nil {
		return nil, fmt.Errorf("zlib write: %w", err)
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("zlib close: %w", err)
	}

	return buf.Bytes(), nil
}
