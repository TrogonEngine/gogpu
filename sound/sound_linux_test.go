//go:build linux

package sound

import (
	"errors"
	"testing"
)

// The file fallback plays nothing for the navigation sounds. canberra must
// agree: an unmapped event used to fall through to "bell", so every focus
// change or Tab rang the bell on systems with canberra-gtk-play installed.
func TestCanberraSilentWhereFallbackIsSilent(t *testing.T) {
	for s := Click; s <= Success; s++ {
		silentFile := xdgSoundPaths(s) == nil
		silentCanberra := canberaSoundID(s) == ""
		if silentFile != silentCanberra {
			t.Errorf("%v: file fallback silent=%v, canberra silent=%v (id %q)",
				s, silentFile, silentCanberra, canberaSoundID(s))
		}
	}
}

func withPlayers(t *testing.T, installed ...string) {
	t.Helper()
	old := lookPath
	t.Cleanup(func() { lookPath = old })
	lookPath = func(name string) (string, error) {
		for _, n := range installed {
			if n == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
}

// aplay cannot decode Ogg Vorbis and plays it as raw noise, so with only
// aplay installed an .oga theme file is not played at all.
func TestPlayerCommand_AplayOnlyForFormatsItReads(t *testing.T) {
	withPlayers(t, "aplay")
	if p, ok := playerCommand("/usr/share/sounds/freedesktop/stereo/bell.oga"); ok {
		t.Errorf("playerCommand(.oga) = %q, want no player", p)
	}
	if p, ok := playerCommand("/tmp/beep.WAV"); !ok || p != "aplay" {
		t.Errorf("playerCommand(.WAV) = %q, %v, want aplay", p, ok)
	}

	withPlayers(t, "pw-play", "aplay")
	if p, ok := playerCommand("/x/bell.oga"); !ok || p != "pw-play" {
		t.Errorf("playerCommand(.oga) = %q, %v, want pw-play", p, ok)
	}
}
