//go:build linux

package wayland

import "testing"

// TestDataSourceDeclaresAllV3Events guards against a wl_data_source bound at
// v3 receiving an event its interface does not declare: libwayland treats
// that as a fatal display error and the window closes.
func TestDataSourceDeclaresAllV3Events(t *testing.T) {
	initClipboardInterfaces()
	src := clipboardInterfaces.source
	if src.Version != 3 {
		t.Fatalf("wl_data_source version = %d, want 3", src.Version)
	}
	want := []struct{ name, sig string }{
		{"target", "?s"},
		{"send", "sh"},
		{"cancelled", ""}, //nolint:misspell // Wayland protocol event name
		{"dnd_drop_performed", "3"},
		{"dnd_finished", "3"},
		{"action", "3u"},
	}
	if int(src.EventCount) != len(want) {
		t.Fatalf("wl_data_source EventCount = %d, want %d", src.EventCount, len(want))
	}
	for i, w := range want {
		ev := clipboardInterfaces.sourceEvents[i]
		if got := cstrToString(ev.Name); got != w.name {
			t.Errorf("event %d name = %q, want %q", i, got, w.name)
		}
		if got := cstrToString(ev.Signature); got != w.sig {
			t.Errorf("event %d signature = %q, want %q", i, got, w.sig)
		}
	}
	if got := cstrToString(clipboardInterfaces.sourceMethods[2].Name); got != "set_actions" {
		t.Errorf("method 2 = %q, want set_actions", got)
	}
}

// TestDataSourceListenersFillEverySlot checks that no declared event has a
// NULL listener slot, which libwayland aborts on.
func TestDataSourceListenersFillEverySlot(t *testing.T) {
	initClipboardInterfaces()
	initClipboardListeners()
	initDragSourceListeners()
	n := int(clipboardInterfaces.source.EventCount)
	if len(dataSourceListener) < n || len(dragSourceListener) < n {
		t.Fatalf("listener arrays shorter than the %d declared events", n)
	}
	for i := range n {
		if dataSourceListener[i] == 0 {
			t.Errorf("clipboard source listener slot %d is NULL", i)
		}
		if dragSourceListener[i] == 0 {
			t.Errorf("drag source listener slot %d is NULL", i)
		}
	}
}

func TestDragSourceFinishedReportsAction(t *testing.T) {
	for _, tc := range []struct {
		action uintptr
		want   int
	}{{dndActionCopy, 1}, {dndActionMove, 2}} {
		got := -1
		activeDragSource.mu.Lock()
		activeDragSource.done = func(r int) { got = r }
		activeDragSource.completed = false
		activeDragSource.mu.Unlock()

		dragSourceActionCb(0, 0, tc.action)
		dragSourceFinishedCb(0, 0) // no handle registered: nothing to destroy

		if got != tc.want {
			t.Errorf("action %d: done(%d), want done(%d)", tc.action, got, tc.want)
		}
		if !activeDragSource.completed {
			t.Errorf("action %d: drag not marked completed", tc.action)
		}
	}
}
