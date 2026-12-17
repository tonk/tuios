// Package input implements clipboard paste routing for TUIOS.
package input

import (
	"fmt"
	"unicode/utf8"

	"github.com/tonk/tuios/internal/app"
	"github.com/tonk/tuios/internal/config"
)

// sanitizePaste strips the bytes a guest could use to escape the bracketed
// paste wrapper or talk to the terminal emulator behind the paste. Bracketed
// paste exists so a shell treats what arrives as text, not as keystrokes; a
// pasted buffer that carries its own "\x1b[201~" ends the wrapper early and
// everything after it runs as keyboard input (see tmux's paste filtering and
// xterm's translate control keys, which exist for the same reason).
//
// Kept: printable text, tab, newline, carriage return, and everything above
// C1 (which covers all valid UTF-8). Dropped: escape (which would carry the
// fake end marker or any other sequence), the remaining C0 controls, DEL, C1,
// and any invalid UTF-8 byte. IME commits and pasted shell code survive;
// escape sequences do not.
func sanitizePaste(text string) string {
	dirty := false
	for _, r := range text {
		if r == utf8.RuneError || r == 0x1b || (r < 0x20 && r != '\r' && r != '\n' && r != '\t') || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			dirty = true
			break
		}
	}
	if !dirty {
		return text
	}

	clean := make([]byte, 0, len(text))
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if r == utf8.RuneError || r == 0x1b || (r < 0x20 && r != '\r' && r != '\n' && r != '\t') || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			i += size
			continue
		}
		clean = append(clean, text[i:i+size]...)
		i += size
	}
	return string(clean)
}

// forwardPasteToFocused sends paste text to the focused window's PTY, wrapping it in
// bracketed-paste markers when the inner app has that mode enabled and sending it raw
// otherwise. It never touches o.ClipboardContent and never shows a notification.
//
// It is used both by TUIOS's own clipboard paste (which layers notifications on top)
// and by the incoming-terminal-paste path, where a tea.PasteMsg is passthrough input
// (for example an fcitx5 IME commit) and must be delivered silently.
//
// SendInput() is used instead of Terminal.Paste() because in daemon mode
// Terminal.Paste() writes to an internal pipe that gets drained by
// StartDaemonResponseReader(), so the data never reaches the PTY. SendInput()
// properly routes through DaemonWriteFunc in daemon mode. Returns false when there
// is no focused window or the write fails.
func forwardPasteToFocused(o *app.OS, text string) bool {
	focusedWindow := o.GetFocusedWindow()
	if focusedWindow == nil {
		return false
	}

	pasteContent := sanitizePaste(text)
	if focusedWindow.Terminal != nil && focusedWindow.Terminal.BracketedPasteEnabled() {
		pasteContent = "\x1b[200~" + pasteContent + "\x1b[201~"
	}

	return focusedWindow.SendInput([]byte(pasteContent)) == nil
}

// handleClipboardPaste processes stored clipboard content and sends it to the focused
// terminal, notifying the user of the result. This is the path for TUIOS's own paste
// actions (Cmd/Ctrl+V and the OSC 52 clipboard read response), not for incoming
// terminal paste.
func handleClipboardPaste(o *app.OS) {
	if o.GetFocusedWindow() == nil {
		return
	}

	if o.ClipboardContent == "" {
		o.ShowNotification("Clipboard is empty", "warning", config.NotificationDuration)
		return
	}

	if !forwardPasteToFocused(o, o.ClipboardContent) {
		o.ShowNotification("Paste failed", "error", config.NotificationDuration)
		return
	}

	o.ShowNotification(fmt.Sprintf("Pasted %d characters", len(o.ClipboardContent)), "success", config.NotificationDuration)
}
