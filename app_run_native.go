//go:build !(js && wasm)

package gogpu

// runMainLoop runs the blocking native platform loop. Browser/WASM replaces
// this with a requestAnimationFrame-driven implementation.
//
// A window close request reaches the loop as an EventClose, which runs the
// window's close handler; windowCloseEvent ends the loop through running
// when the handler accepts and no window is left. The platform's
// ShouldClose flag is not consulted: it is set before the handler runs, so
// it would end the loop even when the handler vetoed the close.
func (a *App) runMainLoop() {
	for a.running.Load() && a.deviceLostErr == nil {
		a.runFrame()
	}
}
