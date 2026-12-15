//go:build linux

package wayland

import (
	"runtime"
	"testing"
	"unsafe"
)

// The maximized and fullscreen states reach the platform with every
// configure, client-side decorations or not.
func TestToplevelConfigureReportsStates(t *testing.T) {
	type got struct{ maximized, fullscreen bool }
	var states []got
	var configured int
	h := &LibwaylandHandle{inputCallbacks: &InputCallbacks{
		OnToplevelState: func(m, f bool) { states = append(states, got{m, f}) },
		OnConfigure:     func(int32, int32, bool) { configured++ },
	}}
	const toplevel = uintptr(0x1234)
	toplevelHandlesMu.Lock()
	toplevelHandles[toplevel] = h
	toplevelHandlesMu.Unlock()
	t.Cleanup(func() {
		toplevelHandlesMu.Lock()
		delete(toplevelHandles, toplevel)
		toplevelHandlesMu.Unlock()
	})

	configure := func(vals ...uint32) {
		var pinner runtime.Pinner
		defer pinner.Unpin()
		arr := &struct {
			size, alloc uint64
			data        unsafe.Pointer
		}{size: uint64(4 * len(vals))}
		if len(vals) > 0 {
			pinner.Pin(&vals[0])
			arr.data = unsafe.Pointer(&vals[0])
		}
		pinner.Pin(arr)
		inputToplevelConfigureCb(0, toplevel, 800, 600, uintptr(unsafe.Pointer(arr)))
	}
	configure(1, 4) // maximized, activated
	configure(2)    // fullscreen
	configure()

	want := []got{{true, false}, {false, true}, {false, false}}
	if len(states) != len(want) || configured != 3 {
		t.Fatalf("states = %v, configures = %d", states, configured)
	}
	for i := range want {
		if states[i] != want[i] {
			t.Errorf("configure %d: state = %+v, want %+v", i, states[i], want[i])
		}
	}
}
