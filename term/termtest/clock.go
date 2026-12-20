package termtest

import (
	"sync"
	"time"

	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term"
)

// Clock is a manual clock for Config.Clock. After advancing it, call Flush
// to deliver due notifications on the terminal loop.
type Clock struct {
	mu      sync.Mutex
	now     time.Time
	waiting internaldom.Timeouts
}

var _ term.Clock = (*Clock)(nil)

// NewClock starts a manual clock at the specified time.
func NewClock(start time.Time) *Clock { return &Clock{now: start} }

// Now returns the last clock sample.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

// After sends one sample once the requested duration has elapsed.
func (c *Clock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	ch := make(chan time.Time, 1)
	if d <= 0 {
		ch <- c.now
	} else {
		c.waiting.Add(c.now.Add(d), func() { ch <- c.now })
	}

	return ch
}

// Advance moves time forward and releases elapsed clock waits.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(max(0, d))
	c.waiting.Drain(c.now, func(fn func()) { fn() })
}
