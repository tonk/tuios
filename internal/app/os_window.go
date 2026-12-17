package app

import (
	"fmt"
	"slices"

	"github.com/tonk/tuios/internal/config"
	"github.com/tonk/tuios/internal/hooks"
	"github.com/tonk/tuios/internal/terminal"
	"github.com/tonk/tuios/internal/ui"
)

// refuseIfReadOnly is the client-side courtesy half of read-only attach: a
// notification and an early return instead of a round trip the daemon
// (connState.readOnly) would refuse anyway. It is never the enforcement -
// that is server-side and covers this and everything else a client could
// still try - only the reason a read-only session's window-management
// keybindings visibly do nothing.
func (m *OS) refuseIfReadOnly() bool {
	if !m.ReadOnly {
		return false
	}
	m.ShowNotification("Attached read-only: window management is disabled", "warning", config.NotificationWarningDuration)
	return true
}

// ToggleFloating toggles the focused window between floating and tiled mode.
func (m *OS) ToggleFloating() {
	fw := m.GetFocusedWindow()
	if fw == nil {
		return
	}

	fw.IsFloating = !fw.IsFloating

	if fw.IsFloating {
		// Remove from BSP tree when floating
		if m.AutoTiling {
			m.RemoveWindowFromBSPTree(fw)
		}
		fw.SetTiled(false)
		fw.InvalidateCache()
		m.RecalcZOrder()
		m.ShowNotification("Window: floating", "info", config.NotificationDuration)
	} else {
		// Re-add to tiling layout when unfloating
		if m.AutoTiling {
			if m.UseScrollingLayout {
				intID := m.getWindowIntID(fw.ID)
				sl := m.GetOrCreateScrollingLayout()
				if !sl.HasWindow(intID) {
					sl.AddColumn(intID)
				}
				m.TileAllWindows()
			} else {
				m.AddWindowToBSPTree(fw)
			}
		}
		fw.InvalidateCache()
		m.RecalcZOrder()
		m.ShowNotification("Window: tiled", "info", config.NotificationDuration)
	}
}

// setupClipboardPassthrough wires a window's OSC 52 clipboard to bubbletea.
// installPassthroughs registers every emulator callback for a window, under
// the window's IO lock. The PTY reader is already pumping the emulator by the
// time these run, and it drives the callbacks from under the same lock
// (window_io.go), so installing them under it is what publishes the
// registration to the reader without a data race. None of the setup functions
// take the lock themselves; they only assign callback fields.
func (m *OS) installPassthroughs(window *terminal.Window) {
	window.LockIO()
	m.setupKittyPassthrough(window)
	m.setupSixelPassthrough(window)
	m.setupTextSizingPassthrough(window)
	m.setupClipboardPassthrough(window)
	m.setupNotificationPassthrough(window)
	window.UnlockIO()
}

func (m *OS) setupClipboardPassthrough(window *terminal.Window) {
	if window == nil {
		return
	}
	window.ClipboardSetFunc = func(text string) {
		// Guest-to-host clipboard (OSC 52) is opt-in: any output a pane
		// renders can carry the sequence, so with the gate open every guest
		// can silently overwrite the system clipboard. TUIOS's own copy
		// actions do not come through here and are unaffected.
		if !config.AllowGuestOSC52 {
			return
		}
		if m.PendingClipboardSet != nil {
			select {
			case m.PendingClipboardSet <- text:
			default:
				// Channel full, drop (non-blocking)
			}
		}
	}
}

// ToggleMultifocus toggles a window in/out of the multifocus set.
// When multiple windows are in the set, keystrokes are sent to all of them.
func (m *OS) ToggleMultifocus(windowIndex int) {
	if windowIndex < 0 || windowIndex >= len(m.Windows) {
		return
	}
	windowID := m.Windows[windowIndex].ID
	if m.MultifocusSet == nil {
		m.MultifocusSet = make(map[string]bool)
	}
	if m.MultifocusSet[windowID] {
		delete(m.MultifocusSet, windowID)
		if len(m.MultifocusSet) == 0 {
			m.MultifocusSet = nil
		}
		m.ShowNotification("Multifocus: removed window", "info", config.NotificationDuration)
	} else {
		m.MultifocusSet[windowID] = true
		m.ShowNotification(fmt.Sprintf("Multifocus: %d windows", len(m.MultifocusSet)), "info", config.NotificationDuration)
	}
	// Invalidate caches to show visual indicator on all affected windows
	m.Windows[windowIndex].InvalidateCache()
	for _, w := range m.Windows {
		if m.MultifocusSet[w.ID] {
			w.InvalidateCache()
		}
	}
}

