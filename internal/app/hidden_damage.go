package app

import (
	"sync"

	"blonymonitorv2/internal/packet"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// hiddenDamageMaxWaitCs bounds how long a hit waits for its target's HP
// update; the server sends that update right after the combat action.
const hiddenDamageMaxWaitCs = 200

// hiddenDamageHit is a combat action hit whose encrypted damage could not be
// decrypted (e.g. after a client update changed the key).
type hiddenDamageHit struct {
	attackerID uint64
	skillID    uint16
	critical   bool
	meta       DamageEventMeta
}

// hiddenDamageTracker estimates undecryptable hit damage from the HP drop in
// the target's next HP update (0x7532).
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

// noteDamageFallback records that hit damage is being estimated from HP drops
// and tells the frontend the first time it happens.
func (a *App) noteDamageFallback() {
	if a.damageFallback.Swap(true) {
		return
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "damage-fallback", true)
	}
}

// IsDamageFallbackActive reports whether any hit damage in this run had to be
// estimated from HP drops because it could not be decrypted.
func (a *App) IsDamageFallbackActive() bool {
	return a.damageFallback.Load()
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
