package packet

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// Captured from 0x7936 on the 2026-12-09 client: Flandre hits a training
// dummy with skill 20017; the hit's damage is sent encrypted.
const hiddenDamageCombatActionHex = "0b00030006c684030000000001010100010101000300000002030000004c07004c000079240010000000ac5cbc3d0e00030006c684040010000000ac5cbc0172020258024e31020000020012040010f000000af5f0030000012001000101030013130d030000260d03000022ac0300000089070089000079240010f000000af5f07a1400030006c684040010f000000af5f00101020bb80259da02000002000003080000200101030000002007002079b647dc89dd2851a4907e3f1ce33c1e87d3ec400efd876161eaf89a20abd9090300000000050000dec2050000b0c201200300000000040010000000ac5cbc0300000009040010000000ac5cbc0100"

func TestParseCombatActionPackPacketReadsHiddenDamageHit(t *testing.T) {
	raw, err := hex.DecodeString(hiddenDamageCombatActionHex)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := NewMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	pack, err := ParseCombatActionPackPacket(&GamePacket{Op: 0x7936, Msg: msg})
	if err != nil {
		t.Fatal(err)
	}
	if len(pack.SubPackets) != 2 {
		t.Fatalf("sub packets = %d, want 2", len(pack.SubPackets))
	}
	attacker, target := pack.SubPackets[0], pack.SubPackets[1]
	if attacker.Hit != nil || attacker.EntityId != 4503599638666428 || attacker.SkillId != 20017 {
		t.Fatalf("attacker sub packet = %+v", attacker)
	}
	if target.Hit == nil || !target.Hit.DamageHidden || target.Hit.Damage != 0 {
		t.Fatalf("target hit = %+v, want a hidden-damage hit", target.Hit)
	}
	if target.EntityId != 4767482418755056 || target.Hit.Options&CombatActionHitOptionsCritical != 0 {
		t.Fatalf("target sub packet = %+v", target)
	}
}