// ClearMultifocus removes all windows from the multifocus set.
func (m *OS) ClearMultifocus() {
	if m.MultifocusSet != nil {
		for _, w := range m.Windows {
			if m.MultifocusSet[w.ID] {
				w.InvalidateCache()
			}
		}
	}
	m.MultifocusSet = nil
	m.ShowNotification("Multifocus: cleared", "info", 0)
}

// IsMultifocused returns true if the window at the given index is in the multifocus set.
func (m *OS) IsMultifocused(windowIndex int) bool {
	if m.MultifocusSet == nil || windowIndex < 0 || windowIndex >= len(m.Windows) {
		return false
	}
	return m.MultifocusSet[m.Windows[windowIndex].ID]
}

// GetMultifocusWindows returns the current slice indices of all windows in the multifocus set.
func (m *OS) GetMultifocusWindows() []int {
	if m.MultifocusSet == nil {
		return nil
	}
	var indices []int
	for i, w := range m.Windows {
		if m.MultifocusSet[w.ID] {
			indices = append(indices, i)
		}
	}
	return indices
}

// CycleToNextVisibleWindow cycles focus to the next visible window in the current workspace.
func (m *OS) CycleToNextVisibleWindow() {
	if len(m.Windows) == 0 {
		return
	}
	// Find next visible (non-minimized and non-minimizing) window in current workspace
	visibleWindows := []int{}
	for i, w := range m.Windows {
		if w.Workspace == m.CurrentWorkspace && !w.Minimized && !w.Minimizing {
			visibleWindows = append(visibleWindows, i)
		}
	}
	if len(visibleWindows) == 0 {
		return
	}

	// Find current position in visible windows
	currentPos := -1
	for i, idx := range visibleWindows {
		if idx == m.FocusedWindow {
			currentPos = i
			break
		}
	}

	// Cycle to next visible window
	if currentPos >= 0 && currentPos < len(visibleWindows)-1 {
		m.FocusWindow(visibleWindows[currentPos+1])
	} else {
		m.FocusWindow(visibleWindows[0])
	}
}

// CycleToPreviousVisibleWindow cycles focus to the previous visible window in the current workspace.
func (m *OS) CycleToPreviousVisibleWindow() {
	if len(m.Windows) == 0 {
		return
	}
	// Find previous visible (non-minimized and non-minimizing) window in current workspace
	visibleWindows := []int{}
	for i, w := range m.Windows {
		if w.Workspace == m.CurrentWorkspace && !w.Minimized && !w.Minimizing {
			visibleWindows = append(visibleWindows, i)
		}
	}
	if len(visibleWindows) == 0 {
		return
	}

	// Find current position in visible windows
	currentPos := -1
	for i, idx := range visibleWindows {
		if idx == m.FocusedWindow {
			currentPos = i
			break
		}
	}

	// Cycle to previous visible window
	if currentPos > 0 {
		m.FocusWindow(visibleWindows[currentPos-1])
	} else {
		m.FocusWindow(visibleWindows[len(visibleWindows)-1])
	}
}

