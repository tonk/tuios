package app

import (
	"testing"
)

// The passthrough keeps its placement records in step with the guest's
// scrollback: a trim shifts them down and drops the ones fully above the
// start of history, releasing their raw sequences. Alt-screen placements
// anchor to the viewport and are left alone.
func TestSixelPassthroughAdjustForScrollbackTrim(t *testing.T) {
	sp := NewSixelPassthroughWithOptions(SixelPassthroughOptions{})

	const winID = "win-00000000000000000000000000000001"
	seq := make([]byte, 64)

	// Normal-screen placements: one fully trimmed away, one partially
	// clipped (stays, shifted), one far below (stays).
	sp.mu.Lock()
	sp.placements[winID] = []*SixelPassthroughPlacement{
		{AbsoluteLine: 0, Rows: 5, RawSequence: seq},
		{AbsoluteLine: 2, Rows: 10, RawSequence: seq},
		{AbsoluteLine: 50, Rows: 3, RawSequence: seq},
	}
	sp.mu.Unlock()

	sp.AdjustForScrollbackTrim(winID, 5)

	sp.mu.Lock()
	got := sp.placements[winID]
	sp.mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("placements = %d, want 2 (the fully trimmed one must drop)", len(got))
	}
	if got[0].AbsoluteLine != -3 {
		t.Errorf("first kept AbsoluteLine = %d, want -3", got[0].AbsoluteLine)
	}
	if got[1].AbsoluteLine != 45 {
		t.Errorf("second kept AbsoluteLine = %d, want 45", got[1].AbsoluteLine)
	}
}

// Alt-screen placements survive a scrollback trim untouched: they anchor to
// the viewport, not to scrollback lines.
func TestSixelPassthroughTrimLeavesAltScreenAlone(t *testing.T) {
	sp := NewSixelPassthroughWithOptions(SixelPassthroughOptions{})

	const winID = "win-00000000000000000000000000000001"
	sp.mu.Lock()
	sp.placements[winID] = []*SixelPassthroughPlacement{
		{AbsoluteLine: 1, Rows: 2, PlacedOnAltScreen: true, RawSequence: []byte("x")},
	}
	sp.mu.Unlock()

	sp.AdjustForScrollbackTrim(winID, 100)

	sp.mu.Lock()
	got := sp.placements[winID]
	sp.mu.Unlock()
	if len(got) != 1 || got[0].AbsoluteLine != 1 {
		t.Errorf("alt-screen placement changed: %+v", got)
	}
}

// A trim for one window does not touch another window's placements.
func TestSixelPassthroughTrimPerWindow(t *testing.T) {
	sp := NewSixelPassthroughWithOptions(SixelPassthroughOptions{})

	const winA = "win-00000000000000000000000000000001"
	const winB = "win-00000000000000000000000000000002"
	sp.mu.Lock()
	sp.placements[winA] = []*SixelPassthroughPlacement{{AbsoluteLine: 0, Rows: 1, RawSequence: []byte("x")}}
	sp.placements[winB] = []*SixelPassthroughPlacement{{AbsoluteLine: 0, Rows: 1, RawSequence: []byte("x")}}
	sp.mu.Unlock()

	sp.AdjustForScrollbackTrim(winA, 10)

	sp.mu.Lock()
	b := sp.placements[winB]
	sp.mu.Unlock()
	if len(b) != 1 || b[0].AbsoluteLine != 0 {
		t.Errorf("window B's placements changed: %+v", b)
	}
}
