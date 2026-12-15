package platform

import (
	"unicode/utf8"

	"github.com/gogpu/gpucontext"
)

// Browser input translation that does not need syscall/js, kept buildable
// everywhere so it is tested on every platform.

// browserKeyText returns the character a keydown with KeyboardEvent.key
// value key types, if any. Named keys ("Enter", "ArrowLeft") are longer than
// one character. Ctrl+key and Meta+key are shortcuts; Ctrl+Alt is AltGr on
// Windows and still types.
func browserKeyText(key string, mods gpucontext.Modifiers) (rune, bool) {
	if utf8.RuneCountInString(key) != 1 {
		return 0, false
	}
	if mods&gpucontext.ModSuper != 0 {
		return 0, false
	}
	if mods&gpucontext.ModControl != 0 && mods&gpucontext.ModAlt == 0 {
		return 0, false
	}
	r, _ := utf8.DecodeRuneInString(key)
	if r < 32 || r == 127 {
		return 0, false
	}
	return r, true
}

// jsPointerButton maps PointerEvent.button to the button that changed.
// Only presses and releases carry a button.
func jsPointerButton(button int, eventType gpucontext.PointerEventType) gpucontext.Button {
	if eventType != gpucontext.PointerDown && eventType != gpucontext.PointerUp {
		return gpucontext.ButtonNone
	}
	switch button {
	case 0:
		return gpucontext.ButtonLeft
	case 1:
		return gpucontext.ButtonMiddle
	case 2:
		return gpucontext.ButtonRight
	case 3:
		return gpucontext.ButtonX1
	case 4:
		return gpucontext.ButtonX2
	case 5:
		return gpucontext.ButtonEraser
	default:
		return gpucontext.ButtonNone
	}
}

// jsPointerButtons maps PointerEvent.buttons (1 left, 2 right, 4 middle,
// 8 back, 16 forward, 32 eraser) to gpucontext.Buttons, which uses the same
// bit layout.
func jsPointerButtons(buttons int) gpucontext.Buttons {
	const all = gpucontext.ButtonsLeft | gpucontext.ButtonsRight | gpucontext.ButtonsMiddle |
		gpucontext.ButtonsX1 | gpucontext.ButtonsX2 | gpucontext.ButtonsEraser
	return gpucontext.Buttons(buttons) & all
}
