package vt

import "testing"

func makeSixel(id int, absLine, rows int) *SixelPlacement {
	return &SixelPlacement{
		AbsoluteLine: absLine,
		Rows:         rows,
		Cols:         10,
		Data:         make([]byte, 32),
		RawSequence:  make([]byte, 32),
	}
}

// A scrollback trim shifts placements down and drops the ones that are now
// entirely above the start of history, so sixel payloads cannot outlive the
// lines they were drawn on.
func TestSixelAdjustForScrollbackTrim(t *testing.T) {
	s := NewSixelState()
	s.AddPlacement(makeSixel(1, 0, 5))  // fully gone after 5 lines trim
	s.AddPlacement(makeSixel(2, 2, 10)) // partially clipped, stays
	s.AddPlacement(makeSixel(3, 50, 3)) // untouched territory

	s.AdjustForScrollbackTrim(5)

	if s.Count() != 2 {
		t.Fatalf("count = %d, want 2 (the fully trimmed placement must drop)", s.Count())
	}
	placements := s.GetPlacements()
	if placements[0].AbsoluteLine != -3 { // 2 - 5
		t.Errorf("first kept placement AbsoluteLine = %d, want -3", placements[0].AbsoluteLine)
	}
	if placements[1].AbsoluteLine != 45 { // 50 - 5
		t.Errorf("second kept placement AbsoluteLine = %d, want 45", placements[1].AbsoluteLine)
	}
}

func TestSixelAdjustForScrollbackTrimNoop(t *testing.T) {
	s := NewSixelState()
	s.AddPlacement(makeSixel(1, 10, 2))
	s.AdjustForScrollbackTrim(0)
	s.AdjustForScrollbackTrim(-3)
	if s.Count() != 1 {
		t.Fatalf("count = %d, want 1: a zero or negative trim must not change anything", s.Count())
	}
	if s.GetPlacements()[0].AbsoluteLine != 10 {
		t.Errorf("AbsoluteLine = %d, want unchanged 10", s.GetPlacements()[0].AbsoluteLine)
	}
}

// The placement count cap keeps a guest spamming sixel images from growing
// the state without end; the oldest placements give way.
func TestSixelPlacementCap(t *testing.T) {
	s := NewSixelState()
	for i := 0; i < maxSixelPlacements*2; i++ {
		s.AddPlacement(makeSixel(i, i, 1))
	}
	if s.Count() > maxSixelPlacements {
		t.Errorf("count = %d, cap is %d", s.Count(), maxSixelPlacements)
	}
	if s.GetPlacements()[0].AbsoluteLine != maxSixelPlacements {
		t.Errorf("oldest kept placement starts at line %d, want %d (the first maxSixelPlacements evicted)",
			s.GetPlacements()[0].AbsoluteLine, maxSixelPlacements)
	}
}
