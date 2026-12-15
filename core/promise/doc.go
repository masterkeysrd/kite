// Package promise schedules background work and loop-local completion callbacks.
// Go and New preserve caller values and cancellation. Await blocks the calling
// goroutine and rejects loop task contexts. Use Then or Catch on a loop.
package promise
