package apng

import "io"

// Decode reads an APNG from r using the default resource limits.
//
// Decoded frame images and the optional Background are *image.NRGBA.
//
// Invalid input returns one of the package's Err... sentinels, possibly
// wrapped.
func Decode(r io.Reader) (*APNG, error) {
	return DecodeWithOptions(r, DecodeOptions{})
}

// DecodeWithOptions is like Decode but uses opts to override the default
// resource limits. A zero field in opts keeps that limit's default.
//
// Exceeding a limit returns ErrImageTooLarge or ErrTooManyFrames.
func DecodeWithOptions(r io.Reader, opts DecodeOptions) (*APNG, error) {
	decoder, err := newDecoder(r, opts)
	if err != nil {
		return nil, err
	}
	return decoder.decode()
}

// Encode writes apng to w in APNG format.
//
// All frames must have a non-nil Image. Canvas dimensions are computed when
// Width or Height is zero. The optional Background is written as the default
// image and must match the canvas size. Encode validates and compresses the
// whole frame list before writing, so a validation error leaves w untouched.
// Encode does not modify apng.
func Encode(apng *APNG, w io.Writer) error {
	e, err := newEncoder(apng)
	if err != nil {
		return err
	}
	return e.write(w)
}
