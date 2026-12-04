package apng

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func zlibRow(raw []byte) []byte {
	var b bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&b, flate.BestSpeed)
	zw.Write(raw)
	zw.Close()
	return b.Bytes()
}

func fctlPayload(seq, w, h, x, y uint32) []byte {
	d := make([]byte, 26)
	binary.BigEndian.PutUint32(d[0:], seq)
	binary.BigEndian.PutUint32(d[4:], w)
	binary.BigEndian.PutUint32(d[8:], h)
	binary.BigEndian.PutUint32(d[12:], x)
	binary.BigEndian.PutUint32(d[16:], y)
	return d
}

func actlPayload(frames, plays uint32) []byte {
	d := make([]byte, 8)
	binary.BigEndian.PutUint32(d[0:], frames)
	binary.BigEndian.PutUint32(d[4:], plays)
	return d
}

func TestDecode_HostileFrameCount(t *testing.T) {
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", buildIHDR(1, 1, 8, 6))...)
	data = append(data, buildPNGChunk("acTL", actlPayload(0xFFFFFFFF, 0))...)
	data = append(data, buildPNGChunk("IEND", nil)...)
	if _, err := mustDecode(t, data); !errors.Is(err, ErrTooManyFrames) {
		t.Fatalf("got %v, want ErrTooManyFrames", err)
	}
}

func TestDecode_HostileDimensions(t *testing.T) {
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", buildIHDR(0xFFFFFFFF, 0xFFFFFFFF, 8, 6))...)
	data = append(data, buildPNGChunk("IEND", nil)...)
	if _, err := mustDecode(t, data); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("got %v, want ErrImageTooLarge", err)
	}
}

func TestDecode_InvalidIHDRCombination(t *testing.T) {
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", buildIHDR(1, 1, 1, 6))...)
	data = append(data, buildPNGChunk("IEND", nil)...)
	if _, err := mustDecode(t, data); !errors.Is(err, ErrInvalidChunk) {
		t.Fatalf("got %v, want ErrInvalidChunk", err)
	}
}

func TestDecode_ACTLBeforeIHDR(t *testing.T) {
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("acTL", actlPayload(1, 0))...)
	data = append(data, buildPNGChunk("IHDR", buildIHDR(1, 1, 8, 6))...)
	data = append(data, buildPNGChunk("IEND", nil)...)
	if _, err := mustDecode(t, data); !errors.Is(err, ErrInvalidChunk) {
		t.Fatalf("got %v, want ErrInvalidChunk", err)
	}
}

func TestDecode_InvalidFilter(t *testing.T) {
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", buildIHDR(1, 1, 8, 6))...)
	data = append(data, buildPNGChunk("acTL", actlPayload(1, 0))...)
	data = append(data, buildPNGChunk("fcTL", fctlPayload(0, 1, 1, 0, 0))...)
	data = append(data, buildPNGChunk("IDAT", zlibRow([]byte{5, 1, 2, 3, 4}))...)
	data = append(data, buildPNGChunk("IEND", nil)...)
	if _, err := mustDecode(t, data); !errors.Is(err, ErrInvalidFilter) {
		t.Fatalf("got %v, want ErrInvalidFilter", err)
	}
}

func TestDecode_SequenceGap(t *testing.T) {
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", buildIHDR(1, 1, 8, 6))...)
	data = append(data, buildPNGChunk("acTL", actlPayload(1, 0))...)
	data = append(data, buildPNGChunk("fcTL", fctlPayload(5, 1, 1, 0, 0))...)
	data = append(data, buildPNGChunk("IDAT", zlibRow([]byte{0, 1, 2, 3, 4}))...)
	data = append(data, buildPNGChunk("IEND", nil)...)
	if _, err := mustDecode(t, data); !errors.Is(err, ErrInvalidChunk) {
		t.Fatalf("got %v, want ErrInvalidChunk", err)
	}
}

func TestDecode_NumFramesMismatch(t *testing.T) {
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", buildIHDR(1, 1, 8, 6))...)
	data = append(data, buildPNGChunk("acTL", actlPayload(2, 0))...)
	data = append(data, buildPNGChunk("fcTL", fctlPayload(0, 1, 1, 0, 0))...)
	data = append(data, buildPNGChunk("IDAT", zlibRow([]byte{0, 1, 2, 3, 4}))...)
	data = append(data, buildPNGChunk("IEND", nil)...)
	if _, err := mustDecode(t, data); !errors.Is(err, ErrInvalidChunk) {
		t.Fatalf("got %v, want ErrInvalidChunk", err)
	}
}

