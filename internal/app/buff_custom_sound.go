package app

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	customBuffSoundDirName  = "buff-sounds"
	maxCustomBuffSoundBytes = 8 << 20
	// A picked sound is stored before its rule is saved, so recent files are
	// kept even when no rule refers to them yet.
	customBuffSoundGracePeriod = time.Hour
)

// CustomBuffSound identifies a reminder sound: the default tone, a shipped
// sounds/ file ("builtin") or a file the user picked ("custom").
type CustomBuffSound struct {
	Kind string `json:"kind"`
	File string `json:"file"`
	Name string `json:"name"`
}

func customBuffSoundDirectory() string {
	return filepath.Join(userDataDirectory(), customBuffSoundDirName)
}

func isWavData(data []byte) bool {
	return len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE"
}

func validateCustomBuffSound(data []byte) error {
	if len(data) > maxCustomBuffSoundBytes {
		return fmt.Errorf("提示音文件不能超过 %d MB", maxCustomBuffSoundBytes>>20)
	}
	if !isWavData(data) {
		return errors.New("仅支持 WAV 格式的提示音")
	}
	return nil
}

// storeCustomBuffSound saves WAV bytes in dir under a name derived from their
// content, so the same sound is stored once and names never collide.
func storeCustomBuffSound(dir string, data []byte) (string, error) {
	if err := validateCustomBuffSound(data); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:8]) + ".wav"
	path := filepath.Join(dir, name)
	if info, err := os.Stat(path); err == nil && info.Size() == int64(len(data)) {
		// Refresh the timestamp so a re-picked sound gets a new grace period.
		now := time.Now()
		_ = os.Chtimes(path, now, now)
		return name, nil
	}
	if err := writeFileAtomic(path, data); err != nil {
		return "", fmt.Errorf("保存提示音失败: %w", err)
	}
	return name, nil
}

// customBuffSoundPath returns where a non-default sound lives, or "" for the
// default tone and for names that are not plain sound file names.
func customBuffSoundPath(soundDir, kind, file string) string {
	switch kind {
	case customBuffSoundBuiltin:
		builtinDir := resolveSoundDir()
		if builtinDir == "" || file == "" || file != filepath.Base(file) {
			return ""
		}
		return filepath.Join(builtinDir, file)
	case customBuffSoundCustom:
		if !customBuffSoundFilePattern.MatchString(file) {
			return ""
		}
		return filepath.Join(soundDir, file)
	}
	return ""
}

func customBuffSoundAvailable(soundDir string, rule CustomBuffRule) bool {
	if rule.SoundKind == customBuffSoundDefault {
		return true
	}
	path := customBuffSoundPath(soundDir, rule.SoundKind, rule.SoundFile)
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// playCustomBuffSound plays a reminder sound without blocking the caller. A
// missing or unreadable file falls back to the default tone so the reminder
// is never silent.
func playCustomBuffSound(soundDir, kind, file string, volume int) {
	go func() {
		if path := customBuffSoundPath(soundDir, kind, file); path != "" {
			data, err := os.ReadFile(path)
			if err == nil {
				playWavData(path, data, volume)
				return
			}
			logger.Printf("[CustomBuff] 读取提示音失败，改用默认提示音: %s, error: %v", path, err)
		}
		playWavData("默认提示音", defaultCustomBuffSound(), volume)
	}()
}

// pruneSoundsLocked deletes stored sounds no rule refers to. The caller must
// hold m.mu.
func (m *CustomBuffManager) pruneSoundsLocked() {
	entries, err := os.ReadDir(m.soundDir)
	if err != nil {
		return
	}
	referenced := make(map[string]struct{}, len(m.rules))
	for _, rule := range m.rules {
		if rule.SoundKind == customBuffSoundCustom {
			referenced[rule.SoundFile] = struct{}{}
		}
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !customBuffSoundFilePattern.MatchString(name) {
			continue
		}
		if _, used := referenced[name]; used {
			continue
		}
		info, err := entry.Info()
		if err != nil || m.now().Sub(info.ModTime()) < customBuffSoundGracePeriod {
			continue
		}
		if err := os.Remove(filepath.Join(m.soundDir, name)); err != nil {
			logger.Printf("[CustomBuff] 清理未使用的提示音失败: %s, error: %v", name, err)
		}
	}
}

// listBuiltinBuffSounds lists the WAV files shipped in the sounds/ directory.
func listBuiltinBuffSounds() []CustomBuffSound {
	dir := resolveSoundDir()
	if dir == "" {
		return []CustomBuffSound{}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []CustomBuffSound{}
	}
	sounds := make([]CustomBuffSound, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(name), ".wav") {
			continue
		}
		sounds = append(sounds, CustomBuffSound{Kind: customBuffSoundBuiltin, File: name, Name: builtinBuffSoundLabel(name)})
	}
	sort.Slice(sounds, func(i, j int) bool { return sounds[i].Name < sounds[j].Name })
	return sounds
}

