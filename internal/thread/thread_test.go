// Copyright 2025 The GoGPU Authors
// SPDX-License-Identifier: MIT

package thread

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCallReturnsValue(t *testing.T) {
	th := New()
	defer th.Stop()

	got := th.Call(func() any { return 42 })
	if got != 42 {
		t.Fatalf("Call() = %v, want 42", got)
	}
}

func TestCallVoidRuns(t *testing.T) {
	th := New()
	defer th.Stop()

	ran := false
	th.CallVoid(func() { ran = true })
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

// A synchronous call made from the thread itself runs inline instead of
// waiting on the loop that is executing it.
func TestNestedCallsRunInline(t *testing.T) {
	th := New()
	defer th.Stop()

	done := make(chan any, 1)
	go func() {
		done <- th.Call(func() any {
			var inner bool
			th.CallVoid(func() { inner = true })
			v := th.Call(func() any { return 7 })
			return [2]any{inner, v}
		})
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
