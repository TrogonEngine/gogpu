package gogpu

import "sync/atomic"

// Invalidator provides goroutine-safe redraw request coalescing.
//
// Uses a buffered channel (capacity 1) as a lock-free coalescing signal.
// Multiple concurrent Invalidate() calls produce exactly one wakeup.
// This follows the Gio pattern for cross-goroutine invalidation.
type Invalidator struct {
	ch     chan struct{}
	wakeup atomic.Pointer[func()]
}

func newInvalidator(wakeup func()) *Invalidator {
	inv := &Invalidator{ch: make(chan struct{}, 1)}
	inv.setWakeup(wakeup)
	return inv
}

// setWakeup sets the function that unblocks the event loop. Safe to call
// while other goroutines Invalidate.
func (inv *Invalidator) setWakeup(wakeup func()) {
	if wakeup == nil {
		inv.wakeup.Store(nil)
		return
	}
	inv.wakeup.Store(&wakeup)
}

// Invalidate requests a redraw. Safe to call from any goroutine.
// Multiple concurrent calls coalesce into a single redraw.
// WakeUp is always called so the main thread unblocks from WaitEvents
// even when the signal was already pending (PTY output during idle).
func (inv *Invalidator) Invalidate() {
	select {
	case inv.ch <- struct{}{}:
	default:
	}
	if wakeup := inv.wakeup.Load(); wakeup != nil {
		(*wakeup)()
	}
}

// Consume drains the pending redraw signal.
// Returns true if a redraw was requested since the last Consume call.
// Called from the main thread in the event loop.
func (inv *Invalidator) Consume() bool {
	select {
	case <-inv.ch:
		return true
	default:
		return false
	}
}
