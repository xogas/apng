package apng

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	"io"
)

type encoder struct {
	apng              *APNG
	canvasW, canvasH  int
	background        *image.NRGBA
	backgroundPayload []byte
	plans             []framePlan
}

type framePlan struct {
	frame       Frame
	zlibPayload []byte
	blendRect   image.Rectangle
}

func newEncoder(apng *APNG) (*encoder, error) {
	if err := validateAPNG(apng); err != nil {
		return nil, err
	}
	e := &encoder{apng: apng}
	if apng.Background != nil {
		e.background = toNRGBA(apng.Background)
	}

	canvasW, canvasH, err := resolveCanvas(apng, e.background)
	if err != nil {
		return nil, err
	}
	e.canvasW, e.canvasH = canvasW, canvasH

	zw, err := newZlibWriter()
	if err != nil {
		return nil, err
	}
	if e.background != nil {
		payload, err := encodeImageToZlib(zw, e.background)
		if err != nil {
			return nil, fmt.Errorf("apng: encode background image: %w", err)
		}
		e.backgroundPayload = payload
	}

	e.plans, err = planFrames(zw, apng.Frames, canvasW, canvasH)
	if err != nil {
		return nil, err
	}
	return e, nil
}

func validateAPNG(apng *APNG) error {
	if apng == nil {
		return ErrNilAPNG
	}
	if apng.Width > maxDimension || apng.Height > maxDimension {
		return fmt.Errorf("%w: canvas is %dx%d", ErrImageTooLarge, apng.Width, apng.Height)
	}
	if len(apng.Frames) == 0 {
		return ErrNoFrames
	}
	for i, f := range apng.Frames {
		if f.Image == nil {
			return fmt.Errorf("apng: frame %d: %w", i, ErrNilImage)
		}
		if f.XOffset < 0 || f.YOffset < 0 {
			return fmt.Errorf("apng: frame %d: %w (%d, %d)", i, ErrNegativeOffset, f.XOffset, f.YOffset)
		}
		if f.DisposeOp > DisposeOpPrevious {
			return fmt.Errorf("apng: frame %d: %w (%d)", i, ErrInvalidDisposeOp, f.DisposeOp)
		}
		if f.BlendOp > BlendOpOver {
			return fmt.Errorf("apng: frame %d: %w (%d)", i, ErrInvalidBlendOp, f.BlendOp)
		}
		b := f.Bounds()
		if b.Dx() == 0 || b.Dy() == 0 {
			return fmt.Errorf("apng: frame %d: %w", i, ErrZeroImage)
		}
	}
	return nil
}

func resolveCanvas(apng *APNG, background *image.NRGBA) (int, int, error) {
	canvasW, canvasH := int(apng.Width), int(apng.Height)
	if apng.Width == 0 {
		canvasW = 0
		for _, f := range apng.Frames {
			if b := f.Bounds(); b.Max.X > canvasW {
				canvasW = b.Max.X
			}
		}
		if background != nil {
			if w := background.Bounds().Dx(); w > canvasW {
				canvasW = w
			}
		}
	}
	if apng.Height == 0 {
		canvasH = 0
		for _, f := range apng.Frames {
			if b := f.Bounds(); b.Max.Y > canvasH {
				canvasH = b.Max.Y
			}
		}
		if background != nil {
			if h := background.Bounds().Dy(); h > canvasH {
				canvasH = h
			}
		}
	}
	if canvasW <= 0 || canvasH <= 0 {
		return 0, 0, ErrZeroCanvas
	}
	if canvasW > maxDimension || canvasH > maxDimension {
		return 0, 0, fmt.Errorf("%w: canvas is %dx%d", ErrImageTooLarge, canvasW, canvasH)
	}
	if uint64(canvasW)*uint64(canvasH) > maxPixels {
		return 0, 0, fmt.Errorf("%w: canvas is %dx%d", ErrImageTooLarge, canvasW, canvasH)
	}
	if background != nil {
		b := background.Bounds()
		if b.Dx() != canvasW || b.Dy() != canvasH {
			return 0, 0, fmt.Errorf("%w: background is %dx%d, canvas is %dx%d",
				ErrBackgroundSize, b.Dx(), b.Dy(), canvasW, canvasH)
		}
	}

	for i, f := range apng.Frames {
		b := f.Bounds()
		if b.Max.X > canvasW || b.Max.Y > canvasH {
			return 0, 0, fmt.Errorf("apng: frame %d: %w: frame %v exceeds canvas %dx%d",
				i, ErrFrameOutsideCanvas, b, canvasW, canvasH)
		}
	}
	return canvasW, canvasH, nil
}

