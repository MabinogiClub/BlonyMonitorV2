package packet

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"sync"

	"blonymonitorv2/internal/config"
)

// Hit damage encodings that follow the hit options since the 2026-12-09 (R149)
// client.
const (
	hitDamageEncodingPlain     = 0
	hitDamageEncodingEncrypted = 1

	encryptedHitDamageSize = 32
)

var (
	hitDamageCipherOnce  sync.Once
	hitDamageCipherBlock cipher.Block
	hitDamageCipherIV    []byte
	hitDamageCipherErr   error

	hitDamageDecryptFailure sync.Once
)

// hitDamageCipher returns the AES-256-CBC key schedule and IV from
// config.HitDamageKey / HitDamageIV, which are kept out of the source. The key
// is used as its ASCII bytes, not hex-decoded; the IV is hex.
func hitDamageCipher() (cipher.Block, []byte, error) {
	hitDamageCipherOnce.Do(func() {
		hitDamageCipherBlock, hitDamageCipherIV, hitDamageCipherErr = newHitDamageCipher(config.HitDamageKey, config.HitDamageIV)
	})
	return hitDamageCipherBlock, hitDamageCipherIV, hitDamageCipherErr
}

func newHitDamageCipher(key, ivHex string) (cipher.Block, []byte, error) {
	if key == "" || ivHex == "" {
		return nil, nil, fmt.Errorf("hit damage key or IV is not configured (BLONY_HIT_DAMAGE_KEY, BLONY_HIT_DAMAGE_IV)")
	}
	if len(key) != 32 {
		return nil, nil, fmt.Errorf("hit damage key has %d bytes, want 32", len(key))
	}
	iv, err := hex.DecodeString(ivHex)
	if err != nil || len(iv) != aes.BlockSize {
		return nil, nil, fmt.Errorf("hit damage IV must be %d hex-encoded bytes", aes.BlockSize)
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return nil, nil, err
	}
	return block, iv, nil
}

type hitDamage struct {
	damage     float32
	wound      float32
	manaDamage uint32
}

// decryptHitDamage decodes the 32-byte encrypted hit damage block. Each block
// starts a fresh CBC chain; the plaintext is four little-endian fields
// followed by 16 zero bytes (not PKCS#7).
func decryptHitDamage(ciphertext []byte) (hitDamage, error) {
	if len(ciphertext) != encryptedHitDamageSize {
		return hitDamage{}, fmt.Errorf("encrypted hit damage has %d bytes, want %d", len(ciphertext), encryptedHitDamageSize)
	}
	block, iv, err := hitDamageCipher()
	if err != nil {
		return hitDamage{}, err
	}
	var plain [encryptedHitDamageSize]byte
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain[:], ciphertext)
	for _, b := range plain[16:] {
		if b != 0 {
			return hitDamage{}, fmt.Errorf("encrypted hit damage has non-zero padding")
		}
	}
	// plain[12:16] is an extra field whose meaning is unknown.
	hit := hitDamage{
		damage:     math.Float32frombits(binary.LittleEndian.Uint32(plain[0:])),
		wound:      math.Float32frombits(binary.LittleEndian.Uint32(plain[4:])),
		manaDamage: binary.LittleEndian.Uint32(plain[8:]),
	}
	if !isFinite32(hit.damage) || !isFinite32(hit.wound) {
		return hitDamage{}, fmt.Errorf("encrypted hit damage decoded to non-finite values")
	}
	return hit, nil
}

// parseEncodedHitDamage reads the damage fields after the hit options in the
// R149 layout and returns how many message elements they used:
//
//	byte 0, float damage, float wound, int manaDamage, int extra
//	byte 1, int declaredLength, bin[declaredLength]
func parseEncodedHitDamage(msg Message) (hitDamage, int, error) {
	if len(msg) < 1 || msg[0].Type() != MessageElemTypeByte {
		return hitDamage{}, 0, fmt.Errorf("hit damage encoding is missing")
	}
	switch encoding := msg[0].Data().(uint8); encoding {
	case hitDamageEncodingPlain:
		if len(msg) < 5 ||
			msg[1].Type() != MessageElemTypeFloat ||
			msg[2].Type() != MessageElemTypeFloat ||
			msg[3].Type() != MessageElemTypeInt ||
			msg[4].Type() != MessageElemTypeInt {
			return hitDamage{}, 0, fmt.Errorf("plain hit damage has unexpected layout")
		}
		return hitDamage{
			damage:     msg[1].Data().(float32),
			wound:      msg[2].Data().(float32),
			manaDamage: msg[3].Data().(uint32),
		}, 5, nil
	case hitDamageEncodingEncrypted:
		if len(msg) < 3 || msg[1].Type() != MessageElemTypeInt || msg[2].Type() != MessageElemTypeBin {
			return hitDamage{}, 0, fmt.Errorf("encrypted hit damage has unexpected layout")
		}
		ciphertext := msg[2].Data().([]byte)
		if declared := msg[1].Data().(uint32); int(declared) != len(ciphertext) {
			return hitDamage{}, 3, fmt.Errorf("encrypted hit damage declares %d bytes but has %d", declared, len(ciphertext))
		}
		hit, err := decryptHitDamage(ciphertext)
		return hit, 3, err
	default:
		return hitDamage{}, 0, fmt.Errorf("unknown hit damage encoding %d", encoding)
	}
}

func isFinite32(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
