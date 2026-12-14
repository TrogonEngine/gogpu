// Copyright 2025 The GoGPU Authors
// SPDX-License-Identifier: MIT

package thread

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCallReturnsValue(t *testing.T) {
	th := New()
	defer th.Stop()

	got, err := th.Call(func() any { return 42 })
	if err != nil {
		t.Fatalf("Call() error = %v", err)
	}
	if got != 42 {
		t.Fatalf("Call() = %v, want 42", got)
	}
}

func TestCallVoidRuns(t *testing.T) {
	th := New()
	defer th.Stop()

	ran := false
	if err := th.CallVoid(func() { ran = true }); err != nil {
		t.Fatalf("CallVoid() error = %v", err)
	}
	if !ran {
		t.Fatal("CallVoid did not run f")
	}
}

// panicMarker is a named frame that must appear in the captured stack (#481).
func panicMarker() {
	panic("boom")
}

func TestCallRepanicPreservesOriginalStack(t *testing.T) {
	th := New()
	defer th.Stop()

	stderr := captureStderr(t, func() {
		defer func() {
			rec := recover()
			if rec == nil {
				t.Fatal("expected panic")
			}
			if rec != "boom" {
				t.Fatalf("panic value = %v, want boom", rec)
			}
		}()
		th.Call(func() any {
			panicMarker()
			return nil
		})
	})

	if !strings.Contains(stderr, "panicMarker") {
		t.Fatalf("original stack missing panicMarker;\nstderr:\n%s", stderr)
	}
	if !strings.Contains(stderr, "panic on thread: boom") {
		t.Fatalf("expected panic header in stderr;\nstderr:\n%s", stderr)
	}
}

func TestCallVoidRepanicPreservesOriginalStack(t *testing.T) {
	th := New()
	defer th.Stop()

	stderr := captureStderr(t, func() {
		defer func() {
			rec := recover()
			if rec == nil {
				t.Fatal("expected panic")
			}
			if rec != "boom" {
				t.Fatalf("panic value = %v, want boom", rec)
			}
		}()
		th.CallVoid(panicMarker)
	})

	if !strings.Contains(stderr, "panicMarker") {
		t.Fatalf("original stack missing panicMarker;\nstderr:\n%s", stderr)
	}
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	old := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = old }()

	done := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		done <- buf.String()
	}()

	fn()

	_ = w.Close()
	return <-done
}

// waitOrFail fails the test if done is not closed within a few seconds.
func waitOrFail(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s hung", what)
	}
}

// A CallVoid queued behind a busy worker must still complete when Stop
// fires before the worker gets to it. The worker used to pick randomly
// between the queue and Stop, so repeat to make a regression certain.
func TestCallVoidQueuedBeforeStopCompletes(t *testing.T) {
	for range 20 {
		testCallVoidQueuedBeforeStop(t)
	}
}

func testCallVoidQueuedBeforeStop(t *testing.T) {
	t.Helper()
	th := New()

	release := make(chan struct{})
	started := make(chan struct{})
	th.CallAsync(func() {
		close(started)
		<-release
	})
	<-started

	var ran atomic.Bool
	var callErr error
	callDone := make(chan struct{})
	go func() {
		defer close(callDone)
		callErr = th.CallVoid(func() { ran.Store(true) })
	}()

	// Wait until the call is queued behind the blocker.
	deadline := time.Now().Add(5 * time.Second)
	for len(th.funcs) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("CallVoid never queued")
		}
		time.Sleep(time.Millisecond)
	}

	th.Stop()
	close(release)

	waitOrFail(t, callDone, "CallVoid queued before Stop")
	if callErr != nil {
		t.Fatalf("CallVoid() error = %v, want nil (queued before Stop)", callErr)
	}
	if !ran.Load() {
		t.Fatal("CallVoid queued before Stop did not run f")
	}
	waitOrFail(t, th.exited, "worker exit")
}

func TestCallAfterStopReturnsErrStopped(t *testing.T) {
	th := New()
	th.Stop()

	ran := false
	got, err := th.Call(func() any { ran = true; return 1 })
	if !errors.Is(err, ErrStopped) {
		t.Fatalf("Call() error = %v, want ErrStopped", err)
	}
	if got != nil || ran {
		t.Fatalf("Call() after Stop ran f (got=%v ran=%v)", got, ran)
	}
	if err := th.CallVoid(func() { ran = true }); !errors.Is(err, ErrStopped) || ran {
		t.Fatalf("CallVoid() after Stop: err=%v ran=%v, want ErrStopped and not run", err, ran)
	}
}

// Calls racing with Stop on a full queue must not block forever.
func TestCallsDuringStopDoNotHang(t *testing.T) {
	th := New()

	release := make(chan struct{})
	started := make(chan struct{})
	th.CallAsync(func() {
		close(started)
		<-release
	})
	<-started

	// Fill the queue so later sends would block.
	for len(th.funcs) < cap(th.funcs) {
		th.CallAsync(func() {})
	}

	const callers = 8
	allDone := make(chan struct{})
	var finished atomic.Int32
	for range callers {
		go func() {
			_ = th.CallVoid(func() {})
			if finished.Add(1) == callers {
				close(allDone)
			}
		}()
	}

	th.Stop()
	asyncDone := make(chan struct{})
	go func() {
		defer close(asyncDone)
		for range 2 * cap(th.funcs) {
			th.CallAsync(func() {})
		}
	}()
	close(release)

	waitOrFail(t, allDone, "CallVoid during Stop")
	waitOrFail(t, asyncDone, "CallAsync after Stop")
	waitOrFail(t, th.exited, "worker exit")
}

// A synchronous call made from the thread itself runs inline instead of
// waiting on the loop that is executing it.
func TestNestedCallsRunInline(t *testing.T) {
	th := New()
	defer th.Stop()

	done := make(chan any, 1)
	go func() {
		got, err := th.Call(func() any {
			var inner bool
			if err := th.CallVoid(func() { inner = true }); err != nil {
				return err
			}
			v, err := th.Call(func() any { return 7 })
			if err != nil {
				return err
			}
			return [2]any{inner, v}
		})
		if err != nil {
			got = err
		}
		done <- got
	}()
	select {
	case got := <-done:
		if got != [2]any{true, 7} {
			t.Fatalf("nested calls = %v, want [true 7]", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("nested Call from the thread deadlocked")
	}
}

func TestCurrentGoroutineIDDistinct(t *testing.T) {
	id := currentGoroutineID()
	if id == 0 {
		t.Fatal("currentGoroutineID returned 0")
	}
	other := make(chan uint64)
	go func() { other <- currentGoroutineID() }()
	if o := <-other; o == id || o == 0 {
		t.Fatalf("goroutine IDs %d and %d, want distinct non-zero", id, o)
	}
}
