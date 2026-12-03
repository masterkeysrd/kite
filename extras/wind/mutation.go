package wind

import (
	"context"

	"github.com/masterkeysrd/kite/extras/kitex"
)

type MutationContext struct {
	Client   *Client
	Rollback any
}

type MutationOptions[V any, R any] struct {
	OnMutate  func(V, MutationContext) (rollback any, err error)
	OnSuccess func(R, V, MutationContext)
	OnError   func(error, V, MutationContext)
	OnSettled func(R, error, V, MutationContext)
}

type MutationResult[V any] struct {
	IsPending bool
	IsError   bool
	Error     error
	Mutate    func(V)
}

type mutationState struct {
	isPending bool
	isError   bool
	err       error
}

// UseMutation tracks mutations for the mounted component. Unmounting cancels
// their context and suppresses subsequent success and error callbacks.
// The mutation function must honor that context to stop its underlying work.
func UseMutation[V any, R any](
	mutationFn func(context.Context, V) (R, error),
	opts ...MutationOptions[V, R],
) MutationResult[V] {
	client := UseClient()

	lifetime := kitex.UseRef[context.Context](nil)
	kitex.UseLayoutEffectCleanup(func() func() {
		parent := context.Background()
		if client != nil && client.rootCtx != nil {
			parent = client.rootCtx
		}
		ctx, cancel := context.WithCancel(parent)
		lifetime.Current = ctx
		return cancel
	}, client)

	getMutState, setMutState := kitex.UseState(mutationState{
		isPending: false,
		isError:   false,
		err:       nil,
	})

	mutate := func(variables V) {
		ctx := lifetime.Current
		if mutationFn == nil || ctx == nil || ctx.Err() != nil {
			return
		}

		if client != nil {
			client.mu.Lock()
			closed := client.closed
			client.mu.Unlock()
			if closed {
				return
			}
		}

		rollbacks := make([]any, len(opts))
		settle := func(res R, err error, count int) {
			if ctx.Err() != nil {
				return
			}
			setMutState(mutationState{isError: err != nil, err: err})

			for i, opt := range opts[:count] {
				mCtx := MutationContext{Client: client, Rollback: rollbacks[i]}
				if err != nil {
					if opt.OnError != nil {
						opt.OnError(err, variables, mCtx)
					}
				} else if opt.OnSuccess != nil {
					opt.OnSuccess(res, variables, mCtx)
				}
				if opt.OnSettled != nil {
					opt.OnSettled(res, err, variables, mCtx)
				}
			}
		}

		var zero R
		for i, opt := range opts {
			if opt.OnMutate == nil {
				continue
			}
			rollback, err := opt.OnMutate(variables, MutationContext{Client: client})
			rollbacks[i] = rollback
			if err != nil {
				settle(zero, err, i+1)
				return
			}
		}

		setMutState(mutationState{isPending: true})
		if client != nil {
			client.mu.Lock()
			if client.closed {
				client.mu.Unlock()
				setMutState(mutationState{})
				return
			}
			client.wg.Add(1)
			client.mu.Unlock()
		}

		p := schedule(ctx, "mutation", mutationFn, variables)
		if client != nil {
			go func() {
				_, _ = p.Await(context.Background())
				client.wg.Done()
			}()
		}
		p.Then(
			func(res R) {
				settle(res, nil, len(opts))
			},
			func(err error) {
				settle(zero, err, len(opts))
			},
		)
	}

	s := getMutState()
	return MutationResult[V]{
		IsPending: s.isPending,
		IsError:   s.isError,
		Error:     s.err,
		Mutate:    mutate,
	}
}
