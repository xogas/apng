package apng

import "errors"

// Decode errors. ErrImageTooLarge is also returned by Encode.
var (
	ErrInvalidSignature = errors.New("apng: invalid PNG signature")
	ErrNotAPNG          = errors.New("apng: not an APNG file")
	ErrCRCMismatch      = errors.New("apng: CRC mismatch")
	ErrInvalidChunk     = errors.New("apng: invalid chunk")
	ErrInvalidFilter    = errors.New("apng: invalid filter type")
	ErrImageTooLarge    = errors.New("apng: image too large")
	ErrTooManyFrames    = errors.New("apng: too many frames")
)

// Encode errors.
var (
	ErrNoFrames           = errors.New("apng: no frames to encode")
	ErrNilAPNG            = errors.New("apng: nil APNG")
	ErrNilImage           = errors.New("apng: frame has nil Image")
	ErrNegativeOffset     = errors.New("apng: frame has negative offset")
	ErrNegativeDimension  = errors.New("apng: negative canvas dimension")
	ErrZeroCanvas         = errors.New("apng: canvas size is zero")
	ErrZeroImage          = errors.New("apng: image has zero dimensions")
	ErrBackgroundSize     = errors.New("apng: background size does not match canvas")
	ErrFrameOutsideCanvas = errors.New("apng: frame extends outside canvas")
	ErrInvalidDisposeOp   = errors.New("apng: invalid DisposeOp")
	ErrInvalidBlendOp     = errors.New("apng: invalid BlendOp")
)