// FocusWindow sets focus to the window at the specified index.
func (m *OS) FocusWindow(i int) *OS {
	// Simple bounds check
	if len(m.Windows) == 0 || i < 0 || i >= len(m.Windows) {
		return m
	}

	// Ahead of the already-focused early return: focusing IS the look, whether
	// or not it moves focus.
	m.markFocusedAgentSeen(i)
	m.Windows[i].DockAttention = false

	// A jump from the sidebar or palette can target a window on another
	// workspace, which is invisible until we go there. Switch first, handing the
	// switch our target so it focuses i directly instead of firing the focus hooks
	// for a default window we would immediately override. The switch focuses i on
	// the workspace it enters, so by the time it returns i is already focused and
	// the rest of this function is a no-op.
	if m.Windows[i].Workspace != m.CurrentWorkspace {
		m.switchToWorkspace(m.Windows[i].Workspace, i)
	}

	// Don't do anything if already focused
	if m.FocusedWindow == i {
		return m
	}

	oldFocused := m.FocusedWindow

	if oldFocused >= 0 && oldFocused < len(m.Windows) {
		m.LastFocusedWindowID = m.Windows[oldFocused].ID
	}

	// ATOMIC: Set focus and Z-index in one operation
	m.FocusedWindow = i

	// Save focus for current workspace
	if m.Windows[i].Workspace == m.CurrentWorkspace {
		m.WorkspaceFocus[m.CurrentWorkspace] = i
	}

	// Recalculate Z-ordering (floating always above non-floating)
	m.RecalcZOrder()

	// Always invalidate caches for immediate visual feedback on focus change
	// The Z-index change needs to be visible immediately when user clicks
	if oldFocused >= 0 && oldFocused < len(m.Windows) {
		m.Windows[oldFocused].MarkPositionDirty() // Use lighter invalidation
	}

	// Invalidate cache for new focused window (border color change + fresh content)
	m.Windows[i].InvalidateCache() // Full invalidation to show latest content

	m.FireHook(hooks.AfterFocusChange, m.Windows[i].ID, m.Windows[i].Title())

	// Sync scrolling layout focus and scroll into view when focus changes
	// via click or external means (not from scrollingSyncFocusToOS).
	if m.AutoTiling && m.UseScrollingLayout && !m.scrollingFocusSyncing {
		m.LogInfo("[SCROLL-FOCUS] FocusWindow(%d) -> triggering ScrollingOnFocusChange (old=%d)", i, oldFocused)
		m.ScrollingOnFocusChange()
	}

	// Terminal-mode focus binds no longer rely on HandleInput's blanket daemon
	// sync (that path skips pure terminal keystrokes), so focus changes must
	// push state here.
	m.SyncStateToDaemon()

	return m
}

// ToggleLastFocusedWindow jumps to the window FocusWindow last moved focus
// away from, the way alt-tab does between two windows. A no-op if that window
// has since closed or nothing has been focused yet, and pressing it again
// swaps right back: FocusWindow overwrites LastFocusedWindowID with whatever
// was focused before this call, so the pair alternates.
func (m *OS) ToggleLastFocusedWindow() {
	if m.LastFocusedWindowID == "" {
		return
	}
	for i, w := range m.Windows {
		if w.ID == m.LastFocusedWindowID {
			m.FocusWindow(i)
			return
		}
	}
}

// FocusWindowAtWorkspacePosition focuses the window at the given 1-based
// position among the current workspace's windows: the same numbering
// workspacePosition hands the tab title and the sidebar, so select_window_N
// always jumps to the window actually labelled N. Reports whether a window
// was found at that position.
func (m *OS) FocusWindowAtWorkspacePosition(n int) bool {
	if config.KeepWindowNumbers {
		for i, w := range m.Windows {
			if w.Workspace != m.CurrentWorkspace || (m.AutoTiling && w.Minimized) {
				continue
			}
			if m.stableWindowNumber(w) == n {
				m.FocusWindow(i)
				return true
			}
		}
		return false
	}
	position := 0
	for i, w := range m.Windows {
		if w.Workspace != m.CurrentWorkspace {
			continue
		}
		if m.AutoTiling && w.Minimized {
			continue
		}
		position++
		if position == n {
			m.FocusWindow(i)
			return true
		}
	}
	return false
}

