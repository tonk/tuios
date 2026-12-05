package input

import (
	"fmt"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/tonk/tuios/internal/app"
	"github.com/tonk/tuios/internal/config"
	"github.com/tonk/tuios/internal/hooks"
	"github.com/tonk/tuios/internal/terminal"
	"github.com/tonk/tuios/internal/theme"
)

// The prefix chords used to be two hand-written switch statements over literal
// key strings, one for terminal mode and one for window-management mode, which
// meant the six prefix sections of config.toml (prefix_mode, window_prefix,
// minimize_prefix, workspace_prefix, debug_prefix, tape_prefix) and the
// terminal_mode section were parsed, validated, written into every user's
// config, and then never consulted. Rebinding a prefix key did nothing.
//
// Everything below is registered in the same dispatcher as the
// window-management actions and reached through the registry lookups, so a
// rebind in config.toml is the binding. The handlers cover both modes; where
// the two switches used to differ (cache invalidation, leaving terminal mode
// when the last window closes) the handler branches on o.Mode instead of
// existing twice.

// registerPrefixHandlers registers the handlers for every action reachable
// through a prefix chord.
func (d *ActionDispatcher) registerPrefixHandlers() {
	// Main prefix (leader, ...)
	d.Register("prefix_new_window", handlePrefixNewWindow)
	d.Register("prefix_close_window", handlePrefixCloseWindow)
	d.Register("prefix_rename_window", handlePrefixRenameWindow)
	d.Register("prefix_settings", handlePrefixSettings)
	d.Register("prefix_about", handlePrefixAbout)
	d.Register("prefix_next_window", handlePrefixNextWindow)
	d.Register("prefix_prev_window", handlePrefixPrevWindow)
	for i := range 10 {
		d.Register("prefix_select_"+string(rune('0'+i)), makePrefixSelectHandler(i))
	}
	d.Register("prefix_toggle_tiling", handlePrefixToggleTiling)
	d.Register("prefix_fullscreen", handlePrefixFullscreen)
	d.Register("prefix_split_horizontal", handlePrefixSplitHorizontal)
	d.Register("prefix_split_vertical", handlePrefixSplitVertical)
	d.Register("prefix_rotate_split", handlePrefixRotateSplit)
	d.Register("prefix_equalize_splits", handlePrefixEqualizeSplits)
	d.Register("prefix_selection", handlePrefixSelection)
	d.Register("prefix_scrollback", handlePrefixScrollback)
	d.Register("prefix_help", handlePrefixHelp)
	d.Register("prefix_command_palette", handlePrefixCommandPalette)
	d.Register("prefix_toggle_sidebar", handlePrefixToggleSidebar)
	d.Register("prefix_toggle_mouse", handlePrefixToggleMouse)
	d.Register("prefix_toggle_focus_follows_mouse", handlePrefixToggleFocusFollowsMouse)
	d.Register("prefix_session_switcher", handlePrefixSessionSwitcher)
	d.Register("prefix_workspace_switcher", handlePrefixWorkspaceSwitcher)
	d.Register("prefix_explore", handleToggleFocusSidebar)
	d.Register("prefix_jump_notif", handlePrefixJumpNotif)
	d.Register("prefix_detach", handlePrefixDetach)
	d.Register("prefix_close_session", handlePrefixCloseSession)
	d.Register("prefix_exit_mode", handlePrefixExitMode)
	d.Register("prefix_quit", handlePrefixQuit)

	// Sub-prefixes: each keeps the prefix active so the which-key overlay stays
	// up for the second key.
	d.Register("prefix_workspace", makeSubPrefixHandler(func(o *app.OS) { o.WorkspacePrefixActive = true }))
	d.Register("prefix_minimize", makeSubPrefixHandler(func(o *app.OS) { o.MinimizePrefixActive = true }))
	d.Register("prefix_window", makeSubPrefixHandler(func(o *app.OS) { o.TilingPrefixActive = true }))
	d.Register("prefix_debug", makeSubPrefixHandler(func(o *app.OS) { o.DebugPrefixActive = true }))
	d.Register("prefix_tape", makeSubPrefixHandler(func(o *app.OS) { o.TapePrefixActive = true }))
	d.Register("prefix_layout", makeSubPrefixHandler(func(o *app.OS) { o.LayoutPrefixActive = true }))

	// Window prefix (leader, t, ...)
	d.Register("window_prefix_new", handlePrefixNewWindow)
	d.Register("window_prefix_close", handlePrefixCloseWindow)
	d.Register("window_prefix_rename", handleWindowPrefixRename)
	d.Register("window_prefix_next", handlePrefixNextWindow)
	d.Register("window_prefix_prev", handlePrefixPrevWindow)
	d.Register("window_prefix_tiling", handleToggleTiling)
	d.Register("window_prefix_cancel", handlePrefixCancel)

	// Minimize prefix (leader, m, ...)
	d.Register("minimize_prefix_focused", handleMinimizeFocused)
	for i := 1; i <= config.NumberedSlots; i++ {
		d.Register("minimize_prefix_restore_"+strconv.Itoa(i), makeRestoreMinimizedByPositionHandler(i))
	}
	d.Register("minimize_prefix_restore_all", handleRestoreAll)
	d.Register("minimize_prefix_cancel", handlePrefixCancel)

	// Workspace prefix (leader, w, ...)
	for i := 1; i <= 9; i++ {
		d.Register("workspace_prefix_switch_"+string(rune('0'+i)), makeSwitchWorkspaceHandler(i))
		d.Register("workspace_prefix_move_"+string(rune('0'+i)), makeMoveAndFollowHandler(i))
	}
	d.Register("workspace_prefix_rename", handleWorkspaceRename)
	d.Register("workspace_pill_switch", handleWorkspacePillSwitch)
	d.Register("workspace_prefix_cancel", handlePrefixCancel)

	// Debug prefix (leader, D, ...)
	d.Register("debug_prefix_logs", handleDebugLogs)
	d.Register("debug_prefix_cache", handleDebugCache)
	d.Register("debug_prefix_showkeys", handleDebugShowkeys)
	d.Register("debug_prefix_showkeys_scale", handleDebugShowkeysScale)
	d.Register("debug_prefix_showkeys_position", handleDebugShowkeysPosition)
	d.Register("debug_prefix_animations", handleDebugAnimations)
	d.Register("debug_prefix_reload_theme", handleDebugReloadTheme)
	d.Register("debug_prefix_cancel", handlePrefixCancel)

	// Tape prefix (leader, T, ...)
	d.Register("tape_prefix_manager", handleToggleTapeManager)
	d.Register("tape_prefix_review", handleTapeReview)
	d.Register("tape_prefix_record", handleTapeRecord)
	d.Register("tape_prefix_stop", handleTapeStop)
	d.Register("tape_prefix_cancel", handlePrefixCancel)

	// Terminal mode direct binds (no prefix)
	d.Register("terminal_next_window", handleTerminalNextWindow)
	d.Register("terminal_prev_window", handleTerminalPrevWindow)
	d.Register("terminal_exit_mode", handleTerminalExitMode)
	d.Register("terminal_focus_left", handleTerminalFocusDirection("left"))
	d.Register("terminal_focus_right", handleTerminalFocusDirection("right"))
	d.Register("terminal_focus_up", handleTerminalFocusDirection("up"))
	d.Register("terminal_focus_down", handleTerminalFocusDirection("down"))
	d.Register(actionTerminalScrollUp, handleTerminalScrollUp)
	d.Register(actionTerminalScrollDown, handleTerminalScrollDown)
	d.Register(actionTerminalScrollPageUp, handleTerminalScrollPageUp)
	d.Register(actionTerminalScrollPageDown, handleTerminalScrollPageDown)
	d.Register("toggle_sidebar", handlePrefixToggleSidebar)
	d.Register("toggle_mouse", handlePrefixToggleMouse)
}

