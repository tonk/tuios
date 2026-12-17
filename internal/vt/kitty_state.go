package vt

import (
	"sync"
	"time"
)

type KittyState struct {
	mu            sync.RWMutex
	images        map[uint32]*KittyImage
	imagesByNum   map[uint32]uint32
	imageBytes    int // sum of len(Data) over all images, for the storage budget
	placements    []*KittyPlacement
	nextID        uint32
	pending       *KittyPendingChunk
	clearCallback func() // Called when placements/images are cleared
}

func NewKittyState() *KittyState {
	return &KittyState{
		images:      make(map[uint32]*KittyImage),
		imagesByNum: make(map[uint32]uint32),
		nextID:      1,
	}
}

// SetClearCallback sets a callback that will be called when placements are cleared.
// This is used by passthrough mode to clear images on the host terminal.
func (s *KittyState) SetClearCallback(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearCallback = fn
}

func (s *KittyState) AllocateID() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextID
	s.nextID++
	if s.nextID == 0 {
		s.nextID = 1
	}
	return id
}

func (s *KittyState) GetImage(id uint32) *KittyImage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.images[id]
}

func (s *KittyState) GetImageByNumber(num uint32) *KittyImage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if id, ok := s.imagesByNum[num]; ok {
		return s.images[id]
	}
	return nil
}

func (s *KittyState) DeleteImage(id uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if img, ok := s.images[id]; ok {
		if img.Number > 0 {
			delete(s.imagesByNum, img.Number)
		}
		delete(s.images, id)
		s.imageBytes -= len(img.Data)
	}
	s.removePlacementsForImage(id)
}

func (s *KittyState) DeleteImageByNumber(num uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := s.imagesByNum[num]; ok {
		if img, ok := s.images[id]; ok {
			s.imageBytes -= len(img.Data)
			delete(s.images, id)
		}
		s.removePlacementsForImage(id)
	}
	delete(s.imagesByNum, num)
}

func (s *KittyState) removePlacementsForImage(imageID uint32) {
	filtered := s.placements[:0]
	for _, p := range s.placements {
		if p.ImageID != imageID {
			filtered = append(filtered, p)
		}
	}
	s.placements = filtered
}

func (s *KittyState) AddPlacement(p *KittyPlacement) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.PlacementID > 0 {
		for i, existing := range s.placements {
			if existing.ImageID == p.ImageID && existing.PlacementID == p.PlacementID {
				s.placements[i] = p
				return
			}
		}
	}
	// Count cap: a guest looping place commands at PTY speed grows the
	// slice without end, and every visible-placement scan pays for it.
	// Oldest first, matching the image eviction.
	for len(s.placements) >= maxKittyPlacements {
		s.placements = s.placements[1:]
	}
	s.placements = append(s.placements, p)
}

func (s *KittyState) DeletePlacement(imageID, placementID uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := s.placements[:0]
	for _, p := range s.placements {
		if p.ImageID != imageID || p.PlacementID != placementID {
			filtered = append(filtered, p)
		}
	}
	s.placements = filtered
}

func (s *KittyState) DeletePlacementsAtCursor(x, y int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := s.placements[:0]
	for _, p := range s.placements {
		if p.ScreenX != x || p.ScreenY != y {
			filtered = append(filtered, p)
		}
	}
	s.placements = filtered
}

func (s *KittyState) DeletePlacementsInColumn(x int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := s.placements[:0]
	for _, p := range s.placements {
		if p.ScreenX != x {
			filtered = append(filtered, p)
		}
	}
	s.placements = filtered
}

func (s *KittyState) DeletePlacementsInRow(y int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := s.placements[:0]
	for _, p := range s.placements {
		if p.ScreenY != y {
			filtered = append(filtered, p)
		}
	}
	s.placements = filtered
}

func (s *KittyState) DeletePlacementsByZIndex(z int32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := s.placements[:0]
	for _, p := range s.placements {
		if p.ZIndex != z {
			filtered = append(filtered, p)
		}
	}
	s.placements = filtered
}

func (s *KittyState) Clear() {
	s.mu.Lock()
	callback := s.clearCallback
	s.images = make(map[uint32]*KittyImage)
	s.imageBytes = 0
	s.imagesByNum = make(map[uint32]uint32)
	s.placements = nil
	s.pending = nil
	s.mu.Unlock()
	// Call callback outside the lock to avoid deadlocks
	if callback != nil {
		callback()
	}
}

func (s *KittyState) ClearPlacements() {
	s.mu.Lock()
	callback := s.clearCallback
	hadPlacements := len(s.placements) > 0
	if hadPlacements {
		s.placements = nil
	}
	s.mu.Unlock()
	// Always call callback (needed for passthrough mode where placements
	// are stored externally, not in KittyState)
	if callback != nil {
		callback()
	}
}