func TestDecode_FrameOutsideCanvas(t *testing.T) {
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", buildIHDR(2, 2, 8, 6))...)
	data = append(data, buildPNGChunk("acTL", actlPayload(1, 0))...)
	data = append(data, buildPNGChunk("fcTL", fctlPayload(0, 2, 2, 1, 1))...)
	data = append(data, buildPNGChunk("IEND", nil)...)
	if _, err := mustDecode(t, data); !errors.Is(err, ErrFrameOutsideCanvas) {
		t.Fatalf("got %v, want ErrFrameOutsideCanvas", err)
	}
}

func TestDecode_PaletteTooLarge(t *testing.T) {
	plte := make([]byte, 257*3)
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", buildIHDR(1, 1, 8, 3))...)
	data = append(data, buildPNGChunk("PLTE", plte)...)
	data = append(data, buildPNGChunk("acTL", actlPayload(1, 0))...)
	data = append(data, buildPNGChunk("fcTL", fctlPayload(0, 1, 1, 0, 0))...)
	data = append(data, buildPNGChunk("IDAT", zlibRow([]byte{0, 0}))...)
	data = append(data, buildPNGChunk("IEND", nil)...)
	if _, err := mustDecode(t, data); !errors.Is(err, ErrInvalidChunk) {
		t.Fatalf("got %v, want ErrInvalidChunk", err)
	}
}

func TestDecode_MissingIEND(t *testing.T) {
	a := &APNG{Width: 2, Height: 2, Frames: []Frame{
		{Image: solidImage(2, 2, color.RGBA{255, 0, 0, 255})},
		{Image: solidImage(2, 2, color.RGBA{0, 255, 0, 255})},
	}}
	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	if _, err := Decode(bytes.NewReader(data[:len(data)-12])); err == nil {
		t.Fatal("expected missing-IEND error")
	}
}

func TestDecode_ExternalAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 10, G: 200, B: 30, A: 128})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, src); err != nil {
		t.Fatal(err)
	}
	p := pngBuf.Bytes()

	var data bytes.Buffer
	data.Write(p[:8])
	off := 8
	ihdrLen := int(binary.BigEndian.Uint32(p[off:]))
	data.Write(p[off : off+12+ihdrLen])
	off += 12 + ihdrLen
	data.Write(buildPNGChunk("acTL", actlPayload(1, 0)))
	data.Write(buildPNGChunk("fcTL", fctlPayload(0, 1, 1, 0, 0)))
	data.Write(p[off:])

	a, err := Decode(bytes.NewReader(data.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	got := a.Frames[0].Image.(*image.NRGBA).NRGBAAt(0, 0)
	if want := (color.NRGBA{R: 10, G: 200, B: 30, A: 128}); got != want {
		t.Fatalf("decoded pixel: got %v, want %v", got, want)
	}
}

func TestDecode_DefaultImageWithFDAT(t *testing.T) {
	bgRows := [][]byte{
		{0, 10, 20, 30, 255, 10, 20, 30, 255},
		{0, 10, 20, 30, 255, 10, 20, 30, 255},
	}
	frameRows := [][]byte{{0, 255, 0, 0, 255}}

	var data bytes.Buffer
	data.Write(buildPNGSignature())
	data.Write(buildPNGChunk("IHDR", buildIHDR(2, 2, 8, 6)))
	data.Write(buildPNGChunk("acTL", actlPayload(1, 0)))

	var bgRaw []byte
	for _, row := range bgRows {
		bgRaw = append(bgRaw, row...)
	}
	data.Write(buildPNGChunk("IDAT", zlibRow(bgRaw)))
	data.Write(buildPNGChunk("fcTL", fctlPayload(0, 1, 1, 1, 1)))

	var frameRaw []byte
	for _, row := range frameRows {
		frameRaw = append(frameRaw, row...)
	}
	framePayload := append([]byte{0, 0, 0, 1}, zlibRow(frameRaw)...)
	data.Write(buildPNGChunk("fdAT", framePayload))
	data.Write(buildPNGChunk("IEND", nil))

	a, err := Decode(&data)
	if err != nil {
		t.Fatal(err)
	}
	if a.Background == nil {
		t.Fatal("Background is nil")
	}
	if got := a.Background.(*image.NRGBA).NRGBAAt(0, 0); got != (color.NRGBA{10, 20, 30, 255}) {
		t.Errorf("background pixel: got %v", got)
	}
	if len(a.Frames) != 1 {
		t.Fatalf("frames: got %d, want 1", len(a.Frames))
	}
	composited := a.CompositeFrames()[0]
	if got := composited.NRGBAAt(1, 1); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("frame pixel: got %v", got)
	}
	if got := composited.NRGBAAt(0, 0); got != (color.NRGBA{}) {
		t.Errorf("untouched pixel: got %v, want transparent", got)
	}
}
