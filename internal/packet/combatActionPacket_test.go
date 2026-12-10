package packet

import (
	"bytes"
	"encoding/hex"
	"math"
	"strings"
	"testing"
)

// Captured from 0x7936 on the 2026-12-09 client: Flandre hits a training
// dummy with skill 20017; the hit's damage is sent encrypted. The dummy's HP
// dropped by 83192.
const encryptedDamageCombatActionHex = "0b00030006c684030000000001010100010101000300000002030000004c07004c000079240010000000ac5cbc3d0e00030006c684040010000000ac5cbc0172020258024e31020000020012040010f000000af5f0030000012001000101030013130d030000260d03000022ac0300000089070089000079240010f000000af5f07a1400030006c684040010f000000af5f00101020bb80259da02000002000003080000200101030000002007002079b647dc89dd2851a4907e3f1ce33c1e87d3ec400efd876161eaf89a20abd9090300000000050000dec2050000b0c201200300000000040010000000ac5cbc0300000009040010000000ac5cbc0100"

const encryptedDamageCiphertextHex = "79b647dc89dd2851a4907e3f1ce33c1e87d3ec400efd876161eaf89a20abd909"

// requireHitDamageKey skips tests that need the real key, which is only
// available from .env or the environment.
func requireHitDamageKey(t *testing.T) {
	t.Helper()
	if _, _, err := hitDamageCipher(); err != nil {
		t.Skipf("hit damage key unavailable: %v", err)
	}
}

func parseCombatActionHex(t *testing.T, rawHex string) *CombatActionPackPacket {
	t.Helper()
	raw, err := hex.DecodeString(rawHex)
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
	return pack
}

func TestParseCombatActionPackPacketDecryptsHitDamage(t *testing.T) {
	requireHitDamageKey(t)
	pack := parseCombatActionHex(t, encryptedDamageCombatActionHex)
	if len(pack.SubPackets) != 2 {
		t.Fatalf("sub packets = %d, want 2", len(pack.SubPackets))
	}
	attacker, target := pack.SubPackets[0], pack.SubPackets[1]
	if attacker.Hit != nil || attacker.EntityId != 4503599638666428 || attacker.SkillId != 20017 {
		t.Fatalf("attacker sub packet = %+v", attacker)
	}
	if target.Hit == nil || target.Hit.DamageHidden {
		t.Fatalf("target hit = %+v, want a decrypted hit", target.Hit)
	}
	if math.Abs(float64(target.Hit.Damage)-83193.13) > 0.01 || target.Hit.Wound != 13673 || target.Hit.ManaDamage != 0 {
		t.Fatalf("target hit = %+v, want 83193.13 damage and 13673 wound", target.Hit)
	}
	if target.EntityId != 4767482418755056 || target.Hit.Options&CombatActionHitOptionsCritical != 0 {
		t.Fatalf("target sub packet = %+v", target)
	}
}

func TestParseCombatActionPackPacketFallsBackWhenDecryptionFails(t *testing.T) {
	// Flipping a ciphertext byte breaks the zero padding, as a changed key would.
	corrupted := strings.Replace(encryptedDamageCombatActionHex, encryptedDamageCiphertextHex,
		"00"+encryptedDamageCiphertextHex[2:], 1)
	pack := parseCombatActionHex(t, corrupted)
	target := pack.SubPackets[1]
	if target.Hit == nil || !target.Hit.DamageHidden || target.Hit.Damage != 0 {
		t.Fatalf("target hit = %+v, want a hidden-damage hit", target.Hit)
	}
}

func TestDecryptHitDamageKnownSyntheticVector(t *testing.T) {
	requireHitDamageKey(t)
	ciphertext, _ := hex.DecodeString("842416af10bfcd73f61b855b1f9558b4029d3beeecb754cc6b9eadfa99b8938b")
	hit, err := decryptHitDamage(ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	if hit.damage != 12345.625 || hit.wound != 12.5 || hit.manaDamage != 9 {
		t.Fatalf("decrypted = %+v, want 12345.625 / 12.5 / 9", hit)
	}
}

func TestNewHitDamageCipherRejectsMissingOrMalformedConfig(t *testing.T) {
	validKey := strings.Repeat("k", 32)
	validIV := strings.Repeat("00", 16)
	for _, tc := range []struct{ name, key, iv string }{
		{"missing key", "", validIV},
		{"missing IV", validKey, ""},
		{"short key", validKey[:16], validIV},
		{"IV not hex", validKey, strings.Repeat("zz", 16)},
		{"short IV", validKey, "00"},
	} {
		if _, _, err := newHitDamageCipher(tc.key, tc.iv); err == nil {
			t.Errorf("%s: newHitDamageCipher() succeeded", tc.name)
		}
	}
	if _, _, err := newHitDamageCipher(validKey, validIV); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestParseEncodedHitDamageReadsPlainEncoding(t *testing.T) {
	msg := Message{
		NewMessageElemByte(0),
		NewMessageElemFloat(1234.5),
		NewMessageElemFloat(10),
		NewMessageElemInt(3),
		NewMessageElemInt(7),
	}
	hit, used, err := parseEncodedHitDamage(msg)
	if err != nil {
		t.Fatal(err)
	}
	if used != 5 || hit.damage != 1234.5 || hit.wound != 10 || hit.manaDamage != 3 {
		t.Fatalf("plain hit = %+v used %d", hit, used)
	}
}
