package app

import (
	"bytes"
	"encoding/hex"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"blonymonitorv2/internal/config"
	"blonymonitorv2/internal/packet"
)

const (
	hiddenDamageDummyID    = 4767482418755056
	hiddenDamageAttackerID = 4503599638666428
)

// A training dummy's HP update before and after Flandre's skill 20017 hit,
// captured on the 2026-12-09 client (HP 99758432 -> 99675240).
const (
	hiddenDamageHPBeforeHex = "1c000104030000000a030000000b050000803f030000000c050000803f030000000d050000803f030000000e050000803f030000001c052c46be4c030000001e0520bcbe4c030000001f0500000000030000001d055bbabe4c03000000d0050000000003000000d10500000000030000000003000000000300000000030000000003000000000300000000"
	hiddenDamageHitHex      = "0b00030006c684030000000001010100010101000300000002030000004c07004c000079240010000000ac5cbc3d0e00030006c684040010000000ac5cbc0172020258024e31020000020012040010f000000af5f0030000012001000101030013130d030000260d03000022ac0300000089070089000079240010f000000af5f07a1400030006c684040010f000000af5f00101020bb80259da02000002000003080000200101030000002007002079b647dc89dd2851a4907e3f1ce33c1e87d3ec400efd876161eaf89a20abd9090300000000050000dec2050000b0c201200300000000040010000000ac5cbc0300000009040010000000ac5cbc0100"
	hiddenDamageHPAfterHex  = "1c000104030000000a030000000b050000803f030000000c050000803f030000000d050000803f030000000e050000803f030000001c058d1dbe4c030000001e0520bcbe4c030000001f0500000000030000001d05aeb3be4c03000000d0050000000003000000d10500000000030000000003000000000300000000030000000003000000000300000000"
)

func capturedPacket(t *testing.T, op uint32, id uint64, at time.Time, rawHex string) *packet.GamePacket {
	t.Helper()
	raw, err := hex.DecodeString(rawHex)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := packet.NewMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return &packet.GamePacket{Op: op, Id: id, At: at, Msg: msg}
}

func TestEncryptedHitDamageIsDecrypted(t *testing.T) {
	if config.HitDamageKey == "" || config.HitDamageIV == "" {
		t.Skip("hit damage key unavailable: set BLONY_HIT_DAMAGE_KEY and BLONY_HIT_DAMAGE_IV in .env")
	}
	a := NewApp()
	primeTestResourceName(t, skillNameCache, 20017)
	at := time.Date(2026, 12, 9, 17, 57, 41, 23_000_000, time.Local)

	a.processPacket(capturedPacket(t, opcodeCombatAction, 3458764513820540928, at, hiddenDamageHitHex))

	if len(a.damages) != 1 {
		t.Fatalf("damage records = %d, want 1", len(a.damages))
	}
	if a.IsDamageFallbackActive() {
		t.Fatal("decrypted hit reported as an HP-drop fallback")
	}
	record := a.damages[0]
	if record.SkillID != 20017 || record.AttackerID != strconv.FormatUint(hiddenDamageAttackerID, 10) || math.Abs(record.RawDamage-83193.13) > 0.01 {
		t.Fatalf("damage record = %+v, want skill 20017 for 83193.13", record)
	}
}

func TestUndecryptableHitDamageComesFromTheTargetsHPDrop(t *testing.T) {
	a := NewApp()
	primeTestResourceName(t, skillNameCache, 20017)
	at := time.Date(2026, 12, 9, 17, 57, 40, 920_000_000, time.Local)
	// Breaking the ciphertext stands in for a client update that changes the key.
	undecryptableHitHex := strings.Replace(hiddenDamageHitHex, "2079b647dc", "2000b647dc", 1)

	a.processPacket(capturedPacket(t, opcodeEntityProperty, hiddenDamageDummyID, at, hiddenDamageHPBeforeHex))
	a.processPacket(capturedPacket(t, opcodeCombatAction, 3458764513820540928, at.Add(103*time.Millisecond), undecryptableHitHex))
	if len(a.damages) != 0 {
		t.Fatalf("hidden hit recorded before the HP update: %+v", a.damages)
	}
	if !a.IsDamageFallbackActive() {
		t.Fatal("HP-drop fallback not reported")
	}
	a.processPacket(capturedPacket(t, opcodeEntityProperty, hiddenDamageDummyID, at.Add(103*time.Millisecond), hiddenDamageHPAfterHex))

	if len(a.damages) != 1 {
		t.Fatalf("damage records = %d, want 1", len(a.damages))
	}
	record := a.damages[0]
	if record.SkillID != 20017 || record.IsCritical || math.Abs(record.RawDamage-83192) > 1 {
		t.Fatalf("damage record = %+v, want skill 20017 for 83192", record)
	}
}

func TestHiddenDamageTrackerSharesTheDropAndSkipsPlainDamage(t *testing.T) {
	var tracker hiddenDamageTracker
	tracker.resolve(7, 10000, 0)
	tracker.queue(7, hiddenDamageHit{skillID: 1, meta: DamageEventMeta{Timestamp: 10}})
	tracker.queue(7, hiddenDamageHit{skillID: 2, meta: DamageEventMeta{Timestamp: 10}})
	tracker.notePlainDamage(7, 1000)

	resolved := tracker.resolve(7, 6000, 11)
	if len(resolved) != 2 || resolved[0].damage != 1500 || resolved[1].damage != 1500 {
		t.Fatalf("resolved = %+v, want two hits of 1500", resolved)
	}
	if again := tracker.resolve(7, 6000, 12); len(again) != 0 {
		t.Fatalf("hits resolved twice: %+v", again)
	}
}

func TestHiddenDamageTrackerDropsHitsWithoutATimelyHPUpdate(t *testing.T) {
	var tracker hiddenDamageTracker
	tracker.resolve(7, 10000, 0)
	tracker.queue(7, hiddenDamageHit{meta: DamageEventMeta{Timestamp: 10}})
	if resolved := tracker.resolve(7, 5000, 10+hiddenDamageMaxWaitCs+1); len(resolved) != 0 {
		t.Fatalf("stale hit resolved: %+v", resolved)
	}

	// Without a known previous HP there is nothing to measure the hit by.
	tracker.queue(8, hiddenDamageHit{meta: DamageEventMeta{Timestamp: 10}})
	if resolved := tracker.resolve(8, 5000, 11); len(resolved) != 0 {
		t.Fatalf("hit on a target without known HP resolved: %+v", resolved)
	}
}
