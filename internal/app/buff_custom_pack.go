package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// A custom buff pack is a zip holding rules.json plus the user-supplied
// sounds the rules refer to, so a shared pack works on another machine.
const (
	customBuffPackFormat    = "blonymonitor-custom-buffs"
	customBuffPackVersion   = 1
	customBuffPackExtension = ".bmbuff"
	customBuffPackManifest  = "rules.json"
	customBuffPackSoundDir  = "sounds/"

	maxCustomBuffPackBytes     = 64 << 20
	maxCustomBuffManifestBytes = 1 << 20
)

type customBuffPackFile struct {
	Format     string           `json:"format"`
	Version    int              `json:"version"`
	ExportedAt string           `json:"exportedAt"`
	Rules      []CustomBuffRule `json:"rules"`
}

// customBuffPack is a parsed pack that has not been applied yet.
type customBuffPack struct {
	fileName string
	rules    []CustomBuffRule
	// sounds maps the sound file names used by rules to their WAV bytes.
	sounds  map[string][]byte
	skipped int
}

// CustomBuffImportPreview describes the pack the user picked for import.
type CustomBuffImportPreview struct {
	Selected   bool   `json:"selected"`
	FileName   string `json:"fileName"`
	RuleCount  int    `json:"ruleCount"`
	SoundCount int    `json:"soundCount"`
	Skipped    int    `json:"skipped"`
}

// CustomBuffImportResult reports what applying a pack changed.
type CustomBuffImportResult struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
	Skipped int `json:"skipped"`
}

// buildCustomBuffPack serializes rules and their custom sounds into a pack.
func buildCustomBuffPack(rules []CustomBuffRule, soundDir string, exportedAt time.Time) ([]byte, error) {
	exported := make([]CustomBuffRule, 0, len(rules))
	sounds := make(map[string][]byte)
	for _, rule := range rules {
		// IDs only identify rules on this machine; importing assigns new ones.
		rule.ID = ""
		if rule.SoundKind == customBuffSoundCustom {
			if _, loaded := sounds[rule.SoundFile]; !loaded {
				data, err := os.ReadFile(customBuffSoundPath(soundDir, rule.SoundKind, rule.SoundFile))
				if err != nil || validateCustomBuffSound(data) != nil {
					// The sound is gone; share the rule with the default tone
					// instead of a reference nobody can resolve.
					rule.SoundKind, rule.SoundFile, rule.SoundName = customBuffSoundDefault, "", ""
				} else {
					sounds[rule.SoundFile] = data
				}
			}
		}
		exported = append(exported, rule)
	}

	manifest, err := json.MarshalIndent(customBuffPackFile{
		Format:     customBuffPackFormat,
		Version:    customBuffPackVersion,
		ExportedAt: exportedAt.Format(time.RFC3339),
		Rules:      exported,
	}, "", "  ")
	if err != nil {
		return nil, err
	}

	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	writeEntry := func(name string, data []byte) error {
		entry, err := archive.Create(name)
		if err != nil {
			return err
		}
		_, err = entry.Write(data)
		return err
	}
	if err := writeEntry(customBuffPackManifest, manifest); err != nil {
		return nil, err
	}
	for name, data := range sounds {
		if err := writeEntry(customBuffPackSoundDir+name, data); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// readZipEntry reads one archive entry, refusing anything larger than limit
// regardless of the size the archive claims.
func readZipEntry(file *zip.File, limit int64) ([]byte, error) {
	if file.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("%s 过大", file.Name)
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s 过大", file.Name)
	}
	return data, nil
}

// parseCustomBuffPack validates a pack received from another user. Rules that
// do not validate are skipped; a missing or invalid sound downgrades its rule
// to the default tone.
func parseCustomBuffPack(data []byte) (*customBuffPack, error) {
	if len(data) > maxCustomBuffPackBytes {
		return nil, fmt.Errorf("配置包不能超过 %d MB", maxCustomBuffPackBytes>>20)
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("不是有效的自定义 Buff 配置包")
	}
	entries := make(map[string]*zip.File, len(archive.File))
	for _, file := range archive.File {
		entries[file.Name] = file
	}

	manifestEntry := entries[customBuffPackManifest]
	if manifestEntry == nil {
		return nil, errors.New("不是有效的自定义 Buff 配置包")
	}
	manifestData, err := readZipEntry(manifestEntry, maxCustomBuffManifestBytes)
	if err != nil {
		return nil, fmt.Errorf("读取配置包失败: %w", err)
	}
	var manifest customBuffPackFile
	if err := json.Unmarshal(manifestData, &manifest); err != nil || manifest.Format != customBuffPackFormat {
		return nil, errors.New("不是有效的自定义 Buff 配置包")
	}
	if manifest.Version > customBuffPackVersion {
		return nil, errors.New("该配置包由更新的版本导出，请先升级 BlonyMonitor")
	}

	pack := &customBuffPack{sounds: make(map[string][]byte)}
	remainingSoundBytes := int64(maxCustomBuffPackBytes)
	for _, rule := range manifest.Rules {
		if len(pack.rules) == maxCustomBuffRules {
			pack.skipped++
			continue
		}
		rule.ID = ""
		normalized, err := normalizeCustomBuffRule(rule)
		if err != nil {
			pack.skipped++
			continue
		}
		if normalized.SoundKind == customBuffSoundCustom {
			if _, loaded := pack.sounds[normalized.SoundFile]; !loaded {
				// The name was validated as a bare file name, so this lookup
				// cannot be steered to another entry.
				entry := entries[customBuffPackSoundDir+normalized.SoundFile]
				var sound []byte
				if entry != nil {
					sound, err = readZipEntry(entry, min(maxCustomBuffSoundBytes, remainingSoundBytes))
				}
				if entry == nil || err != nil || validateCustomBuffSound(sound) != nil {
					normalized.SoundKind, normalized.SoundFile, normalized.SoundName = customBuffSoundDefault, "", ""
				} else {
					pack.sounds[normalized.SoundFile] = sound
					remainingSoundBytes -= int64(len(sound))
				}
			}
		}
		pack.rules = append(pack.rules, normalized)
	}
	if len(pack.rules) == 0 {
		return nil, errors.New("配置包里没有可导入的规则")
	}
	return pack, nil
}

// sameCustomBuffReminder reports whether two rules remind about the same
// thing, in which case importing one replaces the other.
func sameCustomBuffReminder(a, b CustomBuffRule) bool {
	return a.ConditionID == b.ConditionID && a.Target == b.Target &&
		normalizeCustomBuffTargetName(a.TargetName) == normalizeCustomBuffTargetName(b.TargetName) &&
		a.Trigger == b.Trigger && a.ThresholdSec == b.ThresholdSec && a.StackThreshold == b.StackThreshold
}

// ExportPack serializes the current rules.
func (m *CustomBuffManager) ExportPack() ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.rules) == 0 {
		return nil, errors.New("还没有可导出的自定义规则")
	}
	return buildCustomBuffPack(m.rules, m.soundDir, m.now())
}

