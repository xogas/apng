package apng

import (
	"bytes"
	"errors"
	"image/color"
	"testing"
)

func encodeDecodeOptionsTestAPNG(t *testing.T) []byte {
	t.Helper()
	a := &APNG{
		Width:  8,
		Height: 8,
		Frames: []Frame{
			{Image: solidImage(8, 8, color.RGBA{255, 0, 0, 255}), BlendOp: BlendOpSource},
			{Image: solidImage(8, 8, color.RGBA{0, 255, 0, 255}), BlendOp: BlendOpSource},
		},
	}
	var buf bytes.Buffer
	if err := Encode(a, &buf); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	return buf.Bytes()
}

func TestDecodeWithOptions(t *testing.T) {
	data := encodeDecodeOptionsTestAPNG(t)

	tests := []struct {
		name    string
		opts    DecodeOptions
		wantErr error
	}{
		{"defaults", DecodeOptions{}, nil},
		{
			"tight limits",
			DecodeOptions{MaxDimension: 8, MaxPixels: 64, MaxFrames: 2, MaxTotalPixels: 128},
			nil,
		},
		{"max dimension", DecodeOptions{MaxDimension: 7}, ErrImageTooLarge},
		{"max pixels", DecodeOptions{MaxPixels: 63}, ErrImageTooLarge},
		{"max frames", DecodeOptions{MaxFrames: 1}, ErrTooManyFrames},
		{"max frame data", DecodeOptions{MaxFrameData: 1}, ErrImageTooLarge},
		{"max chunk data", DecodeOptions{MaxChunkData: 1}, ErrImageTooLarge},
		{"max total pixels", DecodeOptions{MaxTotalPixels: 127}, ErrImageTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := DecodeWithOptions(bytes.NewReader(data), tt.opts)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("got %v, want %v", err, tt.wantErr)
				}
				if a != nil {
					t.Error("got non-nil APNG after error")
				}
				return
			}
			if err != nil {
				t.Fatalf("DecodeWithOptions: %v", err)
			}
			if a == nil {
				t.Fatal("got nil APNG")
			}
			if len(a.Frames) != 2 {
				t.Errorf("frames: got %d, want 2", len(a.Frames))
			}
		})
	}
}