// Scrollback actions bound directly in terminal mode: the keyboard spelling of
// the wheel, one line (terminal_scroll_up/down) or a full pane height
// (terminal_scroll_page_up/down) at a time. Named as constants rather than
// bare strings because keyboard_terminal.go has to recognize them by name to
// dispatch them ahead of the copy-mode key handler (see the comment there).
const (
	actionTerminalScrollUp       = "terminal_scroll_up"
	actionTerminalScrollDown     = "terminal_scroll_down"
	actionTerminalScrollPageUp   = "terminal_scroll_page_up"
	actionTerminalScrollPageDown = "terminal_scroll_page_down"
)

// scrollTerminalBack scrolls a pane's viewport back by lines, entering
// implicit copy mode first if it is not already active.
func scrollTerminalBack(win *terminal.Window, lines int) {
	if win == nil {
		return
	}
	if !win.InCopyMode() && win.ScrollbackLenSync() > 0 {
		win.EnterCopyModeImplicit()
	}
	scrollCopyModeUpBy(win, lines)
}

// scrollTerminalForward scrolls a pane's viewport forward by lines and leaves
// implicit copy mode once it reaches the live screen. A no-op outside copy
// mode: there is nothing "forward" of live output to scroll to.
func scrollTerminalForward(win *terminal.Window, lines int) {
	if win == nil || !win.InCopyMode() {
		return
	}
	scrollCopyModeDownBy(win, lines)
	leaveCopyModeAtBottom(win)
}

