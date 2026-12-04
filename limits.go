package apng

// Resource limits. These are deliberately generous for normal APNG content but
// bound the allocations a single input can request. Decoder defaults can be
// overridden by DecodeOptions; encoder limits are fixed.
const (
	maxInt         = int(^uint(0) >> 1)
	maxDimension   = 1 << 20
	maxPixels      = 1 << 26
	maxFrames      = 1 << 16
	maxFrameData   = 1 << 30
	maxTotalPixels = 1 << 29
	frameCapHint   = 1024
)
