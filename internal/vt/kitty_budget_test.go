package vt

import (
	"testing"
	"time"
)

func smallImage(id uint32, size int, at time.Time) *KittyImage {
	return &KittyImage{ID: id, Width: 1, Height: 1, Data: make([]byte, size), TransmitTime: at}
}

// The total byte budget evicts the oldest image when a new one no longer
// fits, and an image larger than the whole budget is refused outright.
func TestKittyImageByteBudget(t *testing.T) {
	s := NewKittyState()
	base := time.Now()
	half := maxKittyTotalImageBytes / 2

	if !s.AddImage(smallImage(1, half, base)) {
		t.Fatal("first half-budget image refused")
	}
	if !s.AddImage(smallImage(2, half, base.Add(time.Second))) {
		t.Fatal("second half-budget image refused")
	}
	// A third half does not fit: image 1, the oldest, must give way.
	if !s.AddImage(smallImage(3, half, base.Add(2*time.Second))) {
		t.Fatal("third image refused though the budget can evict down to fit")
	}
	if s.GetImage(1) != nil {
		t.Error("the oldest image survived eviction")
	}
	if s.GetImage(2) == nil || s.GetImage(3) == nil {
		t.Error("newer images were evicted instead of the oldest")
	}

	// Larger than the entire budget: refused, and nothing evicted for it.
	if s.AddImage(smallImage(4, maxKittyTotalImageBytes+1, base.Add(3*time.Second))) {
		t.Error("an image over the whole budget was accepted")
	}
	if s.GetImage(2) == nil || s.GetImage(3) == nil {
		t.Error("the refusal still evicted live images")
	}
}

// The image count cap keeps a guest looping tiny images from growing the
// map without end.
func TestKittyImageCountCap(t *testing.T) {
	s := NewKittyState()
	base := time.Now()
	for i := uint32(1); i <= maxKittyImages*2; i++ {
		if !s.AddImage(smallImage(i, 16, base.Add(time.Duration(i)*time.Second))) {
			t.Fatalf("image %d refused", i)
		}
	}
	if len(s.images) > maxKittyImages {
		t.Errorf("image count = %d, cap is %d", len(s.images), maxKittyImages)
	}
	if s.GetImage(1) != nil {
		t.Error("the first image survived while the cap kept evicting")
	}
}

// Re-transmitting an ID replaces the payload without evicting anything.
func TestKittyImageReplace(t *testing.T) {
	s := NewKittyState()
	base := time.Now()
	if !s.AddImage(smallImage(1, 100, base)) {
		t.Fatal("first image refused")
	}
	if !s.AddImage(smallImage(1, 200, base.Add(time.Second))) {
		t.Fatal("replacement refused")
	}
	if got := s.GetImage(1); got == nil || len(got.Data) != 200 {
		t.Errorf("replacement not in place: %v", got)
	}
}

// The placement count cap keeps a guest looping place commands from growing
// the slice without end.
func TestKittyPlacementCap(t *testing.T) {
	s := NewKittyState()
	for i := uint32(0); i < maxKittyPlacements*2; i++ {
		s.AddPlacement(&KittyPlacement{ImageID: 1, PlacementID: i + 1, ScreenX: 0, ScreenY: int(i)})
	}
	s.mu.RLock()
	n := len(s.placements)
	s.mu.RUnlock()
	if n > maxKittyPlacements {
		t.Errorf("placement count = %d, cap is %d", n, maxKittyPlacements)
	}
}

// Deleting images frees budget bytes, so later transmits fit again.
func TestKittyImageDeleteFreesBudget(t *testing.T) {
	s := NewKittyState()
	base := time.Now()
	half := maxKittyTotalImageBytes / 2
	if !s.AddImage(smallImage(1, half, base)) {
		t.Fatal("first image refused")
	}
	if !s.AddImage(smallImage(2, half, base.Add(time.Second))) {
		t.Fatal("second image refused")
	}
	s.DeleteImage(1)
	if !s.AddImage(smallImage(3, half, base.Add(2*time.Second))) {
		t.Fatal("image refused after a delete freed the budget")
	}
	if s.GetImage(2) == nil {
		t.Error("deleting image 1 evicted image 2 anyway")
	}
}