func newZlibWriter() (*zlib.Writer, error) {
	// One deflate writer is reused by the background and every frame;
	// encodeImageToZlib resets it to write each payload.
	zw, err := zlib.NewWriterLevel(io.Discard, flate.BestSpeed)
	if err != nil {
		return nil, fmt.Errorf("apng: initialize zlib writer: %w", err)
	}
	return zw, nil
}

func planFrames(zw *zlib.Writer, frames []Frame, canvasW, canvasH int) ([]framePlan, error) {
	plans := make([]framePlan, 0, len(frames))
	canvas := image.NewNRGBA(image.Rect(0, 0, canvasW, canvasH))
	for i, frame := range frames {
		plan, src, err := planFrame(zw, frame, canvas)
		if err != nil {
			return nil, fmt.Errorf("apng: plan frame %d: %w", i, err)
		}
		plans = append(plans, *plan)
		updateCanvas(canvas, frame, src)
	}
	return plans, nil
}

// Encode writes apng to w in APNG format.
//
// All frames must have a non-nil Image. Canvas dimensions are computed when
// Width or Height is zero. The optional Background is written as the default
// image and must match the canvas size. Encode does not modify apng.
func Encode(apng *APNG, w io.Writer) error {
	e, err := newEncoder(apng)
	if err != nil {
		return err
	}
	return e.write(w)
}

func (e *encoder) write(w io.Writer) error {
	if err := writePNGSignature(w); err != nil {
		return err
	}
	if err := e.writeHeaderChunks(w); err != nil {
		return fmt.Errorf("apng: write header chunks: %w", err)
	}

	hasDefaultImage := e.background != nil
	if hasDefaultImage {
		if err := writeIDAT(w, e.backgroundPayload); err != nil {
			return fmt.Errorf("apng: write background IDAT: %w", err)
		}
	}

	var seq uint32
	for i, plan := range e.plans {
		if err := writeFCTL(w, &plan, seq); err != nil {
			return fmt.Errorf("apng: write fcTL for frame %d: %w", i, err)
		}
		seq++

		switch {
		case hasDefaultImage:
			// The default image is not part of the animation, so every
			// animation frame, including frame 0, uses fdAT.
			next, err := writeFDAT(w, plan.zlibPayload, seq)
			if err != nil {
				return fmt.Errorf("apng: write frame payload for frame %d: %w", i, err)
			}
			seq = next
		case i == 0:
			// Frame 0 uses IDAT and has no sequence number.
			if err := writeIDAT(w, plan.zlibPayload); err != nil {
				return fmt.Errorf("apng: write frame payload for frame %d: %w", i, err)
			}
		default:
			next, err := writeFDAT(w, plan.zlibPayload, seq)
			if err != nil {
				return fmt.Errorf("apng: write frame payload for frame %d: %w", i, err)
			}
			seq = next
		}
	}

	if err := writeChunk(w, chunkIEND, nil); err != nil {
		return fmt.Errorf("apng: write IEND: %w", err)
	}
	return nil
}

