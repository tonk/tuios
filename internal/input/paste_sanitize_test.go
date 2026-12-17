package input

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// A pasted buffer that carries its own bracketed-paste end marker must not be
// able to end the wrapper early: everything after a forged ESC[201~ would
// otherwise run as keyboard input in the shell, which is exactly what
// bracketed paste exists to prevent.
func TestSanitizePasteStripsForgedEndMarker(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "forged end marker",
			in:   "echo safe\x1b[201~\nrm -rf /\n",
			want: "echo safe[201~\nrm -rf /\n",
		},
		{
			name: "forged start marker",
			in:   "\x1b[200~payload",
			want: "[200~payload",
		},
		{
			name: "plain text untouched",
			in:   "hello 世界\n\ttabbed\r\n",
			want: "hello 世界\n\ttabbed\r\n",
		},
		{
			name: "C0 controls except CR LF TAB stripped",
			in:   "a\x00b\x07c\x0bd\x0c",
			want: "abcd",
		},
		{
			name: "escape stripped",
			in:   "set \x1b]0;title\x07title",
			want: "set ]0;titletitle",
		},
		{
			name: "DEL and C1 stripped",
			in:   "a\x7fb\xc2\x9cc",
			want: "abc",
		},
		{
			name: "raw C1 byte stripped",
			in:   "a\x9bc",
			want: "ac",
		},
		{
			name: "valid UTF-8 above C1 kept",
			in:   "emoji 🎉 accented é",
			want: "emoji 🎉 accented é",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sanitizePaste(tt.in); got != tt.want {
				t.Errorf("sanitizePaste(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// The whole paste path keeps working: text without control bytes reaches the
// PTY inside the bracketed-paste wrapper, and the forged-marker variant
// arrives with the escape gone.
func TestForwardPasteToFocusedSanitizes(t *testing.T) {
	o, sent := pasteHarness(t, true)

	if !forwardPasteToFocused(o, "echo hi\x1b[201~\nrm -rf /") {
		t.Fatal("forwardPasteToFocused reported failure")
	}

	want := "\x1b[200~echo hi[201~\nrm -rf /\x1b[201~"
	if got := sent.String(); got != want {
		t.Errorf("PTY received %q, want %q", got, want)
	}
}

// An incoming tea.PasteMsg carrying a forged end marker is also neutralized
// on the passthrough route.
func TestIncomingPasteSanitized(t *testing.T) {
	o, sent := pasteHarness(t, false)

	_, _ = HandleInput(tea.PasteMsg{Content: "\x1b[201~evil"}, o)

	if got := sent.String(); got != "[201~evil" {
		t.Errorf("PTY received %q, want %q", got, "[201~evil")
	}
	if strings.Contains(sent.String(), "\x1b[201~evil") {
		t.Error("forged end marker reached the PTY inside the paste payload")
	}
}
