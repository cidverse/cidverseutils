package compress

import "time"

// CreateOption configures archive creation.
type CreateOption func(*createOptions)

type createOptions struct {
	stripTimestamps bool
}

func newCreateOptions(opts []CreateOption) createOptions {
	var o createOptions
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// WithoutTimestamps replaces file modification times with a fixed value for reproducible archives.
// TAR uses the Unix epoch, ZIP uses 1980-01-01 (the earliest time representable in the format).
func WithoutTimestamps() CreateOption {
	return func(o *createOptions) {
		o.stripTimestamps = true
	}
}

var (
	tarFixedModTime = time.Unix(0, 0).UTC()
	zipFixedModTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
)
