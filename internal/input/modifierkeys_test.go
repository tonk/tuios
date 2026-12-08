package input

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/tonk/tuios/internal/app"
)

// TestBareModifierKeepsPrefixOpen covers the report-all-keys case: with
// hold_window_mode on a modifier, Shift arrives as a key of its own between the
// leader and the capital, and must not close the prefix.
func TestBareModifierKeepsPrefixOpen(t *testing.T) {
	shift := tea.KeyPressMsg{Code: tea.KeyLeftShift, Mod: tea.ModShift}

	t.Run("shift keeps the prefix open, then the capital arrives", func(t *testing.T) {
		o := holdOS(t, "rightalt")
		o.PrefixActive = true

		o = feed(o, shift)
		if !o.PrefixActive {
			t.Fatal("a bare Shift closed the prefix")
		}

		o = feed(o, tea.KeyPressMsg{Code: 'S', Text: "S", Mod: tea.ModShift})
		if o.PrefixActive {
			t.Error("the capital should have been consumed by the prefix")
		}
		if !o.ShowSessionSwitcher {
			t.Error("leader then S should open the session switcher")
		}
	})

	t.Run("every modifier key is ignored while a prefix is pending", func(t *testing.T) {
		for _, code := range []rune{
			tea.KeyLeftShift, tea.KeyRightShift, tea.KeyLeftCtrl, tea.KeyRightCtrl,
			tea.KeyLeftSuper, tea.KeyRightSuper, tea.KeyLeftMeta, tea.KeyLeftHyper,
		} {
			o := holdOS(t, "rightalt")
			o.PrefixActive = true
			o = feed(o, tea.KeyPressMsg{Code: code})
			if !o.PrefixActive {
				t.Errorf("modifier %v closed the prefix", code)
			}
		}
	})

	t.Run("sub-prefix stays open too", func(t *testing.T) {
		o := holdOS(t, "rightalt")
		o.WorkspacePrefixActive = true
		o = feed(o, shift)
		if !o.WorkspacePrefixActive {
			t.Error("a bare Shift closed the workspace prefix")
		}
	})

	t.Run("an ordinary unbound key still closes the prefix", func(t *testing.T) {
		o := holdOS(t, "rightalt")
		o.PrefixActive = true
		o = feed(o, tea.KeyPressMsg{Code: '~', Text: "~"})
		if o.PrefixActive {
			t.Error("an unbound key should still dismiss the prefix")
		}
	})
}

func TestIsModifierOnlyKey(t *testing.T) {
	if !isModifierOnlyKey(tea.KeyPressMsg{Code: tea.KeyLeftShift}) {
		t.Error("left shift is a modifier-only key")
	}
	if isModifierOnlyKey(tea.KeyPressMsg{Code: 'S', Text: "S", Mod: tea.ModShift}) {
		t.Error("a shifted letter is not a modifier-only key")
	}
	if prefixPending(&app.OS{}) {
		t.Error("no prefix is pending on a fresh OS")
	}
}
