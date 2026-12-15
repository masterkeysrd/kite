package promise

import "context"

// Wrap starts fn with the caller's values, cancellation and loop affinity.
func Wrap[T any](fn func(context.Context) (T, error)) func(context.Context) *Promise[T] {
	return func(ctx context.Context) *Promise[T] { return New(ctx, fn) }
}

// WrapWithProps binds a payload to each call of a background operation.
func WrapWithProps[P, T any](
	fn func(context.Context, P) (T, error),
) func(context.Context, P) *Promise[T] {
	return func(ctx context.Context, props P) *Promise[T] {
		return New(ctx, bindProps(fn, props))
	}
}

func bindProps[P, T any](
	fn func(context.Context, P) (T, error),
	props P,
) func(context.Context) (T, error) {
	return func(ctx context.Context) (T, error) { return fn(ctx, props) }
}
