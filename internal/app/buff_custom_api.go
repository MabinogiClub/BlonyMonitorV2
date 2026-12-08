package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"blonymonitorv2/db"
	"blonymonitorv2/internal/packet"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var errCustomBuffUnavailable = errors.New("自定义 Buff 配置尚未就绪")

// customBuffTargetUnsafe classifies an entity for custom reminders: the local
// character, a monster ("boss"), or "" for everything else (other players,
// pets and summons). The caller must hold a.mu.
func (a *App) customBuffTargetUnsafe(entityID string) string {
	if a.selfId != "" && entityID == a.selfId {
		return customBuffTargetSelf
	}
	entity := a.entities[entityID]
	if entity == nil || entity.IsPC || entity.OwnerID != 0 {
		return ""
	}
	return customBuffTargetBoss
}

// notifyCustomBuffUnsafe forwards a status change to the custom reminder
// rules. stacks is 0 when unknown. restored marks a status that was already
// active when first seen. The caller must hold a.mu.
func (a *App) notifyCustomBuffUnsafe(entityID uint64, conditionID uint32, enabled bool, disableAt, durationSec int64, stacks int, restored bool) {
	if a.customBuffMgr == nil {
		return
	}
	entityKey := strconv.FormatUint(entityID, 10)
	target := a.customBuffTargetUnsafe(entityKey)
	if target == customBuffTargetSelf {
		a.customBuffMgr.NoteSelfCondition(conditionID, enabled, disableAt)
	}
	// Most statuses have no rule; stop before the name lookup, since this
	// runs for every status packet.
	if target == "" || !a.customBuffMgr.WatchesCondition(conditionID, target) {
		return
	}
	name := a.getEntityNameUnsafe(entityKey)
	if target == customBuffTargetBoss {
		// Monster packets carry an internal name; the localized one comes
		// from the race.
		name = a.targetDisplayNameUnsafe(entityKey, name)
	}
	if enabled && durationSec <= 0 {
		// Not every status reports its duration; the end time still tells
		// how long it lasts, within the clock difference to the server.
		durationSec = packet.RemainingSecondsUntil(disableAt, time.Now())
	}
	a.customBuffMgr.HandleCondition(customBuffEvent{
		ConditionID: conditionID,
		EntityID:    entityID,
		EntityName:  name,
		Target:      target,
		Enabled:     enabled,
		DisableAt:   disableAt,
		DurationSec: durationSec,
		Stacks:      stacks,
		Restored:    restored,
	})
}

// restoreCustomBuffConditions syncs the statuses listed in the local
// character's data packet (login, channel change) without announcing them as
// newly gained.
func (a *App) restoreCustomBuffConditions(characterData *packet.CharacterDataPacket) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, condition := range characterData.Conditions {
		if condition == nil {
			continue
		}
		a.notifyCustomBuffUnsafe(characterData.Id, condition.CCId, true, condition.DisableAt, condition.Duration,
			packet.ConditionStackCount(condition.Details), true)
	}
}

// syncCustomBuffSelfConditions tells the rules which statuses the local
// character already has, so a rule added mid-session shows the right state.
func (a *App) syncCustomBuffSelfConditions() {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.selfId == "" {
		return
	}
	entity := a.entities[a.selfId]
	entityID, err := strconv.ParseUint(a.selfId, 10, 64)
	if entity == nil || err != nil {
		return
	}
	for _, conditionID := range entity.Conditions {
		a.notifyCustomBuffUnsafe(entityID, conditionID, true, a.customBuffMgr.SelfConditionEnd(conditionID), 0, 0, true)
	}
}

// GetConditionCatalog lists the statuses from the client tables that a custom
// reminder can watch.
func (a *App) GetConditionCatalog() []db.ConditionCatalogEntry {
	catalog := db.GetConditionCatalog()
	if catalog == nil {
		return []db.ConditionCatalogEntry{}
	}
	return catalog
}

// GetCustomBuffRules returns the custom reminder rules with their live status.
func (a *App) GetCustomBuffRules() []CustomBuffRuleStatus {
	if a.customBuffMgr == nil {
		return []CustomBuffRuleStatus{}
	}
	return a.customBuffMgr.Statuses()
}

// SaveCustomBuffRule adds a custom reminder rule (empty ID) or updates one.
func (a *App) SaveCustomBuffRule(rule CustomBuffRule) (CustomBuffRule, error) {
	if a.customBuffMgr == nil {
		return rule, errCustomBuffUnavailable
	}
	saved, err := a.customBuffMgr.SaveRule(rule)
	if err != nil {
		return rule, err
	}
	a.syncCustomBuffSelfConditions()
	return saved, nil
}

// DeleteCustomBuffRule removes a custom reminder rule.
func (a *App) DeleteCustomBuffRule(ruleID string) error {
	if a.customBuffMgr == nil {
		return errCustomBuffUnavailable
	}
	return a.customBuffMgr.DeleteRule(ruleID)
}