// StageImport parses a pack and keeps it until ApplyImport or the next
// StageImport.
func (m *CustomBuffManager) StageImport(path string) (CustomBuffImportPreview, error) {
	info, err := os.Stat(path)
	if err != nil {
		return CustomBuffImportPreview{}, fmt.Errorf("读取配置包失败: %w", err)
	}
	if info.Size() > maxCustomBuffPackBytes {
		return CustomBuffImportPreview{}, fmt.Errorf("配置包不能超过 %d MB", maxCustomBuffPackBytes>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return CustomBuffImportPreview{}, fmt.Errorf("读取配置包失败: %w", err)
	}
	pack, err := parseCustomBuffPack(data)
	if err != nil {
		return CustomBuffImportPreview{}, err
	}
	pack.fileName = filepath.Base(path)

	m.mu.Lock()
	m.pendingImport = pack
	m.mu.Unlock()
	return CustomBuffImportPreview{
		Selected:   true,
		FileName:   pack.fileName,
		RuleCount:  len(pack.rules),
		SoundCount: len(pack.sounds),
		Skipped:    pack.skipped,
	}, nil
}

// ApplyImport adds the staged pack to the rules. With replace, the existing
// rules are discarded first; otherwise an imported rule replaces an existing
// rule that reminds about the same thing.
func (m *CustomBuffManager) ApplyImport(replace bool) (CustomBuffImportResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	pack := m.pendingImport
	if pack == nil {
		return CustomBuffImportResult{}, errors.New("请先选择要导入的配置包")
	}

	storedNames := make(map[string]string, len(pack.sounds))
	for name, data := range pack.sounds {
		stored, err := storeCustomBuffSound(m.soundDir, data)
		if err != nil {
			return CustomBuffImportResult{}, err
		}
		storedNames[name] = stored
	}

	previous := append([]CustomBuffRule(nil), m.rules...)
	result := CustomBuffImportResult{Skipped: pack.skipped}
	rules := append([]CustomBuffRule(nil), m.rules...)
	if replace {
		rules = rules[:0]
	}
	for _, rule := range pack.rules {
		if rule.SoundKind == customBuffSoundCustom {
			rule.SoundFile = storedNames[rule.SoundFile]
		}
		index := -1
		for i := range rules {
			if sameCustomBuffReminder(rules[i], rule) {
				index = i
				break
			}
		}
		if index >= 0 {
			// Same status, target and timing: what is tracked stays valid.
			rule.ID = rules[index].ID
			rules[index] = rule
			result.Updated++
			continue
		}
		if len(rules) >= maxCustomBuffRules {
			result.Skipped++
			continue
		}
		rule.ID = newCustomBuffRuleID()
		rules = append(rules, rule)
		result.Added++
	}

	m.rules = rules
	if err := m.saveLocked(); err != nil {
		m.rules = previous
		return CustomBuffImportResult{}, err
	}
	m.pendingImport = nil

	kept := make(map[string]struct{}, len(rules))
	for _, rule := range rules {
		kept[rule.ID] = struct{}{}
	}
	m.forgetLocked(func(key customBuffKey, _ uint32) bool {
		_, keep := kept[key.ruleID]
		return !keep
	})
	return result, nil
}
