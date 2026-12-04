package apng

import "errors"

var (
	ErrInvalidSignature = errors.New("apng: invalid PNG signature")
	ErrNotAPNG          = errors.New("apng: not an APNG file")
	ErrCRCMismatch      = errors.New("apng: CRC mismatch")
	ErrInvalidChunk     = errors.New("apng: invalid chunk")
)

var (
	ErrNoFrames       = errors.New("apng: no frames to encode")
	ErrNilImage       = errors.New("apng: frame has nil Image")
	ErrNegativeOffset = errors.New("apng: frame has negative offset")
	ErrZeroCanvas     = errors.New("apng: canvas size is zero")
	ErrZeroImage      = errors.New("apng: image has zero dimensions")
	ErrBackgroundSize = errors.New("apng: background size does not match canvas")
)
