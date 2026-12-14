package tagalign

// Option is the option.
type Option func(*Helper)

// WithSort enable tags sort.
func WithSort(fixedOrder ...string) Option {
	return func(h *Helper) {
		h.sort = true
		h.fixedTagOrder = fixedOrder
	}
}

// WithAlign configure whether enable tags align.
// Align is enabled by default.
func WithAlign(enabled bool) Option {
	return func(h *Helper) {
		h.align = enabled
	}
}

// WithStrictStyle configure whether enable strict style.
func WithStrictStyle() Option {
	return func(h *Helper) {
		h.style = StrictStyle
	}
}
