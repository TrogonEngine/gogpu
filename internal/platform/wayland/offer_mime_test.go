//go:build linux

package wayland

import (
	"runtime"
	"testing"
	"unsafe"
)

// Each offer keeps its own MIME types: a file drag over the window must not
// change whether the clipboard is thought to hold text.
func TestOfferMIMEsArePerOffer(t *testing.T) {
	h := &LibwaylandHandle{offerMIMEs: map[uintptr]offerMIMEs{}}
	previous := clipboardCallbackHandle
	clipboardCallbackHandle = h
	t.Cleanup(func() { clipboardCallbackHandle = previous })

	advertise := func(offer uintptr, mime string) {
		// cstrToString may look up to 1 KiB ahead, as C strings allow.
		b := make([]byte, 2048)
		copy(b, mime)
		var pinner runtime.Pinner
		pinner.Pin(&b[0])
		defer pinner.Unpin()
		dataOfferOfferCb(0, offer, uintptr(unsafe.Pointer(&b[0])))
	}

	const clip, drag = uintptr(0x10), uintptr(0x20)
	h.offerMIMEs[clip] = offerMIMEs{}
	advertise(clip, "text/plain;charset=utf-8")
	dataDeviceSelectionCb(0, 0, clip)

	h.offerMIMEs[drag] = offerMIMEs{}
	advertise(drag, "text/uri-list")

	if !h.clipboardOfferHasText {
		t.Error("a drag offer cleared the clipboard's text flag")
	}
	if got := h.takeOfferMIMEs(drag); !got.uriList || got.text {
		t.Errorf("drag offer MIMEs = %+v, want uri-list only", got)
	}
	if len(h.offerMIMEs) != 0 {
		t.Errorf("claimed offers left behind: %v", h.offerMIMEs)
	}
	advertise(clip, "text/uri-list") // late event for a claimed offer: ignored
	if len(h.offerMIMEs) != 0 {
		t.Error("a claimed offer was recorded again")
	}
}

// set_selection must carry the serial of the latest user input; a key press
// after the pointer entered wins over the enter serial.
func TestSelectionSerialFollowsLatestInput(t *testing.T) {
	h := &LibwaylandHandle{pointerEnterSerial: 3}
	if got := h.selectionSerial(); got != 3 {
		t.Fatalf("before input: serial = %d, want the enter serial 3", got)
	}
	previous := inputCallbackHandle
	inputCallbackHandle = h
	t.Cleanup(func() { inputCallbackHandle = previous })

	inputKeyboardKeyCb(0, 0, 9, 0, 30, 1)
	if got := h.selectionSerial(); got != 9 {
		t.Fatalf("after key press: serial = %d, want 9", got)
	}
	inputPointerButtonCb(0, 0, 12, 0, 0x110, 1)
	if got := h.selectionSerial(); got != 12 {
		t.Fatalf("after button press: serial = %d, want 12", got)
	}
}
