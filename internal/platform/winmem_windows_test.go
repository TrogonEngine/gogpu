//go:build windows

package platform

import (
	"testing"
	"unsafe"
)

// outsideGoHeap returns a zeroed T in memory the Go heap does not own, freed
// when the test ends. Window messages and COM calls receive their structs as
// a uintptr. Windows passes its own memory there; a test that passed a Go
// address would trip checkptr under -race when the code turns it back into a
// pointer.
func outsideGoHeap[T any](t *testing.T) *T {
	t.Helper()
	var zero T
	mem := newComObject(unsafe.Sizeof(zero))
	if mem == nil {
		t.Fatal("GlobalAlloc failed")
	}
	t.Cleanup(func() { freeComObject(uintptr(mem)) })
	return (*T)(mem)
}
