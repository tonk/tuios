package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/tonk/tuios/internal/config"
)

// holdStartupOS is an OS with a hold key bound that has not heard from the host
// terminal yet, as at startup.
func holdStartupOS(t *testing.T) *OS {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Keybindings.ModeControl[HoldModeAction] = []string{"rightalt"}
	return NewOS(OSOptions{UserConfig: cfg, KeybindRegistry: config.NewKeybindRegistry(cfg)})
}

func holdWarnings(o *OS) int {
	count := 0
	for _, n := range o.Notifications {
		if strings.Contains(n.Message, "hold-to-window-mode") {
			count++
		}
	}
	return count
}

// Bubble Tea can flush an empty frame before tuios has drawn its first one, and
// a kitty host answers that frame's query with bare disambiguation. That answer
// arriving first must neither warn that the terminal cannot report releases nor
// stop tuios asking for them, because the answer to tuios's own request follows.
func TestEarlyBareAnswerDoesNotDisableHoldMode(t *testing.T) {
	o := holdStartupOS(t)

	o.Update(tea.KeyboardEnhancementsMsg{Flags: ansi.KittyDisambiguateEscapeCodes})
	if got := holdWarnings(o); got != 0 {
		t.Fatalf("the answer to an empty frame raised %d hold warnings", got)
	}
	if !o.keyboardEnhancements().ReportEventTypes {
		t.Fatal("one early answer stopped tuios asking for release events")
	}

	o.Update(tea.KeyboardEnhancementsMsg{Flags: ansi.KittyAllFlags})
	if !o.HoldModeAvailable() {
		t.Fatal("hold mode stayed unavailable after the host granted release events")
	}
	if got := holdWarnings(o); got != 0 {
		t.Errorf("a host that reports releases raised %d hold warnings", got)
	}
}

// A host that answers tuios's own request without event types really cannot
// report releases: that is said once, however often it answers.
func TestRefusedReleasesWarnOnce(t *testing.T) {
	o := holdStartupOS(t)
	refused := ansi.KittyDisambiguateEscapeCodes | ansi.KittyReportAlternateKeys

	o.Update(tea.KeyboardEnhancementsMsg{Flags: refused})
	o.Update(tea.KeyboardEnhancementsMsg{Flags: refused})
	if got := holdWarnings(o); got != 1 {
		t.Fatalf("got %d hold warnings, want exactly 1", got)
	}
	if o.HoldModeAvailable() {
		t.Error("hold mode available on a host that refused release events")
	}
}