// builtinBuffSoundLabel names a shipped sound. Status reminders are stored as
// "<condition ID>.wav", so those are labelled with the status name.
func builtinBuffSoundLabel(file string) string {
	stem := strings.TrimSuffix(file, filepath.Ext(file))
	if conditionID, err := strconv.ParseUint(stem, 10, 32); err == nil {
		if name := customBuffConditionName(uint32(conditionID)); name != "" {
			return fmt.Sprintf("%s (%s)", name, stem)
		}
	}
	return stem
}

var (
	defaultCustomBuffSoundOnce sync.Once
	defaultCustomBuffSoundData []byte
)

// defaultCustomBuffSound returns the built-in two-note reminder tone as a WAV.
func defaultCustomBuffSound() []byte {
	defaultCustomBuffSoundOnce.Do(func() {
		defaultCustomBuffSoundData = synthesizeReminderTone()
	})
	return defaultCustomBuffSoundData
}

func synthesizeReminderTone() []byte {
	const (
		sampleRate = 22050
		amplitude  = 0.35 * math.MaxInt16
		attack     = 0.005
		release    = 0.06
	)
	notes := []struct {
		frequency float64
		seconds   float64
	}{
		{frequency: 880, seconds: 0.13},
		{frequency: 0, seconds: 0.05},
		{frequency: 1318.5, seconds: 0.22},
	}

	samples := make([]int16, 0, sampleRate/2)
	for _, note := range notes {
		count := int(note.seconds * sampleRate)
		for i := 0; i < count; i++ {
			if note.frequency == 0 {
				samples = append(samples, 0)
				continue
			}
			t := float64(i) / sampleRate
			// Short fades at both ends keep the note from clicking.
			envelope := math.Min(1, t/attack) * math.Min(1, (note.seconds-t)/release)
			samples = append(samples, int16(amplitude*envelope*math.Sin(2*math.Pi*note.frequency*t)))
		}
	}

	dataLength := len(samples) * 2
	wav := make([]byte, 44+dataLength)
	copy(wav[0:4], "RIFF")
	binary.LittleEndian.PutUint32(wav[4:8], uint32(36+dataLength))
	copy(wav[8:12], "WAVE")
	copy(wav[12:16], "fmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)
	binary.LittleEndian.PutUint16(wav[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(wav[22:24], 1) // mono
	binary.LittleEndian.PutUint32(wav[24:28], sampleRate)
	binary.LittleEndian.PutUint32(wav[28:32], sampleRate*2)
	binary.LittleEndian.PutUint16(wav[32:34], 2)
	binary.LittleEndian.PutUint16(wav[34:36], 16)
	copy(wav[36:40], "data")
	binary.LittleEndian.PutUint32(wav[40:44], uint32(dataLength))
	for i, sample := range samples {
		binary.LittleEndian.PutUint16(wav[44+i*2:], uint16(sample))
	}
	return wav
}
