package app

import (
	"testing"

	"charm.land/lipgloss/v2"
)

func TestRenderShowkeysScale(t *testing.T) {
	keys := []KeyEvent{{Key: "a", Count: 1}, {Key: "b", Modifiers: []string{"Ctrl"}, Count: 1}}
	normal := renderShowkeysFrom(keys, 1)
	big := renderShowkeysFrom(keys, 2)
	if h := lipgloss.Height(normal); h != 1 {
		t.Errorf("normal height = %d, want 1", h)
	}
	if h := lipgloss.Height(big); h != 3 {
		t.Errorf("scale 2 height = %d, want 3", h)
	}
	if lipgloss.Width(big) <= lipgloss.Width(normal) {
		t.Errorf("scale 2 width %d not wider than %d", lipgloss.Width(big), lipgloss.Width(normal))
	}
}