// RecalcZOrder recalculates Z-index values for all windows, ensuring floating
// windows are always above non-floating windows. Call after toggling IsFloating.
func (m *OS) RecalcZOrder() {
	focused := m.FocusedWindow
	z := 0
	// Non-floating, non-focused first
	for j := range m.Windows {
		if j != focused && !m.Windows[j].IsFloating {
			m.Windows[j].Z = z
			z++
		}
	}
	// Focused non-floating
	if focused >= 0 && focused < len(m.Windows) && !m.Windows[focused].IsFloating {
		m.Windows[focused].Z = z
		z++
	}
	// Non-focused floating
	for j := range m.Windows {
		if j != focused && m.Windows[j].IsFloating {
			m.Windows[j].Z = z
			z++
		}
	}
	// Focused floating (very top)
	if focused >= 0 && focused < len(m.Windows) && m.Windows[focused].IsFloating {
		m.Windows[focused].Z = z
	}
	m.MarkAllDirty()
}

// NewWindowPlacement returns the position and size a freshly created window gets
// on this client: half the usable screen, at the mouse in floating mode and
// centered otherwise, or the full content area when MaximizeNewWindows is set.
// Auto-tiling overwrites it on the next retile; floating mode is where it is
// what the user actually sees.
//
// It is a property of the viewport, which is why the daemon cannot compute it and
// why a window the daemon created arrives marked Unplaced for a client to run
// this on.
func (m *OS) NewWindowPlacement() (x, y, width, height int) {
	// A new floating window spawns inside the content region beside any
	// reserved sidebar band, so it is never born half-hidden under the sidebar.
	leftMargin := m.GetLeftMargin()
	contentWidth := m.GetContentWidth()
	screenHeight := m.GetUsableHeight()
	if contentWidth <= 0 || screenHeight <= 0 {
		// Sensible defaults when the screen size is not known yet.
		leftMargin = 0
		contentWidth = 80
		screenHeight = 24
	}
	// Checked after the zero-size fallback so a place that races ahead of the
	// first WindowSizeMsg (classroom handoff attach is the common case) still
	// honors maximize_new_windows instead of falling through to half of 80.
	if !m.AutoTiling && m.UserConfig != nil && m.UserConfig.Appearance.MaximizeNewWindows {
		return m.calculateSnapBounds(SnapFullScreen)
	}

	width = contentWidth / 2
	height = screenHeight / 2

	if !m.AutoTiling && m.LastMouseX > 0 && m.LastMouseY > 0 {
		// Spawn at the cursor, kept inside the content region.
		x = min(m.LastMouseX, leftMargin+contentWidth-width)
		y = min(m.LastMouseY, screenHeight-height)
		return max(x, leftMargin), max(y, 0), width, height
	}
	return leftMargin + contentWidth/4, screenHeight / 4, width, height
}

// QuitSession performs a deliberate, user-initiated quit. In a daemon session
// that also kills the session, so it records the intent first: the daemon
// announces the session ending and the connection dropping, and either can
// arrive before the program finishes quitting. Update consults QuitRequested so
// those announcements are not mistaken for a session killed from elsewhere,
// which would make a normal exit report an error.
//
// Every deliberate quit path routes through here so they cannot drift apart.
func (m *OS) QuitSession() {
	m.QuitRequested = true
	if m.IsDaemonSession && m.DaemonClient != nil {
		_ = m.DaemonClient.KillSession()
	}
	m.Cleanup()
}

