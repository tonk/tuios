package input

import (
	tea "charm.land/bubbletea/v2"

	"github.com/tonk/tuios/internal/app"
)

// isModifierOnlyKey reports whether msg is a modifier key struck on its own
// (Shift, Alt, Ctrl, ...). A terminal reports these as keys of their own only
// under the Kitty protocol's report-all-keys flag, which tuios turns on when
// hold_window_mode is bound to a modifier.
func isModifierOnlyKey(msg tea.KeyPressMsg) bool {
	switch msg.Code {
	case tea.KeyLeftShift, tea.KeyRightShift,
		tea.KeyLeftAlt, tea.KeyRightAlt,
		tea.KeyLeftCtrl, tea.KeyRightCtrl,
		tea.KeyLeftSuper, tea.KeyRightSuper,
		tea.KeyLeftMeta, tea.KeyRightMeta,
		tea.KeyLeftHyper, tea.KeyRightHyper,
		tea.KeyIsoLevel3Shift, tea.KeyIsoLevel5Shift:
		return true
	}
	return false
}

// prefixPending reports whether a prefix chord (the leader or one of its
// sub-menus) is waiting for its next key.
func prefixPending(o *app.OS) bool {
	return o.PrefixActive || o.WorkspacePrefixActive || o.MinimizePrefixActive ||
		o.TilingPrefixActive || o.DebugPrefixActive || o.TapePrefixActive ||
		o.LayoutPrefixActive
}
