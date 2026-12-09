package app

import (
	"sync"

	"blonymonitorv2/internal/packet"
)

// hiddenDamageMaxWaitCs bounds how long a hit waits for its target's HP
// update; the server sends that update right after the combat action.
const hiddenDamageMaxWaitCs = 200

// hiddenDamageHit is a combat action hit whose damage was sent encrypted.
type hiddenDamageHit struct {
	attackerID uint64
	skillID    uint16
	critical   bool
	meta       DamageEventMeta
}

// hiddenDamageTracker recovers encrypted hit damage from the HP drop in the
// target's next HP update (0x7532).
type hiddenDamageTracker struct {
	mu      sync.Mutex
	lastHP  map[uint64]float64
	pending map[uint64][]hiddenDamageHit
	// plain is damage the target took from packets with readable damage
	// (0x9093, 0x9095) since its last HP update, which is not part of the
	// hidden hits' share of the drop.
	plain map[uint64]float64
}

type resolvedHiddenDamage struct {
	targetID uint64
	hit      hiddenDamageHit
	damage   float32
}

func (t *hiddenDamageTracker) queue(targetID uint64, hit hiddenDamageHit) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pending == nil {
		t.pending = make(map[uint64][]hiddenDamageHit)
	}
	waiting := t.pending[targetID]
	if len(waiting) > 0 && hit.meta.Timestamp-waiting[0].meta.Timestamp > hiddenDamageMaxWaitCs {
		waiting = waiting[:0]
	}
	t.pending[targetID] = append(waiting, hit)
}

func (t *hiddenDamageTracker) notePlainDamage(targetID uint64, damage float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.plain == nil {
		t.plain = make(map[uint64]float64)
	}
	t.plain[targetID] += damage
}

// resolve records the target's new HP and returns the hits waiting for it,
// sharing the HP drop between them.
func (t *hiddenDamageTracker) resolve(targetID uint64, currentHP float64, at int64) []resolvedHiddenDamage {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lastHP == nil {
		t.lastHP = make(map[uint64]float64)
	}
	previousHP, known := t.lastHP[targetID]
	t.lastHP[targetID] = currentHP
	waiting := t.pending[targetID]
	plain := t.plain[targetID]
	delete(t.pending, targetID)
	delete(t.plain, targetID)
	if !known || len(waiting) == 0 || at-waiting[0].meta.Timestamp > hiddenDamageMaxWaitCs {
		return nil
	}

	// Regeneration can outweigh a weak hit; such a hit still counts, at 0.
	share := (previousHP - currentHP - plain) / float64(len(waiting))
	if share < 0 {
		share = 0
	}
	resolved := make([]resolvedHiddenDamage, 0, len(waiting))
	for _, hit := range waiting {
		resolved = append(resolved, resolvedHiddenDamage{targetID: targetID, hit: hit, damage: float32(share)})
	}
	return resolved
}

func (t *hiddenDamageTracker) forget(targetID uint64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.lastHP, targetID)
	delete(t.pending, targetID)
	delete(t.plain, targetID)
}

// resolveHiddenDamage turns the hits waiting for this HP update into damage
// records. It must run before the update is applied to the boss HP state, so
// the HP drop finds its damage already recorded.
func (a *App) resolveHiddenDamage(pkt *packet.GamePacket) {
	currentHP, ok := parseEntityProperties(pkt.Msg)[28]
	if !ok {
		return
	}
	for _, resolved := range a.hiddenDamage.resolve(pkt.Id, currentHP, packetCentiseconds(pkt)) {
		hit := resolved.hit
		a.addDamage(hit.attackerID, resolved.targetID, hit.skillID, resolved.damage, hit.critical, hit.meta)
	}
}