// AddWindow adds a new window to the current workspace.
//
// In a daemon session this asks the daemon for the window rather than building
// one: the daemon owns the PTY and the window set, so it creates both and pushes
// the resulting state. Everything a renderer contributes (placement, a slot in
// the tiling layout, the PTY subscription, the terminal content) happens when
// that push lands, in the same code that materializes a window created by a
// script or by another client. That is the point: one creation path, whoever
// asked for it.
// name, when non-empty, becomes the window's CustomName. It is the same argument
// the NewWindow verb takes and it means the same thing on both paths, which it
// did not when the daemon set CustomName and the client set the shell title.
func (m *OS) AddWindow(name string) *OS {
	if m.refuseIfReadOnly() {
		return m
	}
	if m.IsDaemonSession && m.DaemonClient != nil {
		var args []string
		if name != "" {
			args = []string{name}
		}
		if err := m.DaemonClient.SendIntent("NewWindow", args...); err != nil {
			m.LogError("Failed to ask the daemon for a new window: %v", err)
		}
		return m
	}

	newID := createID()
	title := fmt.Sprintf("Terminal %s", newID[:8])
	pamUser := ""
	if m.PAMLogin != nil {
		pamUser = m.PAMLogin.Username()
	}
	if t := config.FormatInitialTitleForUser(pamUser); t != "" {
		title = t
	}

	m.LogInfo("Creating new window: %s (workspace %d)", title, m.CurrentWorkspace)

	x, y, width, height := m.NewWindowPlacement()

	var window *terminal.Window
	if m.PAMLogin != nil {
		// Every window in a PAM-authenticated session - the first and every
		// later "new window" alike - runs as the trainee's own Unix account,
		// spawned by the privileged helper this login is talking to, not by
		// this (unprivileged) process. See OS.PAMLogin.
		innerWidth, innerHeight := max(width-2, 1), max(height-2, 1)
		ptyFile, pid, err := m.PAMLogin.SpawnPTY(innerWidth, innerHeight)
		if err != nil {
			m.LogError("Failed to create window %s (PAM spawn failed: %v)", title, err)
			return m
		}
		window = terminal.NewAdoptedWindow(newID, title, x, y, width, height, len(m.Windows), m.WindowExitChan, m.PTYDataChan, ptyFile, pid)
	} else {
		window = terminal.NewWindow(newID, title, x, y, width, height, len(m.Windows), m.WindowExitChan, m.PTYDataChan)
	}
	if window == nil {
		m.LogError("Failed to create window %s (PTY creation failed)", title)
		return m // Failed to create window
	}
	window.SetTitleLocked(config.TitlesLocked())

	caps := GetHostCapabilities()
	if caps.CellWidth > 0 && caps.CellHeight > 0 {
		window.SetCellPixelDimensions(caps.CellWidth, caps.CellHeight)
	}

	window.Workspace = m.CurrentWorkspace
	window.CustomName = name
	if config.KeepWindowNumbers {
		m.stableWindowNumber(window)
	}

	// When MaximizeNewWindows creates a fullscreen window, mark it as snapped
	// so the maximize button can toggle it back to half-screen width.
	if !m.AutoTiling && m.UserConfig != nil && m.UserConfig.Appearance.MaximizeNewWindows {
		leftMargin := m.GetLeftMargin()
		contentWidth := m.GetContentWidth()
		usableHeight := m.GetUsableHeight()
		window.Snapped = true
		window.PreSnapX = leftMargin + contentWidth/4
		window.PreSnapY = usableHeight / 4
		window.PreSnapWidth = contentWidth / 2
		window.PreSnapHeight = usableHeight / 2
	}

	m.installPassthroughs(window)
	m.setupCwdWatch(window)

	m.Windows = append(m.Windows, window)
	m.LogInfo("Window created successfully: %s (ID: %s, total windows: %d)", title, newID[:8], len(m.Windows))
	m.FireHook(hooks.AfterNewWindow, newID, title)

	// In scrolling mode, add to layout BEFORE focusing so that
	// ScrollingOnFocusChange can find the window's column.
	if m.AutoTiling && m.UseScrollingLayout {
		m.ScrollingOnWindowAdded(window)
	}

	// Focus the new window, which will bring it to the front
	m.FocusWindow(len(m.Windows) - 1)

	// Auto-tile if in tiling mode
	if m.AutoTiling {
		if m.UseScrollingLayout {
			m.TileAllWindows()
		} else {
			tree := m.GetOrCreateBSPTree()
			if tree != nil {
				m.AddWindowToBSPTree(window)
			} else {
				m.TileAllWindows()
			}
		}
	}

	return m
}