func handleTerminalScrollUp(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	scrollTerminalBack(o.GetFocusedWindow(), 1)
	return o, nil
}

func handleTerminalScrollDown(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	scrollTerminalForward(o.GetFocusedWindow(), 1)
	return o, nil
}

func handleTerminalScrollPageUp(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	win := o.GetFocusedWindow()
	lines := 1
	if win != nil {
		lines = max(1, win.ContentHeight())
	}
	scrollTerminalBack(win, lines)
	return o, nil
}

func handleTerminalScrollPageDown(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	win := o.GetFocusedWindow()
	lines := 1
	if win != nil {
		lines = max(1, win.ContentHeight())
	}
	scrollTerminalForward(win, lines)
	return o, nil
}

// handleTerminalFocusDirection moves focus to the neighbouring pane in one
// direction. It runs the same geometry the FocusDirection tape command does
// rather than a second rule: the nearest pane whose facing edge lies that way
// and whose span overlaps this one's, ties going to the earlier pane. At the
// edge of the layout there is no such pane and focus stays put; it does not
// wrap.
//
// The scrolling layout is one strip of columns, where left and right are the
// only directions and moving between columns is what focus means, so it answers
// with its own navigation. Both branches move focus one pane in the direction
// pressed, which is the whole of what the key claims to do.
func handleTerminalFocusDirection(dir string) ActionHandler {
	return func(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
		if o.AutoTiling && o.UseScrollingLayout {
			switch dir {
			case "left":
				o.ScrollingFocusLeft()
			case "right":
				o.ScrollingFocusRight()
			}
			return o, nil
		}
		// A direction with nothing in it is a no-op, which is what stopping at the
		// edge of the layout looks like.
		_ = o.FocusDirection(dir)
		refreshFocusedWindow(o)
		return o, nil
	}
}

// refreshFocusedWindow invalidates the focused window's render cache. Every
// focus change needs it in terminal mode, where the newly focused pane is drawn
// with the cursor and must not come from the cache.
func refreshFocusedWindow(o *app.OS) {
	if focused := o.GetFocusedWindow(); focused != nil {
		focused.InvalidateCache()
	}
}

// makeSubPrefixHandler builds a handler that enters a sub-prefix. The prefix
// stays active so the next key is routed to the sub-prefix rather than to the
// terminal, and the timer restarts so the chord gets a fresh timeout.
func makeSubPrefixHandler(activate func(*app.OS)) ActionHandler {
	return func(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
		activate(o)
		o.PrefixActive = true
		o.LastPrefixTime = time.Now()
		return o, nil
	}
}

// handlePrefixCancel dismisses a prefix without doing anything else. The prefix
// flags are already cleared by the routing layer before dispatch.
func handlePrefixCancel(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	return o, nil
}

func handlePrefixNewWindow(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.AddWindow("")
	return o, nil
}

func handlePrefixCloseWindow(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if len(o.Windows) == 0 || o.FocusedWindow < 0 {
		return o, nil
	}
	w := o.Windows[o.FocusedWindow]
	o.FireHook(hooks.AfterCloseWindow, w.ID, w.Title())
	o.DeleteWindow(o.FocusedWindow)
	if len(o.Windows) > 0 {
		refreshFocusedWindow(o)
	} else if o.Mode == app.TerminalMode {
		// Nothing left to type into.
		o.Mode = app.WindowManagementMode
	}
	return o, nil
}