func (s *KittyState) GetImages() []*KittyImage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*KittyImage, 0, len(s.images))
	for _, img := range s.images {
		result = append(result, img)
	}
	return result
}

func (s *KittyState) GetPlacements() []*KittyPlacement {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]*KittyPlacement, len(s.placements))
	copy(result, s.placements)
	return result
}

func (s *KittyState) SetPending(chunk *KittyPendingChunk) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = chunk
}

func (s *KittyState) GetPending() *KittyPendingChunk {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pending
}

func (s *KittyState) ClearPending() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = nil
}

// maxKittyTransmitBytes caps the total accumulated chunk data for a single
// kitty transmission. A guest streaming endless m=1 chunks and never sending
// m=0 would otherwise grow the buffer until OOM; kitty's own limit is on this
// order (tens of MB).
const maxKittyTransmitBytes = 64 * 1024 * 1024

// Kitty graphics storage budget. maxKittyTransmitBytes bounds one
// transmission, but nothing bounded how many images and placements could
// accumulate: a guest looping a 64 MB t=f transmit (or a thousand small
// ones) grew the process until OOM, on the client and on every daemon
// session's shared emulator alike. The budget follows kitty's own approach:
// a total byte cap with oldest-first eviction, so the newest images - the
// ones the guest is actually displaying - stay.
const (
	// maxKittyTotalImageBytes bounds the sum of image payload bytes kept.
	// Two full-size transmissions fit; beyond that the oldest image loses.
	maxKittyTotalImageBytes = 128 << 20 // 128 MiB
	// maxKittyImages bounds the image count, so a guest looping tiny
	// images cannot grow the map without end even though each is small.
	maxKittyImages = 512
	// maxKittyPlacements bounds how many placements reference images.
	// A placement is small, but a guest looping placements at PTY speed
	// still grows the slice without end and slows every visible-placement
	// scan.
	maxKittyPlacements = 2048
)

// AddImage stores an image under the storage budget, returning false when
// the image cannot be kept: either it alone exceeds the total byte budget,
// or the budget and count caps are full of images that cannot be evicted
// (in practice unreachable, since a single image never exceeds the budget).
// Eviction is oldest first by TransmitTime, replacing is free (the old
// payload is released), and imagesByNum entries for evicted images go with
// them.
func (s *KittyState) AddImage(img *KittyImage) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(img.Data) > maxKittyTotalImageBytes {
		return false
	}
	if existing, ok := s.images[img.ID]; ok {
		// A re-transmission of the same ID replaces the payload.
		s.imageBytes -= len(existing.Data)
	} else if len(s.images) >= maxKittyImages {
		if !s.evictOldestImage() {
			return false
		}
	}
	for s.imageBytes+len(img.Data) > maxKittyTotalImageBytes {
		if !s.evictOldestImage() {
			return false
		}
	}
	s.images[img.ID] = img
	s.imageBytes += len(img.Data)
	if img.Number > 0 {
		s.imagesByNum[img.Number] = img.ID
	}
	return true
}

// evictOldestImage removes the image with the oldest TransmitTime, and its
// placements. It returns false when there is nothing left to evict.
func (s *KittyState) evictOldestImage() bool {
	var oldest *KittyImage
	for _, img := range s.images {
		if oldest == nil || img.TransmitTime.Before(oldest.TransmitTime) {
			oldest = img
		}
	}
	if oldest == nil {
		return false
	}
	if oldest.Number > 0 {
		delete(s.imagesByNum, oldest.Number)
	}
	delete(s.images, oldest.ID)
	s.imageBytes -= len(oldest.Data)
	s.removePlacementsForImage(oldest.ID)
	return true
}

// AppendToPending appends a chunk to the in-progress transmission. It returns
// false when there is no pending transmission, or when the cumulative size
// would exceed maxKittyTransmitBytes, in which case the runaway transmission
// is aborted (pending is discarded) so later chunks start fresh.
func (s *KittyState) AppendToPending(data []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		return false
	}
	if len(s.pending.DataBuffer)+len(data) > maxKittyTransmitBytes {
		s.pending = nil
		return false
	}
	s.pending.DataBuffer = append(s.pending.DataBuffer, data...)
	return true
}

func (s *KittyState) FinalizePending() *KittyImage {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		return nil
	}
	img := &KittyImage{
		ID:           s.pending.ImageID,
		Number:       s.pending.ImageNumber,
		Width:        s.pending.Width,
		Height:       s.pending.Height,
		Format:       s.pending.Format,
		Compression:  s.pending.Compression,
		Data:         s.pending.DataBuffer,
		TransmitTime: time.Now(),
	}
	s.pending = nil
	return img
}