// applyStartupTiling puts the session into the tiling mode the user's [startup]
// tiled asks for. The daemon builds every session with AutoTiling false and has
// no access to the config, so the client is the only thing that can answer this,
// and it has to answer it for every session it lands on rather than only the one
// it booted into.
//
// Going through ToggleAutoTiling is deliberate: it builds the BSP tree, applies
// the layout (so a window already placed at its floating box is retiled through
// Window.Resize), and syncs the flag to the daemon rather than only flipping a
// local field.
func (m *OS) applyStartupTiling() {
	if m.UserConfig == nil || !m.UserConfig.Startup.Tiled || m.AutoTiling {
		return
	}
	m.ToggleAutoTiling()
}

// applyStartupPreferences runs the one-shot [startup] settings once the real
// terminal size is known (on the first WindowSizeMsg). It opens a default
// terminal window and/or enables tiling, but only for a fresh, empty session:
// attaching to a session that already has windows restores that session's own
// layout from daemon state, and forcing a window or a tiling mode on top of it
// would silently override the user's saved session.
func (m *OS) applyStartupPreferences() {
	if m.UserConfig == nil {
		return
	}
	if len(m.Windows) > 0 {
		return
	}

	s := m.UserConfig.Startup

	// Enable tiling first. Doing it before the window is opened matters in a
	// daemon session: the daemon owns window creation and only tiles the window
	// it creates when the session's AutoTiling is already on, so the flag has to
	// reach the daemon before the NewWindow request does.
	m.applyStartupTiling()

	// Open the first window through the same path the `n` key uses, so it is
	// created, focused and (with tiling now on, or MaximizeNewWindows set)
	// placed exactly like a manual one.
	if s.OpenDefaultWindow {
		m.AddWindow("")
	}
	// Start focused in terminal mode so the user can type into the shell straight
	// away. This only makes sense with a window to type into: terminal mode with
	// nothing focused is a dead end where keystrokes reach no terminal. On the
	// local path AddWindow above already created and focused the window, so this
	// enters terminal mode immediately. On the daemon path the window is created
	// asynchronously and does not exist here yet; the entry is deferred until it
	// arrives (see maybeEnterPendingTerminalMode), but only when a window was
	// actually requested. With neither a focused window nor one on the way, the
	// session is left in window-management mode.
	if s.StartInTerminalMode && (s.OpenDefaultWindow || m.hasFocusedWindow()) {
		m.pendingStartTerminalMode = true
		m.maybeEnterPendingTerminalMode()
	}
}

// hasFocusedWindow reports whether FocusedWindow points at a real window.
func (m *OS) hasFocusedWindow() bool {
	return m.FocusedWindow >= 0 && m.FocusedWindow < len(m.Windows)
}

// maybeEnterPendingTerminalMode applies the deferred start_in_terminal_mode
// startup preference once a window exists to focus. It is a no-op unless the
// preference is still pending and a window is focused, and it fires at most once.
func (m *OS) maybeEnterPendingTerminalMode() {
	if !m.pendingStartTerminalMode || !m.hasFocusedWindow() {
		return
	}
	m.pendingStartTerminalMode = false
	m.EnterTerminalMode()
}

// UpdateAllWindowThemes updates the terminal colors for all windows when the theme changes
func (m *OS) UpdateAllWindowThemes() {
	m.LogInfo("Updating terminal colors for all windows after theme change")
	for _, window := range m.Windows {
		if window != nil {
			window.UpdateThemeColors()
		}
	}
}