// startRename puts the focused window into rename mode. Renaming is a
// window-management activity, so terminal mode is left first; the caller in
// window-management mode is already there.
//
// Hidden titles are no longer a reason to refuse. The editor is a centred
// dialog with its own frame, so it has somewhere to draw whatever the title bar
// is doing; the old guard dated from when rename edited the bar in place, and it
// left the only rename key silently dead for anyone running without titles.
func startRename(o *app.OS) {
	if len(o.Windows) == 0 || o.FocusedWindow < 0 {
		return
	}
	focused := o.GetFocusedWindow()
	if focused == nil {
		return
	}
	o.Mode = app.WindowManagementMode
	o.BeginRenameWindow(focused)
}

func handlePrefixRenameWindow(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	startRename(o)
	return o, nil
}

// handleWindowPrefixRename doubles as the cache-stats reset while that overlay
// is up, matching the standalone rename_window binding.
func handleWindowPrefixRename(msg tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if o.ShowCacheStats {
		app.GetGlobalStyleCache().ResetStats()
		o.ShowNotification("Cache statistics reset", "info", 2*time.Second)
		return o, nil
	}
	return handlePrefixRenameWindow(msg, o)
}

// handleWorkspaceRename opens the one rename editor on a workspace. It is
// reached from the chord and from a dock pill's menu, and the target follows
// from which: the pill the menu was opened on, or the workspace in view.
// Renaming is a window-management activity, like renaming a pane.
func handleWorkspaceRename(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.Mode = app.WindowManagementMode
	o.BeginRenameCurrentWorkspace()
	return o, nil
}

// handleWorkspacePillSwitch switches to the workspace whose pill menu is
// dispatching, which is what the pill's own left click already does.
func handleWorkspacePillSwitch(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if ws := o.TakeMenuWorkspace(); ws > 0 {
		o.SwitchToWorkspace(ws)
	}
	return o, nil
}

func handlePrefixSettings(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.OpenSettings()
	return o, nil
}

func handlePrefixAbout(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.OpenAbout()
	return o, nil
}

func handlePrefixNextWindow(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if len(o.Windows) > 0 {
		o.CycleToNextVisibleWindow()
		refreshFocusedWindow(o)
	}
	return o, nil
}

func handlePrefixPrevWindow(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if len(o.Windows) > 0 {
		o.CycleToPreviousVisibleWindow()
		refreshFocusedWindow(o)
	}
	return o, nil
}

// makePrefixSelectHandler focuses the num-th window of the current workspace.
// 0 selects the tenth, matching the tmux-style numbering where the row of digit
// keys wraps around.
func makePrefixSelectHandler(num int) ActionHandler {
	return func(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
		position := 0
		for i, win := range o.Windows {
			if win.Workspace != o.CurrentWorkspace {
				continue
			}
			// In tiling mode minimized windows are not on screen, so they do not
			// take up a number.
			if o.AutoTiling && win.Minimized {
				continue
			}
			position++
			if position == num || (num == 0 && position == 10) {
				o.FocusWindow(i)
				break
			}
		}
		refreshFocusedWindow(o)
		return o, nil
	}
}

func handlePrefixToggleTiling(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.ToggleAutoTiling()
	if o.AutoTiling {
		o.ShowNotification("Tiling Mode Enabled [T]", "success", config.NotificationDuration)
	} else {
		o.ShowNotification("Tiling Mode Disabled", "info", config.NotificationDuration)
	}
	return o, nil
}

func handlePrefixFullscreen(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if len(o.Windows) == 0 || o.FocusedWindow < 0 {
		return o, nil
	}
	o.ToggleZoom()
	if fw := o.GetFocusedWindow(); fw != nil && fw.Zoomed {
		o.ShowNotification("ZOOM", "info", config.NotificationDuration)
	}
	return o, nil
}

func handlePrefixSplitHorizontal(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if o.GetFocusedWindow() == nil {
		return o, nil
	}
	o.SplitFocusedHorizontal()
	o.ShowNotification("Split Horizontal", "info", config.NotificationDuration)
	return o, nil
}

func handlePrefixSplitVertical(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if o.GetFocusedWindow() == nil {
		return o, nil
	}
	o.SplitFocusedVertical()
	o.ShowNotification("Split Vertical", "info", config.NotificationDuration)
	return o, nil
}

func handlePrefixRotateSplit(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if o.AutoTiling {
		o.RotateFocusedSplit()
		o.ShowNotification("Split Rotated", "info", config.NotificationDuration)
	}
	return o, nil
}

