//go:build darwin

package darwin

import (
	"testing"
	"time"
)

// The close handler may call the window's methods: requestClose must not
// hold the window lock while it runs.
func TestRequestCloseRunsHandlerUnlocked(t *testing.T) {
	w := &Window{}
	w.onClose = func() bool { return !w.ShouldClose() }

	done := make(chan bool, 1)
	go func() { done <- w.requestClose() }()
	select {
	case ok := <-done:
		if !ok || !w.ShouldClose() {
			t.Fatalf("requestClose = %v, ShouldClose = %v; want both true", ok, w.ShouldClose())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("requestClose deadlocked calling a window method from the close handler")
	}
}

func TestRequestCloseHonoursVeto(t *testing.T) {
	w := &Window{onClose: func() bool { return false }}
	if w.requestClose() || w.ShouldClose() {
		t.Fatal("vetoed close was recorded")
	}
}