// DeleteWindow removes the window at the specified index.
//
// In a daemon session this asks the daemon to close it rather than closing it
// here: the window set and the PTY are the daemon's, so it removes the window,
// kills the shell, repairs focus and pushes the result. This client tears down
// its own copy when that push lands, in the same code that handles a window
// closed by a script or by another client.
func (m *OS) DeleteWindow(i int) *OS {
	if len(m.Windows) == 0 || i < 0 || i >= len(m.Windows) {
		m.LogWarn("Cannot delete window: invalid index %d (total windows: %d)", i, len(m.Windows))
		return m
	}

	// Not gated with refuseIfReadOnly, unlike AddWindow: this function is also
	// how a daemon-reported PTY exit (WindowExitMsg, see update.go) removes
	// the window locally, not just a user's close keybinding. The daemon's own
	// handleExecuteCommand still refuses the SendIntent below for a read-only
	// client, so nothing is lost by skipping the client-side courtesy here.
	if m.IsDaemonSession && m.DaemonClient != nil {
		windowID := m.Windows[i].ID
		if err := m.DaemonClient.SendIntent("CloseWindow", windowID); err != nil {
			m.LogError("Failed to ask the daemon to close window %s: %v", shortID(windowID), err)
			return m
		}
		// The daemon owns the actual teardown; it comes back as a state sync
		// (ApplyStateSync) that removes the window and repairs focus, and
		// that round trip is not instant. Waiting for it to move focus left
		// the user typing into a pane whose PTY the daemon had already begun
		// killing - it looked frozen until an unrelated action (switching
		// panes) forced the render that had been sitting there queued the
		// whole time. Move focus off it now; the window itself still shows
		// its last frame until the sync lands and removes it for real.
		// CloseDaemonWindow (session_ops.go) applies this same
		// focus_after_close policy server-side, so the sync's authoritative
		// FocusedWindowID will usually already agree with this guess.
		if i == m.FocusedWindow {
			moved := config.FocusAfterClose == "previous" && m.FocusPreviousVisibleWindow(i)
			if !moved {
				m.focusNextVisibleWindowExcept(i)
			}
		}
		return m
	}

	// Clean up window resources
	deletedWindow := m.Windows[i]
	m.LogInfo("Deleting window: %s (index: %d, ID: %s)", deletedWindow.Title(), i, shortID(deletedWindow.ID))

	// In daemon mode, clean up daemon-managed PTY
	if deletedWindow.DaemonMode && deletedWindow.PTYID != "" && m.DaemonClient != nil {
		m.DaemonClient.UnsubscribePTY(deletedWindow.PTYID)
		if err := m.DaemonClient.ClosePTY(deletedWindow.PTYID); err != nil {
			m.LogError("Failed to close daemon PTY: %v", err)
		}
	}

	// Get the window int ID BEFORE deleting (for BSP tree removal), and the
	// workspace it lived on: the pointer is cleared below, and the tree that has
	// to lose its leaf is the window's own, not whichever one is on screen.
	windowIntID := m.getWindowIntID(deletedWindow.ID)
	deletedWorkspace := deletedWindow.Workspace

	// Clean up the BSP ID mapping
	if m.WindowToBSPID != nil {
		delete(m.WindowToBSPID, deletedWindow.ID)
		if m.BSPIDToWindowID != nil {
			delete(m.BSPIDToWindowID, windowIntID)
		}
		m.LogInfo("BSP: Removed ID mapping for window %s (int ID %d)", shortID(deletedWindow.ID), windowIntID)
	}

	if m.KittyPassthrough != nil {
		m.KittyPassthrough.OnWindowClose(deletedWindow.ID)
		if data := m.KittyPassthrough.FlushPending(); len(data) > 0 {
			m.KittyPassthrough.WriteToHost(data)
		}
	}

	// MultifocusSet is keyed by window ID, so removal is a plain delete.
	if len(m.MultifocusSet) > 0 {
		delete(m.MultifocusSet, deletedWindow.ID)
		if len(m.MultifocusSet) == 0 {
			m.MultifocusSet = nil
		}
	}

	// An adopted window's process runs as the trainee's own uid: this
	// process has no permission to signal it directly (see
	// window_unix.go's TriggerRedraw for the same boundary), so closing it
	// goes back through the privileged helper that spawned it. Best effort:
	// if this fails the shell is merely orphaned rather than explicitly
	// closed, since Close() below still tears down this side's fd either way.
	if m.PAMLogin != nil && deletedWindow.AdoptedPID != 0 {
		if err := m.PAMLogin.ClosePTY(deletedWindow.AdoptedPID); err != nil {
			m.LogError("Failed to close PAM-spawned window %s: %v", deletedWindow.ID, err)
		}
	}

	deletedWindow.Close()

	// Remove any animations referencing this window to prevent memory leaks
	cleanedAnimations := make([]*ui.Animation, 0, len(m.Animations))
	animsCleaned := 0
	for _, anim := range m.Animations {
		if anim.Window != deletedWindow {
			cleanedAnimations = append(cleanedAnimations, anim)
		} else {
			animsCleaned++
		}
	}
	m.Animations = cleanedAnimations
	if animsCleaned > 0 {
		m.LogInfo("Cleaned up %d animations for deleted window", animsCleaned)
	}

	movedZ := deletedWindow.Z
	for j := range m.Windows {
		if m.Windows[j].Z > movedZ {
			m.Windows[j].Z--
			// Invalidate cache for windows whose Z changed
			m.Windows[j].InvalidateCache()
		}
	}

	m.Windows = slices.Delete(m.Windows, i, i+1)

	// Explicitly clear the deleted window pointer to help GC
	deletedWindow = nil

	m.LogInfo("Window deleted successfully (remaining windows: %d)", len(m.Windows))

	// Update focused window index
	if len(m.Windows) == 0 {
		m.FocusedWindow = -1
		m.LogInfo("No windows remaining, switching to window management mode")
		// Reset to window management mode when no windows are left
		m.Mode = WindowManagementMode
	} else if i < m.FocusedWindow {
		m.FocusedWindow--
	} else if i == m.FocusedWindow {
		// If we deleted the focused window, find a window to focus. The
		// default picks the first (lowest-position) visible window;
		// "previous" instead picks the one that sat right before the closed
		// window, falling back to "first" when the closed window already
		// was first and nothing precedes it.
		if config.FocusAfterClose == "previous" && m.FocusPreviousVisibleWindow(i) {
			// Focused above.
		} else {
			m.FocusNextVisibleWindow()
		}
	}

	// Retile if in tiling mode
	if m.AutoTiling {
		if m.UseScrollingLayout {
			// Scrolling mode: only touch the scrolling layout
			if windowIntID > 0 {
				m.ScrollingOnWindowRemoved(windowIntID)
			}
		} else {
			// BSP/master-stack mode. A pane whose shell exits is swept up wherever
			// it lives, so this is not always the workspace on screen; removing
			// from the visible tree left the other workspace holding a tile for a
			// window that was gone, and its next retile, finding an id it cannot
			// place, discarded that whole layout and rebuilt a default one.
			if owner := m.WorkspaceTrees[deletedWorkspace]; owner != nil && windowIntID > 0 {
				owner.RemoveWindow(windowIntID)
				m.LogInfo("BSP: Removed window from the workspace %d tree, which now has %d windows",
					deletedWorkspace, owner.WindowCount())
				if owner.IsEmpty() {
					m.LogInfo("BSP: Tree is now empty, clearing workspace tree")
					m.WorkspaceTrees[deletedWorkspace] = nil
				}
			}

			// Place what is left through the one path that knows which tiler is
			// active. Applying the BSP layout directly when a tree happened to
			// exist laid the panes out with that tree even in master-stack mode,
			// so the retile that followed moved every one of them again: two
			// sizes announced for one close, and a guest repaints on each.
			hasVisibleInWorkspace := false
			for _, w := range m.Windows {
				if w.Workspace == m.CurrentWorkspace && !w.Minimized && !w.Minimizing {
					hasVisibleInWorkspace = true
					break
				}
			}
			if hasVisibleInWorkspace {
				m.TileAllWindows()
			}
		}
	}

	// Sync state to daemon after window deletion
	m.SyncStateToDaemon()

	return m
}

// GetFocusedWindow returns the currently focused window.
func (m *OS) GetFocusedWindow() *terminal.Window {
	if len(m.Windows) > 0 && m.FocusedWindow >= 0 && m.FocusedWindow < len(m.Windows) {
		w := m.Windows[m.FocusedWindow]
		// Only return the focused window if it's visible: in the current
		// workspace and not minimized. A state sync from another client can
		// minimize or move the window this client has focused without
		// updating FocusedWindow, and a hidden window silently swallowing
		// keystrokes and cursor rendering is worse than falling back to nil.
		if w.Workspace == m.CurrentWorkspace && !w.Minimized {
			return w
		}
	}
	return nil
}
