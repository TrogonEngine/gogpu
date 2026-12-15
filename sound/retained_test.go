package sound

import (
	"reflect"
	"testing"
)

func TestReleaseFinished_ReleasesOnlyStoppedSounds(t *testing.T) {
	playing := map[uintptr]bool{2: true, 4: true}
	var released []uintptr
	held := releaseFinished([]uintptr{1, 2, 3, 4}, func(s uintptr) bool { return playing[s] },
		func(s uintptr) { released = append(released, s) })

	if !reflect.DeepEqual(held, []uintptr{2, 4}) {
		t.Errorf("held = %v, want [2 4]", held)
	}
	if !reflect.DeepEqual(released, []uintptr{1, 3}) {
		t.Errorf("released = %v, want [1 3]", released)
	}
}
