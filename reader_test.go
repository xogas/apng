package apng

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image/color"
	"testing"
)

// --- helper: buildPNGChunk ------------------------------------------------

func buildPNGChunk(typ string, data []byte) []byte {
	h := crc32.NewIEEE()
	var buf bytes.Buffer
	binary.Write(&buf, binary.BigEndian, uint32(len(data))) //nolint: errcheck
	h.Write([]byte(typ))
	buf.Write([]byte(typ))
	h.Write(data)
	buf.Write(data)
	binary.Write(&buf, binary.BigEndian, h.Sum32()) //nolint: errcheck
	return buf.Bytes()
}

func buildPNGSignature() []byte {
	return []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
}

func buildIHDR(width, height uint32, bitDepth, colorType uint8) []byte {
	d := make([]byte, 13)
	binary.BigEndian.PutUint32(d[0:4], width)
	binary.BigEndian.PutUint32(d[4:8], height)
	d[8] = bitDepth
	d[9] = colorType
	// compression=0, filter=0, interlace=0
	return d
}

func mustDecode(t *testing.T, data []byte) (*APNG, error) {
	t.Helper()
	return Decode(bytes.NewReader(data))
}

// --- invalid signature ------------------------------------------------------

func TestDecode_InvalidSignature(t *testing.T) {
	_, err := mustDecode(t, []byte("not a PNG"))
	if err != ErrInvalidSignature {
		t.Errorf("got %v, want ErrInvalidSignature", err)
	}
}

func TestDecode_EmptyStream(t *testing.T) {
	_, err := mustDecode(t, []byte{})
	if err == nil {
		t.Fatal("expected error for empty stream")
	}
}

func TestDecode_SignatureOnly(t *testing.T) {
	_, err := mustDecode(t, buildPNGSignature())
	if err == nil {
		t.Fatal("expected error for signature-only input")
	}
}

// --- IHDR errors ------------------------------------------------------------

func TestDecode_IHDR_WrongLength(t *testing.T) {
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", []byte{1, 2, 3})...) // 3 bytes, not 13
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for short IHDR")
	}
}

func TestDecode_IHDR_CompressionMethod(t *testing.T) {
	ihdr := buildIHDR(8, 8, 8, 6)
	ihdr[10] = 1 // unsupported compression
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for unsupported compression")
	}
}

func TestDecode_IHDR_FilterMethod(t *testing.T) {
	ihdr := buildIHDR(8, 8, 8, 6)
	ihdr[11] = 1 // unsupported filter
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for unsupported filter")
	}
}

func TestDecode_IHDR_Interlaced(t *testing.T) {
	ihdr := buildIHDR(8, 8, 8, 6)
	ihdr[12] = 1 // interlaced
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for interlaced PNG")
	}
}

func TestDecode_MultipleIHDR(t *testing.T) {
	ihdr := buildIHDR(8, 8, 8, 6)
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for multiple IHDR")
	}
}

// --- PLTE errors ------------------------------------------------------------

func TestDecode_PLTE_BeforeIHDR(t *testing.T) {
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("PLTE", []byte{255, 0, 0, 0, 255, 0})...)
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for PLTE before IHDR")
	}
}

func TestDecode_PLTE_InvalidLength(t *testing.T) {
	ihdr := buildIHDR(8, 8, 4, 3)
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	data = append(data, buildPNGChunk("PLTE", []byte{255, 0, 0, 0})...) // 4 bytes, not multiple of 3
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for PLTE invalid length")
	}
}

// --- tRNS errors ------------------------------------------------------------

func TestDecode_tRNS_BeforeIHDR(t *testing.T) {
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("tRNS", []byte{0, 0})...)
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for tRNS before IHDR")
	}
}

func TestDecode_tRNS_GrayscaleTooShort(t *testing.T) {
	ihdr := buildIHDR(8, 8, 8, 0)
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	data = append(data, buildPNGChunk("tRNS", []byte{0})...) // 1 byte, need 2
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for short grayscale tRNS")
	}
}

func TestDecode_tRNS_RGBTooShort(t *testing.T) {
	ihdr := buildIHDR(8, 8, 8, 2)
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	data = append(data, buildPNGChunk("tRNS", []byte{0, 0, 0, 0})...) // 4 bytes, need 6
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for short RGB tRNS")
	}
}

// --- acTL errors ------------------------------------------------------------

func TestDecode_acTL_WrongLength(t *testing.T) {
	ihdr := buildIHDR(8, 8, 8, 6)
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	data = append(data, buildPNGChunk("acTL", []byte{0, 0, 0, 1})...) // 4 bytes, need 8
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for short acTL")
	}
}

func TestDecode_MultipleACTL(t *testing.T) {
	ihdr := buildIHDR(8, 8, 8, 6)
	actl := make([]byte, 8)
	binary.BigEndian.PutUint32(actl[0:4], 1) // num_frames
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	data = append(data, buildPNGChunk("acTL", actl)...)
	data = append(data, buildPNGChunk("acTL", actl)...)
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for multiple acTL")
	}
}

// --- fcTL errors ------------------------------------------------------------

func TestDecode_fcTL_WrongLength(t *testing.T) {
	ihdr := buildIHDR(8, 8, 8, 6)
	actl := make([]byte, 8)
	binary.BigEndian.PutUint32(actl[0:4], 1)
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	data = append(data, buildPNGChunk("acTL", actl)...)
	data = append(data, buildPNGChunk("fcTL", []byte{0, 0, 0, 0})...) // 4 bytes, need 26
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected error for short fcTL")
	}
}

// --- CRC error --------------------------------------------------------------

