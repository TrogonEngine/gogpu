// Copyright 2025 The GoGPU Authors
// SPDX-License-Identifier: MIT

// Package thread provides thread abstraction for GPU operations.
// Based on Ebiten's thread architecture for professional responsiveness.
//
// Architecture:
//   - Main thread: Window events, user input (must be OS main thread on Windows/macOS)
//   - Render thread: All GPU operations (device, swapchain, commands)
//
// This separation ensures window responsiveness during heavy GPU operations
// like swapchain recreation, which requires vkDeviceWaitIdle.
package thread

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync/atomic"
)

// ErrStopped is returned by Call and CallVoid when the thread was stopped
// before f could run. f did not run.
var ErrStopped = errors.New("thread: stopped")

// Thread represents a dedicated OS thread for specific operations.
// All function calls are serialized and executed on the same thread.
type Thread struct {
	funcs   chan func()
	done    chan struct{} // closed by Stop
	exited  chan struct{} // closed by the worker after draining funcs
	running atomic.Bool
	goid    uint64 // ID of the goroutine that runs funcs, set before New returns
}

// currentGoroutineID returns the ID of the calling goroutine, read from the
// header line of its stack trace ("goroutine N [...").
func currentGoroutineID() uint64 {
	var buf [64]byte
	b := buf[:runtime.Stack(buf[:], false)]
	b = bytes.TrimPrefix(b, []byte("goroutine "))
	if i := bytes.IndexByte(b, ' '); i > 0 {
		b = b[:i]
	}
	id, _ := strconv.ParseUint(string(b), 10, 64)
	return id
}

// onThread reports whether the caller is the thread's own goroutine. A
// synchronous call from there must run inline: queuing it would wait on
// the very loop that is executing the caller.
func (t *Thread) onThread() bool {
	return t.goid != 0 && currentGoroutineID() == t.goid
}

// New creates a new thread and starts it.
// The thread is locked to an OS thread (runtime.LockOSThread).
func New() *Thread {
	t := &Thread{
		funcs:  make(chan func(), 16), // Buffered for async calls
		done:   make(chan struct{}),
		exited: make(chan struct{}),
	}
	t.running.Store(true)

	ready := make(chan struct{})

	go func() {
		// Lock this goroutine to an OS thread.
		// Critical for Vulkan/OpenGL context operations.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		t.goid = currentGoroutineID()
		close(ready) // Signal that thread is ready

		for {
			select {
			case f := <-t.funcs:
				f()
			case <-t.done:
				t.drain()
				return
			}
		}
	}()

	<-ready // Wait for thread to be ready
	return t
}

// threadResult carries a value or a panic across a goroutine boundary.
// stack holds the original panic stack captured at recover time so re-panic
// on the caller does not lose the true failure site (#481).
type threadResult struct {
	val   any
	panic any
	stack []byte
}

// recoverResult captures panic value and stack from the worker goroutine.
func recoverResult(r *threadResult) {
	if p := recover(); p != nil {
		buf := make([]byte, 64<<10)
		buf = buf[:runtime.Stack(buf, false)]
		r.panic = p
		r.stack = buf
	}
}

// rethrowPanic prints the original stack (from the worker) then re-panics
// with the original value so callers still see both traces.
func rethrowPanic(r threadResult) {
	if r.panic == nil {
		return
	}
	fmt.Fprintf(os.Stderr, "panic on thread: %v\n%s\n", r.panic, r.stack)
	panic(r.panic)
}

// drain runs every func already queued when Stop fired, then marks the
// worker as exited. Callers still waiting on a func that never got queued
// see exited and return ErrStopped.
func (t *Thread) drain() {
	defer close(t.exited)
	for {
		select {
		case f := <-t.funcs:
			f()
		default:
			return
		}
	}
}

// submit queues wrapped and waits for its result. It returns ErrStopped if
// the thread stops before wrapped runs.
//
// Called from the thread's own goroutine, wrapped runs inline: queuing it
// would wait on the very loop that is executing the caller. That holds
// during the drain after Stop as well.
func (t *Thread) submit(wrapped func(chan<- threadResult)) (threadResult, error) {
	res := make(chan threadResult, 1)
	if t.onThread() {
		wrapped(res)
		return <-res, nil
	}
	if !t.running.Load() {
		return threadResult{}, ErrStopped
	}

	select {
	case t.funcs <- func() { wrapped(res) }:
	case <-t.done:
		return threadResult{}, ErrStopped
	}

	select {
	case r := <-res:
		return r, nil
	case <-t.exited:
		// The worker drains funcs before closing exited, so a result
		// produced during the drain is already in res.
		select {
		case r := <-res:
			return r, nil
		default:
			return threadResult{}, ErrStopped
		}
	}
}

// Call executes f on the thread and waits for completion.
// Returns the result from f. Any panic from f is re-panicked on the caller.
// Returns ErrStopped, without running f, if the thread is stopped.
func (t *Thread) Call(f func() any) (any, error) {
	r, err := t.submit(func(res chan<- threadResult) {
		var r threadResult
		func() {
			defer recoverResult(&r)
			r.val = f()
		}()
		res <- r
	})
	if err != nil {
		return nil, err
	}
	rethrowPanic(r)
	return r.val, nil
}

// CallVoid executes f on the thread and waits for completion.
// Any panic from f is re-panicked on the caller.
// Returns ErrStopped, without running f, if the thread is stopped.
func (t *Thread) CallVoid(f func()) error {
	r, err := t.submit(func(res chan<- threadResult) {
		var r threadResult
		func() {
			defer recoverResult(&r)
			f()
		}()
		res <- r
	})
	if err != nil {
		return err
	}
	rethrowPanic(r)
	return nil
}

// CallAsync executes f on the thread without waiting.
// Use for fire-and-forget operations. After Stop, f is dropped.
func (t *Thread) CallAsync(f func()) {
	if !t.running.Load() {
		return
	}

	select {
	case t.funcs <- f:
	case <-t.done:
	default:
		// Channel full - execute synchronously to avoid deadlock
		_ = t.CallVoid(f)
	}
}

// Stop stops the thread. Funcs already queued still run before the worker
// exits; Stop does not wait for them.
func (t *Thread) Stop() {
	if t.running.Swap(false) {
		close(t.done)
	}
}

// IsRunning returns true if the thread is running.
func (t *Thread) IsRunning() bool {
	return t.running.Load()
}
