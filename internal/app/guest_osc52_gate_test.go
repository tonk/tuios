package app

import (
	"testing"

	"github.com/tonk/tuios/internal/config"
	"github.com/tonk/tuios/internal/terminal"
)

// Guest OSC 52 (a pane setting the system clipboard) is opt-in: the default
// must drop the set so ordinary output cannot silently overwrite the user's
// clipboard, and setting allow_guest_osc52 must open the gate again. The
// gate sits in setupClipboardPassthrough, which is where both the local and
// the daemon callback registration land.
func TestGuestOSC52Gate(t *testing.T) {
	tests := []struct {
		name    string
		allowed bool
		want    string
	}{
		{name: "default drops the set", allowed: false, want: ""},
		{name: "allow_guest_osc52 forwards it", allowed: true, want: "copied by the pane"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			saved := config.AllowGuestOSC52
			config.AllowGuestOSC52 = tt.allowed
			t.Cleanup(func() { config.AllowGuestOSC52 = saved })

			m := &OS{PendingClipboardSet: make(chan string, 1)}
			win := &terminal.Window{ID: "w1"}
			m.setupClipboardPassthrough(win)
			if win.ClipboardSetFunc == nil {
				t.Fatal("ClipboardSetFunc not installed")
			}

			win.ClipboardSetFunc("copied by the pane")

			if tt.allowed {
				select {
				case got := <-m.PendingClipboardSet:
					if got != tt.want {
						t.Errorf("channel received %q, want %q", got, tt.want)
					}
				default:
					t.Fatal("gate was open but nothing reached PendingClipboardSet")
				}
				return
			}
			select {
			case got := <-m.PendingClipboardSet:
				t.Errorf("default gate let the set through: %q", got)
			default:
			}
		})
	}
}