func handlePrefixEqualizeSplits(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if o.AutoTiling {
		o.EqualizeSplits()
		o.ShowNotification("Splits Equalized", "info", config.NotificationDuration)
	}
	return o, nil
}

func handlePrefixSelection(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if focused := o.GetFocusedWindow(); focused != nil {
		focused.EnterCopyMode()
		o.ShowNotification("COPY MODE (hjkl/q)", "info", 2*config.NotificationDuration)
	}
	return o, nil
}

func handlePrefixScrollback(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	OpenScrollbackBrowser(o)
	return o, nil
}

func handlePrefixHelp(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.ShowHelp = !o.ShowHelp
	return o, nil
}

func handlePrefixCommandPalette(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.OpenCommandPalette()
	return o, nil
}

func handlePrefixToggleSidebar(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.ToggleSidebar()
	state := "Disabled"
	if config.SidebarEnabled {
		state = "Enabled"
	}
	o.ShowNotification("Sidebar "+state, "success", config.NotificationDuration)
	return o, nil
}

func handlePrefixToggleMouse(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	config.MouseEnabled = !config.MouseEnabled
	if o.UserConfig != nil {
		v := config.MouseEnabled
		o.UserConfig.Appearance.MouseEnabled = &v
	}
	toggleNotify(o, "Mouse mode", config.MouseEnabled)
	return o, nil
}

func handlePrefixToggleFocusFollowsMouse(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.ToggleFocusFollowsMouse()
	toggleNotify(o, "Focus Follows Mouse", config.FocusFollowsMouse)
	return o, nil
}

func handlePrefixJumpNotif(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if !o.JumpToNotification() {
		o.ShowNotification("No message to jump to", "info", config.NotificationDuration)
	}
	return o, nil
}

func handlePrefixSessionSwitcher(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.OpenSessionSwitcher()
	return o, nil
}

func handlePrefixWorkspaceSwitcher(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.OpenWorkspaceSwitcher()
	return o, nil
}

// leaveTerminalMode returns to window-management mode and says so. No-op when
// already there.
func leaveTerminalMode(o *app.OS) {
	if o.Mode != app.TerminalMode {
		return
	}
	o.Mode = app.WindowManagementMode
	o.ShowNotification("Window Management Mode", "info", config.NotificationDuration)
	refreshFocusedWindow(o)
}

func handlePrefixDetach(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if m, cmd, detached := detachSession(o); detached {
		return m, cmd
	}
	// Outside a daemon session there is nothing to detach from, so the closest
	// useful thing is to step back out to window-management mode.
	leaveTerminalMode(o)
	return o, nil
}

// handlePrefixCloseSession is the keyboard twin of the dock's recessed control.
// It raises the same confirmation rather than closing outright, so the two
// devices cannot disagree about how much warning the action carries.
func handlePrefixCloseSession(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.OpenSessionClose()
	return o, nil
}

func handlePrefixExitMode(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	leaveTerminalMode(o)
	return o, nil
}

func handlePrefixQuit(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	return requestQuit(o)
}

// ============================================================================
// Minimize prefix
// ============================================================================

func handleMinimizeFocused(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if o.FocusedWindow >= 0 && o.FocusedWindow < len(o.Windows) {
		o.MinimizeWindow(o.FocusedWindow)
	}
	return o, nil
}

// minimizedInCurrentWorkspace lists the indices of minimized windows on the
// current workspace, in the order the restore digits address them.
func minimizedInCurrentWorkspace(o *app.OS) []int {
	var indices []int
	for i, win := range o.Windows {
		if win.Minimized && win.Workspace == o.CurrentWorkspace {
			indices = append(indices, i)
		}
	}
	return indices
}

// makeRestoreMinimizedByPositionHandler restores the position-th minimized
// window (1-based) of the current workspace.
func makeRestoreMinimizedByPositionHandler(position int) ActionHandler {
	return func(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
		minimized := minimizedInCurrentWorkspace(o)
		if position < 1 || position > len(minimized) {
			return o, nil
		}
		o.RestoreWindow(minimized[position-1])
		if o.AutoTiling {
			o.TileAllWindows()
		}
		return o, nil
	}
}

// ============================================================================
// Debug prefix
// ============================================================================

// toggleNotify flips a bool and announces the new state as "<label>: ON/OFF".
func toggleNotify(o *app.OS, label string, on bool) {
	state := "OFF"
	if on {
		state = "ON"
	}
	o.ShowNotification(label+": "+state, "info", config.NotificationDuration)
}