func (e *encoder) writeHeaderChunks(w io.Writer) error {
	ihdr := makeIHDR(e.canvasW, e.canvasH)
	if err := writeChunk(w, chunkIHDR, ihdr); err != nil {
		return fmt.Errorf("apng: write IHDR: %w", err)
	}

	acTL := make([]byte, 8)
	binary.BigEndian.PutUint32(acTL[0:4], uint32(len(e.plans)))
	binary.BigEndian.PutUint32(acTL[4:8], e.apng.LoopCount)
	if err := writeChunk(w, chunkACTL, acTL); err != nil {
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
	return ihdr
}

func planFrame(zw *zlib.Writer, frame Frame, canvas *image.NRGBA) (*framePlan, *image.NRGBA, error) {
	src := toNRGBA(frame.Image)
	bounds := frame.Bounds()

	prevRegion := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(prevRegion, prevRegion.Bounds(), canvas, bounds.Min, draw.Src)
	currRegion := cloneNRGBA(prevRegion)
	switch frame.BlendOp {
	case BlendOpOver:
		draw.Draw(currRegion, currRegion.Bounds(), src, image.Point{}, draw.Over)
	default:
		draw.Draw(currRegion, currRegion.Bounds(), src, image.Point{}, draw.Src)
	}

	localRegion := diffRegion(prevRegion, currRegion)

	// DisposeOpBackground applies to the full fcTL rectangle. Cropping the
	// frame would clear only the changed sub-rectangle on decode, so keep the
	// full source rectangle for frames that use it.
	if frame.DisposeOp == DisposeOpBackground {
		localRegion = image.Rect(0, 0, bounds.Dx(), bounds.Dy())
	}
	if localRegion.Empty() {
		// APNG forbids zero-size frames.
		localRegion = image.Rect(0, 0, 1, 1)
	}

	subImage := cropNRGBA(src, localRegion)
	payload, err := encodeImageToZlib(zw, subImage)
	if err != nil {
		return nil, nil, fmt.Errorf("encodeImageToZlib: %w", err)
	}

	blendRect := image.Rect(
		frame.XOffset+localRegion.Min.X,
		frame.YOffset+localRegion.Min.Y,
		frame.XOffset+localRegion.Max.X,
		frame.YOffset+localRegion.Max.Y,
	)

	plan := &framePlan{
		frame:       frame,
		zlibPayload: payload,
		blendRect:   blendRect,
	}
	return plan, src, nil
}

func updateCanvas(canvas *image.NRGBA, frame Frame, src *image.NRGBA) {
	switch frame.DisposeOp {
	case DisposeOpNone:
		op := draw.Src
		if frame.BlendOp == BlendOpOver {
			op = draw.Over
		}
		draw.Draw(canvas, frame.Bounds(), src, image.Point{}, op)
	case DisposeOpBackground:
		clearRegionNRGBA(canvas, frame.Bounds())
	}
}

func writeFCTL(w io.Writer, plan *framePlan, seq uint32) error {
	payload := make([]byte, 26)
	binary.BigEndian.PutUint32(payload[0:4], seq)
	binary.BigEndian.PutUint32(payload[4:8], uint32(plan.blendRect.Dx()))
	binary.BigEndian.PutUint32(payload[8:12], uint32(plan.blendRect.Dy()))
	binary.BigEndian.PutUint32(payload[12:16], uint32(plan.blendRect.Min.X))
	binary.BigEndian.PutUint32(payload[16:20], uint32(plan.blendRect.Min.Y))
	binary.BigEndian.PutUint16(payload[20:22], plan.frame.DelayNum)
	binary.BigEndian.PutUint16(payload[22:24], plan.frame.DelayDen)
	payload[24] = uint8(plan.frame.DisposeOp)
	payload[25] = uint8(plan.frame.BlendOp)
	return writeChunk(w, chunkFCTL, payload)
}

const maxChunkPayload = 1 << 20

func writeIDAT(w io.Writer, payload []byte) error {
	if len(payload) == 0 {
		return writeChunk(w, chunkIDAT, nil)
	}
	for len(payload) > 0 {
		n := min(len(payload), maxChunkPayload)
		if err := writeChunk(w, chunkIDAT, payload[:n]); err != nil {
			return err
		}
		payload = payload[n:]
	}
	return nil
}

func writeFDAT(w io.Writer, payload []byte, seq uint32) (uint32, error) {
	if len(payload) == 0 {
		buf := make([]byte, 4)
		binary.BigEndian.PutUint32(buf, seq)
		return seq + 1, writeChunk(w, chunkFDAT, buf)
	}
	for len(payload) > 0 {
		n := min(len(payload), maxChunkPayload)
		buf := make([]byte, 4+n)
		binary.BigEndian.PutUint32(buf, seq)
		copy(buf[4:], payload[:n])
		if err := writeChunk(w, chunkFDAT, buf); err != nil {
			return seq, err
		}
		seq++
		payload = payload[n:]
	}
	return seq, nil
}

// encodeImageToZlib compresses img as a zlib stream using zw. The caller owns
// zw and reuses it across frames, so the deflate state is allocated once per
// Encode call instead of once per image.
func encodeImageToZlib(zw *zlib.Writer, img image.Image) ([]byte, error) {
	nrgba := toNRGBA(img)
	bounds := nrgba.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w == 0 || h == 0 {
		return nil, ErrZeroImage
	}

	const bpp = 4
	filtered := encodeFiltered(nrgba.Pix, h, nrgba.Stride, bpp)

	// BestSpeed: diff-cropped frames do not benefit much from higher levels.
	var buf bytes.Buffer
	zw.Reset(&buf)
	if _, err := zw.Write(filtered); err != nil {
		return nil, fmt.Errorf("zlib write: %w", err)
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("zlib close: %w", err)
	}
	return buf.Bytes(), nil
}

func writePNGSignature(w io.Writer) error {
	n, err := w.Write(pngHeader)
	if err != nil {
		return fmt.Errorf("apng: write PNG signature: %w", err)
	}
	if n != len(pngHeader) {
		return fmt.Errorf("apng: write PNG signature: %w", io.ErrShortWrite)
	}
	return nil
}
