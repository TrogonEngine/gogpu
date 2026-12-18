package sound

// releaseFinished keeps the sounds that are still playing and releases the
// rest, reusing the slice. A sound started with PlayFile holds a reference
// for as long as it plays; this drops it once playback has ended, so the
// number of held sounds stays at the number playing at the same time.
func releaseFinished(held []uintptr, playing func(uintptr) bool, release func(uintptr)) []uintptr {
	kept := held[:0]
	for _, s := range held {
		if playing(s) {
			kept = append(kept, s)
			continue
		}
		release(s)
	}
	clear(held[len(kept):])
	return kept
}
