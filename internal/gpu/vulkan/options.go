package vulkan

// Option customizes driver creation.
type Option func(*options)

type options struct {
	validation bool
}

// WithValidation enables the Khronos validation layer. Validation is opt-in
// because the layer overhead is measurable. The host resolves
// KITE_VULKAN_VALIDATION and the app diagnostics setting into this option.
func WithValidation(on bool) Option {
	return func(o *options) { o.validation = on }
}

func applyOptions(opts []Option) options {
	var o options
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o
}