// SetCustomBuffRuleEnabled switches a custom reminder rule's sound on or off.
func (a *App) SetCustomBuffRuleEnabled(ruleID string, enabled bool) error {
	if a.customBuffMgr == nil {
		return errCustomBuffUnavailable
	}
	return a.customBuffMgr.SetRuleEnabled(ruleID, enabled)
}

// GetBuiltinBuffSounds lists the shipped sounds a custom rule can use.
func (a *App) GetBuiltinBuffSounds() []CustomBuffSound {
	return listBuiltinBuffSounds()
}

// ChooseCustomBuffSound lets the user pick a WAV file and stores a copy for
// custom rules. The returned sound has an empty Kind when the dialog was
// cancelled.
func (a *App) ChooseCustomBuffSound() (CustomBuffSound, error) {
	if a.customBuffMgr == nil {
		return CustomBuffSound{}, errCustomBuffUnavailable
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "选择提示音（WAV）",
		Filters: []runtime.FileFilter{{DisplayName: "WAV 音频 (*.wav)", Pattern: "*.wav"}},
	})
	if err != nil {
		return CustomBuffSound{}, fmt.Errorf("打开文件选择框失败: %w", err)
	}
	if path == "" {
		return CustomBuffSound{}, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return CustomBuffSound{}, fmt.Errorf("读取提示音失败: %w", err)
	}
	if info.Size() > maxCustomBuffSoundBytes {
		return CustomBuffSound{}, fmt.Errorf("提示音文件不能超过 %d MB", maxCustomBuffSoundBytes>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return CustomBuffSound{}, fmt.Errorf("读取提示音失败: %w", err)
	}
	file, err := storeCustomBuffSound(a.customBuffMgr.soundDir, data)
	if err != nil {
		return CustomBuffSound{}, err
	}
	return CustomBuffSound{
		Kind: customBuffSoundCustom,
		File: file,
		Name: truncateRunes(filepath.Base(path), maxCustomBuffSoundNameRunes),
	}, nil
}

// PreviewCustomBuffSound plays a reminder sound at the current volume.
func (a *App) PreviewCustomBuffSound(sound CustomBuffSound) {
	if a.customBuffMgr == nil {
		return
	}
	playCustomBuffSound(a.customBuffMgr.soundDir, sound.Kind, sound.File, a.GetSoundVolume())
}

// ExportCustomBuffRules writes the custom rules and their sounds to a pack
// file chosen by the user. It returns the written path, or "" when cancelled.
func (a *App) ExportCustomBuffRules() (string, error) {
	if a.customBuffMgr == nil {
		return "", errCustomBuffUnavailable
	}
	data, err := a.customBuffMgr.ExportPack()
	if err != nil {
		return "", err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出自定义 Buff 配置",
		DefaultFilename: "BlonyMonitor-自定义Buff-" + time.Now().Format("20060102") + customBuffPackExtension,
		Filters:         []runtime.FileFilter{{DisplayName: "BlonyMonitor Buff 配置包 (*.bmbuff)", Pattern: "*" + customBuffPackExtension}},
	})
	if err != nil {
		return "", fmt.Errorf("打开保存对话框失败: %w", err)
	}
	if path == "" {
		return "", nil
	}
	if filepath.Ext(path) == "" {
		path += customBuffPackExtension
	}
	if err := writeFileAtomic(path, data); err != nil {
		return "", fmt.Errorf("导出失败: %w", err)
	}
	return path, nil
}

// ChooseCustomBuffImport lets the user pick a pack and reports what it
// contains. Nothing changes until ApplyCustomBuffImport; Selected is false
// when the dialog was cancelled.
func (a *App) ChooseCustomBuffImport() (CustomBuffImportPreview, error) {
	if a.customBuffMgr == nil {
		return CustomBuffImportPreview{}, errCustomBuffUnavailable
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "导入自定义 Buff 配置",
		Filters: []runtime.FileFilter{
			{DisplayName: "BlonyMonitor Buff 配置包 (*.bmbuff;*.zip)", Pattern: "*" + customBuffPackExtension + ";*.zip"},
		},
	})
	if err != nil {
		return CustomBuffImportPreview{}, fmt.Errorf("打开文件选择框失败: %w", err)
	}
	if path == "" {
		return CustomBuffImportPreview{}, nil
	}
	return a.customBuffMgr.StageImport(path)
}

// ApplyCustomBuffImport applies the pack picked by ChooseCustomBuffImport,
// either merging it into the existing rules or replacing them.
func (a *App) ApplyCustomBuffImport(replace bool) (CustomBuffImportResult, error) {
	if a.customBuffMgr == nil {
		return CustomBuffImportResult{}, errCustomBuffUnavailable
	}
	result, err := a.customBuffMgr.ApplyImport(replace)
	if err != nil {
		return CustomBuffImportResult{}, err
	}
	a.syncCustomBuffSelfConditions()
	return result, nil
}
