package apng

// DecodeOptions overrides the resource limits applied by DecodeWithOptions.
// A zero field keeps the corresponding default limit.
type DecodeOptions struct {
	// MaxDimension is the maximum canvas width or height in pixels.
	MaxDimension uint32
	// MaxPixels is the maximum pixel count of the canvas or of one frame.
	MaxPixels uint64
	// MaxFrames is the maximum number of frames advertised by acTL.
	MaxFrames uint32
	// MaxFrameData is the maximum compressed image data size for the default
	// image or one frame.
	MaxFrameData uint64
	// MaxTotalPixels is the maximum number of decoded pixels across the default
	// image and all frames.
	MaxTotalPixels uint64
}

// Decoder resource limits. These are deliberately generous for normal APNG
// content but bound the allocations a single input can request.
const (
	maxDimension   = 1 << 20
	maxPixels      = 1 << 26
	maxFrames      = 1 << 16
	maxFrameData   = 1 << 30
	maxTotalPixels = 1 << 29
	frameCapHint   = 1024
)

type decodeLimits struct {
	dimension   uint32
	pixels      uint64
	frames      uint32
	frameData   uint64
	totalPixels uint64
}

func (o DecodeOptions) limits() decodeLimits {
	l := decodeLimits{
		dimension:   maxDimension,
		pixels:      maxPixels,
		frames:      maxFrames,
		frameData:   maxFrameData,
		totalPixels: maxTotalPixels,
	}
	if o.MaxDimension != 0 {
		l.dimension = o.MaxDimension
	}
	if o.MaxPixels != 0 {
		l.pixels = o.MaxPixels
	}
	if o.MaxFrames != 0 {
		l.frames = o.MaxFrames
	}
	if o.MaxFrameData != 0 {
		l.frameData = o.MaxFrameData
	}
	if o.MaxTotalPixels != 0 {
		l.totalPixels = o.MaxTotalPixels
	}
	return l
}
