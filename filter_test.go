package apng

import (
	"bytes"
	"testing"
)

// --- paethPredictor ---------------------------------------------------------

func TestPaethPredictor(t *testing.T) {
	tests := []struct {
		a, b, c, want byte
	}{
		{10, 20, 15, 15},     // pa=5, pb=5, pc=0 → c wins
		{20, 10, 15, 15},     // pa=5, pb=5, pc=0 → c wins
		{10, 10, 5, 10},      // pa=5, pb=5, pc=10 → a wins
		{0, 0, 0, 0},         // all zero → a wins
		{255, 254, 253, 255}, // pa=1, pb=2, pc=3 → a wins
		{100, 200, 150, 150}, // pa=50, pb=50, pc=0 → c wins
		{200, 100, 150, 150}, // pa=50, pb=50, pc=0 → c wins
		{128, 128, 0, 128},   // pa=128, pb=128, pc=256 → a wins (tie)
		{0, 255, 128, 128},   // pa=127, pb=128, pc=1 → c wins (pc minimal)
		{255, 0, 128, 128},   // pa=128, pb=127, pc=1 → c wins
	}
	for _, tt := range tests {
		got := paethPredictor(tt.a, tt.b, tt.c)
		if got != tt.want {
			t.Errorf("paethPredictor(%d,%d,%d) = %d, want %d", tt.a, tt.b, tt.c, got, tt.want)
		}
	}
}

func TestPaethPredictor_AllCombinations(t *testing.T) {
	// Brute-force check that matches the implementation's priority logic.
	for a := range 256 {
		for b := range 256 {
			for c := range 256 {
				got := paethPredictor(byte(a), byte(b), byte(c))
				pi := a + b - c
				pa := pi - a
				if pa < 0 {
					pa = -pa
				}
				pb := pi - b
				if pb < 0 {
					pb = -pb
				}
				pc := pi - c
				if pc < 0 {
					pc = -pc
				}
				want := a
				if pa > pb || pa > pc {
					if pb <= pc {
						want = b
					} else {
						want = c
					}
				}
				if got != byte(want) {
					t.Fatalf("mismatch at a=%d b=%d c=%d: got %d, want %d", a, b, c, got, want)
				}
			}
		}
	}
}

// --- filter round-trip ------------------------------------------------------

type filterTestCase struct {
	name   string
	filter uint8
	row    []byte
	prev   []byte
	bpp    int
}

func filterTestCases() []filterTestCase {
	return []filterTestCase{
		{"None-4bpp", 0, []byte{1, 2, 3, 4, 5, 6, 7, 8}, []byte{0, 0, 0, 0, 0, 0, 0, 0}, 4},
		{"Sub-4bpp", 1, []byte{10, 20, 30, 40, 50, 60, 70, 80}, nil, 4},
		{"Up-4bpp", 2, []byte{10, 20, 30, 40, 50, 60, 70, 80}, []byte{1, 2, 3, 4, 5, 6, 7, 8}, 4},
		{"Up-noprev", 2, []byte{10, 20, 30, 40}, nil, 4},
		{"Average-4bpp", 3, []byte{10, 20, 30, 40, 50, 60, 70, 80}, []byte{1, 2, 3, 4, 5, 6, 7, 8}, 4},
		{"Average-noprev", 3, []byte{10, 20, 30, 40}, nil, 4},
		{"Paeth-4bpp", 4, []byte{10, 20, 30, 40, 50, 60, 70, 80}, []byte{1, 2, 3, 4, 5, 6, 7, 8}, 4},
		{"Paeth-noprev", 4, []byte{10, 20, 30, 40}, nil, 4},
		{"Sub-1bpp", 1, []byte{10, 20, 30, 40, 50}, nil, 1},
		{"Up-1bpp", 2, []byte{10, 20, 30, 40, 50}, []byte{5, 10, 15, 20, 25}, 1},
		{"Average-1bpp", 3, []byte{10, 20, 30, 40, 50}, []byte{5, 10, 15, 20, 25}, 1},
		{"Paeth-1bpp", 4, []byte{10, 20, 30, 40, 50}, []byte{5, 10, 15, 20, 25}, 1},
		{"Up-prev-only", 2, []byte{100}, []byte{50}, 1},
		{"Average-prev-only", 3, []byte{100}, []byte{50}, 1},
		{"Paeth-prev-only", 4, []byte{100}, []byte{50}, 1},
		{"All-255", 1, []byte{255, 255, 255, 255}, nil, 4},
		{"All-0", 2, []byte{0, 0, 0, 0}, []byte{0, 0, 0, 0}, 4},
	}
}

