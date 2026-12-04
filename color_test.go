package apng

import (
	"bytes"
	"image/color"
	"testing"
)

type colorPathCase struct {
	name      string
	w, h      int
	depth, ct uint8
	palette   []byte
	trns      []byte
	rows      [][]byte
	want      []color.NRGBA
}

func buildColorAPNG(t *testing.T, tc colorPathCase) *APNG {
	t.Helper()
	var b bytes.Buffer
	b.Write(buildPNGSignature())
	b.Write(buildPNGChunk("IHDR", buildIHDR(uint32(tc.w), uint32(tc.h), tc.depth, tc.ct)))
	if tc.palette != nil {
		b.Write(buildPNGChunk("PLTE", tc.palette))
	}
	if tc.trns != nil {
		b.Write(buildPNGChunk("tRNS", tc.trns))
	}
	b.Write(buildPNGChunk("acTL", actlPayload(1, 0)))
	b.Write(buildPNGChunk("fcTL", fctlPayload(0, uint32(tc.w), uint32(tc.h), 0, 0)))
	var raw []byte
	for _, row := range tc.rows {
		raw = append(raw, 0) // filter None
		raw = append(raw, row...)
	}
	b.Write(buildPNGChunk("IDAT", zlibRow(raw)))
	b.Write(buildPNGChunk("IEND", nil))
	a, err := Decode(&b)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	return a
}

func TestDecode_ColorPaths(t *testing.T) {
	cases := []colorPathCase{
		{"gray1", 2, 1, 1, 0, nil, nil, [][]byte{{0x40}}, []color.NRGBA{{A: 255}, {255, 255, 255, 255}}},
		{"gray2", 2, 1, 2, 0, nil, nil, [][]byte{{0x60}}, []color.NRGBA{{85, 85, 85, 255}, {170, 170, 170, 255}}},
		{"gray4", 2, 1, 4, 0, nil, nil, [][]byte{{0x5A}}, []color.NRGBA{{85, 85, 85, 255}, {170, 170, 170, 255}}},
		{"gray8", 2, 1, 8, 0, nil, nil, [][]byte{{10, 200}}, []color.NRGBA{{10, 10, 10, 255}, {200, 200, 200, 255}}},
		{"gray16", 1, 1, 16, 0, nil, nil, [][]byte{{0x12, 0x34}}, []color.NRGBA{{0x12, 0x12, 0x12, 255}}},
		{"rgb8", 1, 1, 8, 2, nil, nil, [][]byte{{10, 20, 30}}, []color.NRGBA{{10, 20, 30, 255}}},
		{"rgb16", 1, 1, 16, 2, nil, nil, [][]byte{{0x12, 0x34, 0x56, 0x78, 0x9A, 0xBC}}, []color.NRGBA{{0x12, 0x56, 0x9A, 255}}},
		{"pal8", 2, 1, 8, 3, []byte{255, 0, 0, 0, 255, 0}, nil, [][]byte{{0, 1}}, []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}}},
		{"pal1", 2, 1, 1, 3, []byte{255, 0, 0, 0, 255, 0}, nil, [][]byte{{0x40}}, []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}}},
		{"pal4", 2, 1, 4, 3, []byte{255, 0, 0, 0, 255, 0}, nil, [][]byte{{0x10}}, []color.NRGBA{{0, 255, 0, 255}, {255, 0, 0, 255}}},
		{"ga8", 1, 1, 8, 4, nil, nil, [][]byte{{40, 128}}, []color.NRGBA{{40, 40, 40, 128}}},
		{"ga16", 1, 1, 16, 4, nil, nil, [][]byte{{0x12, 0x34, 0x56, 0x78}}, []color.NRGBA{{0x12, 0x12, 0x12, 0x56}}},
		{"rgba8", 1, 1, 8, 6, nil, nil, [][]byte{{1, 2, 3, 4}}, []color.NRGBA{{1, 2, 3, 4}}},
		{"rgba16", 1, 1, 16, 6, nil, nil, [][]byte{{1, 2, 3, 4, 5, 6, 7, 8}}, []color.NRGBA{{1, 3, 5, 7}}},
		{"gray8-trns", 2, 1, 8, 0, nil, []byte{0, 10}, [][]byte{{10, 11}}, []color.NRGBA{{10, 10, 10, 0}, {11, 11, 11, 255}}},
		{"gray4-trns", 2, 1, 4, 0, nil, []byte{0, 5}, [][]byte{{0x5A}}, []color.NRGBA{{85, 85, 85, 0}, {170, 170, 170, 255}}},
		{"rgb8-trns", 2, 1, 8, 2, nil, []byte{0, 10, 0, 20, 0, 30}, [][]byte{{10, 20, 30, 1, 2, 3}}, []color.NRGBA{{10, 20, 30, 0}, {1, 2, 3, 255}}},
		{"rgb16-trns", 1, 1, 16, 2, nil, []byte{0x12, 0x34, 0x56, 0x78, 0x9A, 0xBC}, [][]byte{{0x12, 0x34, 0x56, 0x78, 0x9A, 0xBC}}, []color.NRGBA{{0x12, 0x56, 0x9A, 0}}},
		{"pal-trns", 2, 1, 8, 3, []byte{255, 0, 0, 0, 255, 0}, []byte{128, 255}, [][]byte{{0, 1}}, []color.NRGBA{{255, 0, 0, 128}, {0, 255, 0, 255}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := buildColorAPNG(t, tc)
			img := a.CompositeFrames()[0]
			for i, want := range tc.want {
				got := img.NRGBAAt(i%tc.w, i/tc.w)
				if got != want {
					t.Errorf("pixel %d: got %v, want %v", i, got, want)
				}
			}
		})
	}
}