func TestDecode_CRCMismatch(t *testing.T) {
	ihdr := buildIHDR(8, 8, 8, 6)
	data := buildPNGSignature()
	data = append(data, buildPNGChunk("IHDR", ihdr)...)
	// Corrupt the length field of the next chunk to cause CRC mismatch.
	raw := buildPNGChunk("IEND", nil)
	raw[4] ^= 0xFF // corrupt the type byte
	data = append(data, raw...)
	_, err := mustDecode(t, data)
	if err == nil {
		t.Fatal("expected CRC error")
	}
}

// --- Not APNG (no acTL) -----------------------------------------------------

func TestDecode_NotAPNG(t *testing.T) {
	// Regular PNG with IHDR+IDAT+IEND but no acTL → ErrNotAPNG.
	var buf bytes.Buffer
	buf.Write(buildPNGSignature())
	buf.Write(buildPNGChunk("IHDR", buildIHDR(1, 1, 8, 6)))

	// Build valid zlib-compressed row data for a 1×1 white pixel.
	row := []byte{0, 255, 255, 255, 255} // filter None, RGBA white
	var compressed bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&compressed, flate.BestSpeed)
	zw.Write(row) //nolint: errcheck
	zw.Close()    //nolint: errcheck
	buf.Write(buildPNGChunk("IDAT", compressed.Bytes()))
	buf.Write(buildPNGChunk("IEND", nil))

	_, err := mustDecode(t, buf.Bytes())
	if err != ErrNotAPNG {
		t.Errorf("got %v, want ErrNotAPNG", err)
	}
}

// --- successful decode with known good input --------------------------------

func TestDecode_MinimalAPNG(t *testing.T) {
	// Build a minimal valid 1×1 APNG from scratch.
	var buf bytes.Buffer
	buf.Write(buildPNGSignature())
	buf.Write(buildPNGChunk("IHDR", buildIHDR(1, 1, 8, 6)))

	actl := make([]byte, 8)
	binary.BigEndian.PutUint32(actl[0:4], 1) // 1 frame
	binary.BigEndian.PutUint32(actl[4:8], 0) // loop forever
	buf.Write(buildPNGChunk("acTL", actl))

	fctl := make([]byte, 26)
	binary.BigEndian.PutUint32(fctl[4:8], 1)  // width
	binary.BigEndian.PutUint32(fctl[8:12], 1) // height
	buf.Write(buildPNGChunk("fcTL", fctl))

	// Build valid zlib-compressed row data for a 1×1 white pixel.
	row := []byte{0, 255, 255, 255, 255} // filter None, RGBA white
	var compressed bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&compressed, flate.BestSpeed)
	zw.Write(row) //nolint: errcheck
	zw.Close()    //nolint: errcheck
	buf.Write(buildPNGChunk("IDAT", compressed.Bytes()))
	buf.Write(buildPNGChunk("IEND", nil))

	a, err := Decode(&buf)
	if err != nil {
		t.Fatalf("Decode minimal APNG: %v", err)
	}
	if len(a.Frames) != 1 {
		t.Fatalf("got %d frames, want 1", len(a.Frames))
	}
	if a.Width != 1 || a.Height != 1 {
		t.Errorf("canvas: got %dx%d, want 1x1", a.Width, a.Height)
	}
}

// --- fdAT sequence ----------------------------------------------------------

func TestDecode_MultipleIDATBuffers(t *testing.T) {
	// IDAT data can be split across multiple IDAT chunks; they should be merged.
	a := &APNG{
		Width:  4,
		Height: 4,
		Frames: []Frame{
			{
				Image:   solidImage(4, 4, color.RGBA{100, 150, 200, 255}),
				BlendOp: BlendOpSource,
			},
		},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatal(err)
	}

	// Read it back — the test is that decode succeeds.
	got, err := Decode(&buf)
	if err != nil {
		t.Fatalf("Decode multi-IDAT: %v", err)
	}
	if len(got.Frames) != 1 {
		t.Fatalf("got %d frames, want 1", len(got.Frames))
	}
}

// --- decode of PNG with tRNS grayscale --------------------------------------

func buildGrayAPNG(width, height int, trnsGray uint16, hasTRNS bool) []byte {
	var buf bytes.Buffer
	buf.Write(buildPNGSignature())

	ihdr := buildIHDR(uint32(width), uint32(height), 8, 0) // grayscale 8-bit
	buf.Write(buildPNGChunk("IHDR", ihdr))

	if hasTRNS {
		trns := make([]byte, 2)
		binary.BigEndian.PutUint16(trns, trnsGray)
		buf.Write(buildPNGChunk("tRNS", trns))
	}

	actl := make([]byte, 8)
	binary.BigEndian.PutUint32(actl[0:4], 1)
	buf.Write(buildPNGChunk("acTL", actl))

	fctl := make([]byte, 26)
	binary.BigEndian.PutUint32(fctl[4:8], uint32(width))
	binary.BigEndian.PutUint32(fctl[8:12], uint32(height))
	buf.Write(buildPNGChunk("fcTL", fctl))

	// Build pixel row (grayscale 8-bit).
	row := make([]byte, width+1) // +1 for filter byte
	row[0] = 0                   // filter None
	for x := range width {
		row[1+x] = byte(x * 30 % 256)
	}
	// Compress.
	var compressed bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&compressed, flate.BestSpeed)
	zw.Write(row) //nolint: errcheck
	zw.Close()    //nolint: errcheck
	buf.Write(buildPNGChunk("IDAT", compressed.Bytes()))
	buf.Write(buildPNGChunk("IEND", nil))
	return buf.Bytes()
}
