//go:build linux

package wayland

import (
	"fmt"
	"reflect"
	"runtime"
	"testing"
	"unsafe"
)

type recordTextInput struct{ got []string }

func (r *recordTextInput) TextInputEnter(s uintptr) { r.got = append(r.got, fmt.Sprint("enter ", s)) }
func (r *recordTextInput) TextInputLeave(s uintptr) { r.got = append(r.got, fmt.Sprint("leave ", s)) }
func (r *recordTextInput) TextInputPreedit(text string, b, e int32) {
	r.got = append(r.got, fmt.Sprintf("preedit %q %d %d", text, b, e))
}
func (r *recordTextInput) TextInputCommit(text string) {
	r.got = append(r.got, fmt.Sprintf("commit %q", text))
}
func (r *recordTextInput) TextInputDeleteSurrounding(b, a uint32) {
	r.got = append(r.got, fmt.Sprintf("delete %d %d", b, a))
}
func (r *recordTextInput) TextInputDone(serial uint32) {
	r.got = append(r.got, fmt.Sprint("done ", serial))
}

// cString returns a pinned NUL-terminated copy of s and its address.
func cString(t *testing.T, s string) uintptr {
	t.Helper()
	buf := append([]byte(s), 0)
	var p runtime.Pinner
	p.Pin(&buf[0])
	t.Cleanup(p.Unpin)
	return uintptr(unsafe.Pointer(&buf[0]))
}

func TestTextInputCallbacks(t *testing.T) {
	initTextInputInterfaces()
	if textInputInterfaces.textInput.EventCount != 6 || textInputInterfaces.textInput.MethodCount != 8 {
		t.Fatal("zwp_text_input_v3 descriptor")
	}
	for i, cb := range textInputListener {
		if cb == 0 {
			t.Fatalf("listener %d not created", i)
		}
	}

	const obj = 0xbeef
	rec := &recordTextInput{}
	h := &LibwaylandHandle{textInputHandler: rec}
	textInputHandlesMu.Lock()
	textInputHandles[obj] = h
	textInputHandlesMu.Unlock()
	t.Cleanup(func() {
		textInputHandlesMu.Lock()
		delete(textInputHandles, obj)
		textInputHandlesMu.Unlock()
	})

	minus1 := uintptr(uint32(0xffffffff))
	textInputEnterCb(0, obj, 7)
	textInputPreeditCb(0, obj, cString(t, "給水"), 0, 6)
	textInputPreeditCb(0, obj, 0, minus1, minus1)
	textInputCommitCb(0, obj, cString(t, "ポンプ"))
	textInputDeleteCb(0, obj, 3, 1)
	textInputDoneCb(0, obj, 2)
	textInputLeaveCb(0, obj, 7)
	// Events for an unknown object are dropped.
	textInputEnterCb(0, 1, 7)
	textInputLeaveCb(0, 1, 7)
	textInputPreeditCb(0, 1, 0, 0, 0)
	textInputCommitCb(0, 1, 0)
	textInputDeleteCb(0, 1, 0, 0)
	textInputDoneCb(0, 1, 0)

	want := []string{"enter 7", `preedit "給水" 0 6`, `preedit "" -1 -1`, `commit "ポンプ"`, "delete 3 1", "done 2", "leave 7"}
	if !reflect.DeepEqual(rec.got, want) {
		t.Fatalf("got %q\nwant %q", rec.got, want)
	}
}

func TestCStrToStringMax(t *testing.T) {
	if cstrToStringMax(0, 10) != "" {
		t.Fatal("nil string")
	}
	p := cString(t, "abcdef")
	if got := cstrToStringMax(p, 10); got != "abcdef" {
		t.Fatalf("got %q", got)
	}
	if got := cstrToStringMax(p, 3); got != "abc" {
		t.Fatalf("limited: got %q", got)
	}
}

func TestTextInputWithoutObject(t *testing.T) {
	h := &LibwaylandHandle{}
	if err := h.SetupTextInput(1, 1, &recordTextInput{}); err == nil {
		t.Fatal("setup without a seat succeeded")
	}
	if h.HasTextInput() {
		t.Fatal("text input without setup")
	}
	// Requests without a zwp_text_input_v3 are no-ops.
	h.TextInputEnable()
	h.TextInputDisable()
	h.TextInputSetSurrounding("a", 1, 1)
	h.TextInputSetChangeCause(1)
	h.TextInputSetContentType(0, 0)
	h.TextInputSetCursorRectangle(0, 0, 1, 1)
	h.TextInputCommit()
	h.DestroyTextInput()
}