func handleDebugLogs(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.ShowLogs = !o.ShowLogs
	toggleNotify(o, "Log Viewer", o.ShowLogs)
	return o, nil
}

func handleDebugCache(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.ShowCacheStats = !o.ShowCacheStats
	toggleNotify(o, "Cache Stats", o.ShowCacheStats)
	return o, nil
}

func handleDebugShowkeys(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.ToggleShowKeys()
	toggleNotify(o, "Showkeys", o.ShowKeys)
	return o, nil
}

func handleDebugShowkeysScale(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.ToggleKeysScale()
	o.ShowNotification(fmt.Sprintf("Showkeys size %dx", max(o.KeysScale, 1)), "info", config.NotificationDuration)
	return o, nil
}

func handleDebugShowkeysPosition(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.CycleKeysPosition()
	o.ShowNotification("Showkeys position: "+o.KeysPosition, "info", config.NotificationDuration)
	return o, nil
}

func handleDebugAnimations(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	config.AnimationsEnabled = !config.AnimationsEnabled
	toggleNotify(o, "Animations", config.AnimationsEnabled)
	return o, nil
}

// handleDebugReloadTheme re-scans ~/.config/tuios/themes/ and re-registers
// whatever it finds, picking up edits to a theme file (colors, or its [ui]
// overrides) without a restart. Unlike editing config.toml itself, nothing
// watches that directory for changes, so this is the key-combo answer to
// "I just edited my theme file"; a config.toml save already does this too
// (ApplyAppearanceConfig calls the same theme.ReloadCustomThemes), since that
// reload runs whether or not the theme is what changed.
func handleDebugReloadTheme(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	loaded, err := theme.ReloadCustomThemes()
	if err != nil {
		o.ShowNotification("Reload theme failed: "+err.Error(), "error", 0)
		return o, nil
	}
	// Chrome (dock, borders, overlays) reads theme.* fresh every frame, so
	// MarkAllDirty alone repaints it. A pane's own guest content and its
	// emulator's default cursor color are baked in at SetThemeColors time,
	// though, and need every window told to re-fetch them - the same step a
	// theme change from the settings page already takes.
	o.UpdateAllWindowThemes()
	o.MarkAllDirty()
	o.ShowNotification(fmt.Sprintf("Reloaded %d custom theme(s)", len(loaded)), "success", config.NotificationDuration)
	return o, nil
}

// ============================================================================
// Tape prefix
// ============================================================================

// handleTapeReview opens the project-tape review/trust dialog for the tape in
// the focused window's current directory. It is the deliberate action that lets
// the user read a detected tape and choose to run or trust it.
func handleTapeReview(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	o.OpenTapeReview()
	return o, nil
}

func handleTapeRecord(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if o.TapeRecorder != nil && o.TapeRecorder.IsRecording() {
		o.ShowNotification("Already recording", "warning", config.NotificationDuration)
		return o, nil
	}
	o.TapeManagerStartRecording()
	o.ShowTapeManager = true // Show the UI for naming
	return o, nil
}

func handleTapeStop(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if o.TapeRecorder != nil && o.TapeRecorder.IsRecording() {
		o.TapeManagerStopRecording()
	} else {
		o.ShowNotification("Not recording", "warning", config.NotificationDuration)
	}
	return o, nil
}

// ============================================================================
// Terminal mode direct binds
// ============================================================================

// handleTerminalNextWindow moves focus forward. In the scrolling layout the
// windows form a strip rather than a cycle, so focus moves along it instead.
func handleTerminalNextWindow(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if o.AutoTiling && o.UseScrollingLayout {
		o.ScrollingFocusRight()
	} else {
		o.CycleToNextVisibleWindow()
	}
	refreshFocusedWindow(o)
	return o, nil
}

func handleTerminalPrevWindow(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	if o.AutoTiling && o.UseScrollingLayout {
		o.ScrollingFocusLeft()
	} else {
		o.CycleToPreviousVisibleWindow()
	}
	refreshFocusedWindow(o)
	return o, nil
}

func handleTerminalExitMode(_ tea.KeyPressMsg, o *app.OS) (*app.OS, tea.Cmd) {
	leaveTerminalMode(o)
	return o, nil
}
