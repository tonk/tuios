package app

import "testing"

// TestToggleTilingOffRestoresGeometry checks that switching tiling off hands
// every pane back the rectangle and zoom state it had before tiling was on, and
// that the windows keep their order (and so their numbers).
func TestToggleTilingOffRestoresGeometry(t *testing.T) {
	m := twoWorkspaceOS(t, false)
	m.ToggleAutoTiling() // off
	if m.AutoTiling {
		t.Fatal("tiling should be off")
	}

	type geo struct {
		x, y, w, h int
		zoomed     bool
	}
	// Two panes, each filling the screen, the second one zoomed.
	m.Windows[0].X, m.Windows[0].Y, m.Windows[0].Width, m.Windows[0].Height = 0, 0, 120, 38
	m.Windows[1].X, m.Windows[1].Y, m.Windows[1].Width, m.Windows[1].Height = 3, 2, 100, 30
	m.Windows[1].Zoomed = true
	before := make([]geo, 2)
	ids := make([]string, 2)
	for i := range before {
		w := m.Windows[i]
		before[i] = geo{w.X, w.Y, w.Width, w.Height, w.Zoomed}
		ids[i] = w.ID
	}

	m.ToggleAutoTiling() // on: panes are tiled side by side
	if m.Windows[0].Width == before[0].w && m.Windows[0].Height == before[0].h {
		t.Fatal("tiling did not rearrange the panes")
	}
	m.ToggleAutoTiling() // off again

	for i := range before {
		w := m.Windows[i]
		got := geo{w.X, w.Y, w.Width, w.Height, w.Zoomed}
		if got != before[i] {
			t.Errorf("window %d: got %+v, want %+v", i, got, before[i])
		}
		if w.ID != ids[i] {
			t.Errorf("window order changed at %d", i)
		}
		if w.HasPreTile {
			t.Errorf("window %d still holds pre-tile geometry", i)
		}
	}
}
