package apng

// DecodeOptions overrides the resource limits applied by DecodeWithOptions.
// A zero field keeps the corresponding default limit.
type DecodeOptions struct {
	// MaxDimension is the maximum canvas width or height in pixels.
	MaxDimension uint64
	// MaxPixels is the maximum pixel count of the canvas or of one frame.
	MaxPixels uint64
	// MaxFrames is the maximum number of frames advertised by acTL.
	MaxFrames uint64
	// MaxFrameData is the maximum compressed image data size for the default
	// image or one frame.
	MaxFrameData uint64
	// MaxChunkData is the maximum data size for a single PNG chunk. Zero uses
	// the default, which is capped by MaxFrameData when that is lower.
	MaxChunkData uint64
	// MaxTotalPixels is the maximum number of decoded pixels across the default
	// image and all frames.
	MaxTotalPixels uint64
}

type decodeLimits struct {
	dimension   uint64
	pixels      uint64
	frames      uint64
	frameData   uint64
	chunkData   uint64
	totalPixels uint64
}

func (o DecodeOptions) limits() decodeLimits {
	l := decodeLimits{
		dimension:   maxDimension,
		pixels:      maxPixels,
		frames:      maxFrames,
		frameData:   maxFrameData,
		chunkData:   maxChunkData,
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
	if o.MaxChunkData != 0 {
		l.chunkData = o.MaxChunkData
	} else if l.chunkData > l.frameData {
		// Lowering MaxFrameData should also lower the largest allocation made
		// before the chunk data can be checked.
		l.chunkData = l.frameData
	}
	if o.MaxTotalPixels != 0 {
		l.totalPixels = o.MaxTotalPixels
	}
	return l
}