func TestFilterRoundTrip(t *testing.T) {
	for _, tc := range filterTestCases() {
		t.Run(tc.name, func(t *testing.T) {
			src := make([]byte, len(tc.row))
			copy(src, tc.row)

			filtered := make([]byte, len(tc.row)+1)
			filterRow(filtered, src, tc.prev, tc.filter, tc.bpp)

			reverted := make([]byte, len(tc.row))
			revertFilter(reverted, filtered, tc.prev, tc.bpp)

			if !bytes.Equal(reverted, tc.row) {
				t.Errorf("round-trip failed:\n  src=%v\n  got=%v", tc.row, reverted)
			}
		})
	}
}

func TestFilterAllTypesRoundTrip(t *testing.T) {
	// For each filter type, ensure revertFilter(FilterRow(x)) == x.
	row := []byte{10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120}
	prev := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}

	for f := range uint8(5) {
		t.Run("", func(t *testing.T) {
			src := make([]byte, len(row))
			copy(src, row)

			filtered := make([]byte, len(row)+1)
			filterRow(filtered, src, prev, f, 4)

			reverted := make([]byte, len(row))
			revertFilter(reverted, filtered, prev, 4)

			if !bytes.Equal(reverted, row) {
				t.Errorf("filter %d: got %v, want %v", f, reverted, row)
			}
		})
	}
}

// --- chooseFilter / sumAbsDiff ----------------------------------------------

func TestSumAbsDiff(t *testing.T) {
	tests := []struct {
		input []byte
		want  int
	}{
		{[]byte{0, 0, 0, 0}, 0},
		{[]byte{1, 2, 3, 4}, 10},
		{[]byte{255}, 1},   // 255 as int8 = -1, abs = 1
		{[]byte{128}, 128}, // 128 as int8 = -128, abs = 128
		{[]byte{}, 0},
		{[]byte{127, 128, 129}, 127 + 128 + 127}, // 127, -128, -127 → abs=127+128+127=382
	}
	for _, tt := range tests {
		got := sumAbsDiff(tt.input)
		if got != tt.want {
			t.Errorf("sumAbsDiff(%v) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestChooseFilter(t *testing.T) {
	// chooseFilter should return a valid filter (0-4) for any input.
	row := []byte{10, 20, 30, 40, 50, 60, 70, 80}
	prev := []byte{1, 2, 3, 4, 5, 6, 7, 8}

	for _, bpp := range []int{1, 2, 3, 4} {
		f := chooseFilter(row, prev, bpp)
		if f > 4 {
			t.Errorf("chooseFilter returned %d, want 0-4", f)
		}
	}
}

// --- encodeFiltered / decodeFiltered round-trip -----------------------------

func TestFilteredRoundTrip(t *testing.T) {
	tests := []struct {
		name          string
		width, height int
		bpp           int
	}{
		{"4x4-RGBA", 4, 4, 4},
		{"1x1-RGBA", 1, 1, 4},
		{"16x1-RGBA", 16, 1, 4},
		{"1x16-RGBA", 1, 16, 4},
		{"4x4-gray", 4, 4, 1},
		{"4x4-RGB", 4, 4, 3},
		{"8x8-RGBA", 8, 8, 4},
		{"64x1-RGBA", 64, 1, 4},
		{"1x64-RGBA", 1, 64, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stride := tt.width * tt.bpp
			pix := make([]byte, tt.height*stride)
			// Fill with deterministic pattern.
			for i := range pix {
				pix[i] = byte(i*3 + 7)
			}

			filtered := encodeFiltered(pix, tt.height, stride, tt.bpp)
			decoded := decodeFiltered(filtered, tt.height, stride, tt.bpp)

			if !bytes.Equal(decoded, pix) {
				t.Errorf("round-trip failed: pixels differ")
			}
		})
	}
}

func TestFilteredRoundTrip_Extremes(t *testing.T) {
	// All zeros.
	pix := make([]byte, 64)
	filtered := encodeFiltered(pix, 4, 16, 4)
	decoded := decodeFiltered(filtered, 4, 16, 4)
	if !bytes.Equal(decoded, pix) {
		t.Error("all-zeros round-trip failed")
	}

	// All 255.
	for i := range pix {
		pix[i] = 255
	}
	filtered = encodeFiltered(pix, 4, 16, 4)
	decoded = decodeFiltered(filtered, 4, 16, 4)
	if !bytes.Equal(decoded, pix) {
		t.Error("all-255 round-trip failed")
	}

	// Alternating pattern.
	for i := range pix {
		if i%2 == 0 {
			pix[i] = 0
		} else {
			pix[i] = 255
		}
	}
	filtered = encodeFiltered(pix, 4, 16, 4)
	decoded = decodeFiltered(filtered, 4, 16, 4)
	if !bytes.Equal(decoded, pix) {
		t.Error("alternating round-trip failed")
	}
}
