package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"blonymonitorv2/db"
)

const (
	customBuffRulesFileName = "blonymonitor-custom-buffs.json"
	customBuffRulesVersion  = 1

	customBuffTargetSelf = "self"
	customBuffTargetBoss = "boss"

	customBuffTriggerCountdown = "countdown"
	customBuffTriggerToggle    = "toggle"
	customBuffTriggerStack     = "stack"

	customBuffSoundDefault = "default"
	customBuffSoundBuiltin = "builtin"
	customBuffSoundCustom  = "custom"

	maxCustomBuffRules        = 200
	maxCustomBuffThresholdSec = 3600
	maxCustomBuffStackCount   = 99
	// The server refreshes a status, or changes its stack count, by removing
	// and re-applying it; the two packets arrive up to ~20 ms apart. A removal
	// only counts once no re-application followed within this window.
	customBuffLossGrace = 100 * time.Millisecond
	// A condition whose end time is further away than this has no real timer
	// (the server uses far-future end times for permanent statuses).
	maxCustomBuffDurationSec = 30 * 24 * 3600

	maxCustomBuffNameRunes       = 60
	maxCustomBuffTargetNameRunes = 40
	maxCustomBuffSoundNameRunes  = 80
)

// customBuffSoundFilePattern matches the content-addressed names given to
// user-supplied sounds, so a rule can never point outside the sound directory.
var customBuffSoundFilePattern = regexp.MustCompile(`^[0-9a-f]{16}\.wav$`)

// CustomBuffRule is one user-defined status reminder.
type CustomBuffRule struct {
	ID          string `json:"id"`
	ConditionID uint32 `json:"conditionId"`
	Name        string `json:"name"`
	// Enabled switches the reminder sound; the status is tracked either way.
	Enabled bool `json:"enabled"`
	// Target is "self" for the local character or "boss" for monsters.
	Target string `json:"target"`
	// TargetName narrows a boss rule to monsters whose name contains it.
	TargetName string `json:"targetName"`
	// Trigger is "countdown" (remind when ThresholdSec remain), "toggle"
	// (remind when the status is gained and/or lost) or "stack" (remind when
	// the stack count reaches StackThreshold).
	Trigger        string `json:"trigger"`
	ThresholdSec   int64  `json:"thresholdSec"`
	NotifyOnGain   bool   `json:"notifyOnGain"`
	NotifyOnLose   bool   `json:"notifyOnLose"`
	StackThreshold int    `json:"stackThreshold"`
	// SoundKind is "default", "builtin" (shipped sounds/ file) or "custom"
	// (a file the user picked, stored in the custom sound directory).
	SoundKind string `json:"soundKind"`
	SoundFile string `json:"soundFile"`
	SoundName string `json:"soundName"`
}

// CustomBuffRuleStatus is a rule plus what is currently known about its status.
type CustomBuffRuleStatus struct {
	Rule          CustomBuffRule `json:"rule"`
	IsActive      bool           `json:"isActive"`
	EntityName    string         `json:"entityName"`
	ActiveCount   int            `json:"activeCount"`
	HasDuration   bool           `json:"hasDuration"`
	Stacks        int            `json:"stacks"`
	RemainingTime int64          `json:"remainingTime"`
	TotalTime     int64          `json:"totalTime"`
	SoundMissing  bool           `json:"soundMissing"`
}

type customBuffRulesFile struct {
	Version int              `json:"version"`
	Rules   []CustomBuffRule `json:"rules"`
}

// customBuffEvent is a status change observed on the local character or a monster.
type customBuffEvent struct {
	ConditionID uint32
	EntityID    uint64
	EntityName  string
	Target      string
	Enabled     bool
	DisableAt   int64
	DurationSec int64
	// Stacks is the reported stack count, or 0 when the packet has none.
	Stacks int
	// Restored marks a status that was already active when it was first seen
	// (login, channel change, entering view). It starts timers without
	// announcing the status as newly gained.
	Restored bool
}

type customBuffKey struct {
	ruleID   string
	entityID uint64
}

type customBuffTimer interface {
	Stop() bool
}

type customBuffInstance struct {
	conditionID uint32
	entityName  string
	startedAt   time.Time
	durationSec int64
	disableAt   int64
	stacks      int
	// stackReached is whether the stack count is at or above the rule's
	// threshold, so a stack rule reminds only when it is crossed.
	stackReached bool
	timer        customBuffTimer
}

// customBuffPendingLoss is a removal waiting out customBuffLossGrace.
// instance is what was tracked before the removal, or nil.
type customBuffPendingLoss struct {
	conditionID uint32
	instance    *customBuffInstance
	timer       customBuffTimer
}

func (instance *customBuffInstance) stopTimer() {
	if instance.timer != nil {
		instance.timer.Stop()
		instance.timer = nil
	}
}

func (instance *customBuffInstance) remainingSeconds(now time.Time) int64 {
	if instance.durationSec <= 0 {
		return 0
	}
	remaining := instance.durationSec - int64(now.Sub(instance.startedAt).Seconds())
	if remaining < 0 {
		return 0
	}
	return remaining
}

// CustomBuffManager stores the user's reminder rules and turns observed status
// changes into reminder sounds.
type CustomBuffManager struct {
	mu        sync.Mutex
	rules     []CustomBuffRule
	instances map[customBuffKey]*customBuffInstance
	// endedToggles remembers, by condition ID, toggle rules whose status was
	// already reported as lost, so a repeated removal packet does not
	// announce it twice.
	endedToggles map[customBuffKey]uint32
	pendingLoss  map[customBuffKey]*customBuffPendingLoss
	// selfEnds remembers when the local character's statuses end, whether or
	// not a rule watches them, so a rule added while its status is active
	// picks up the running timer.
	selfEnds map[uint32]int64
	// pendingImport is the pack the user picked but has not applied yet.
	pendingImport *customBuffPack

	rulesPath string
	soundDir  string
	now       func() time.Time
	afterFunc func(time.Duration, func()) customBuffTimer
	play      func(CustomBuffRule)
}

func customBuffRulesPath() string {
	return filepath.Join(ensureUserDataDirectory(), customBuffRulesFileName)
}

// NewCustomBuffManager loads the saved rules from the user data directory.
func NewCustomBuffManager(getSoundVolume func() int) *CustomBuffManager {
	if getSoundVolume == nil {
		getSoundVolume = func() int { return defaultSoundVolume }
	}
	manager := &CustomBuffManager{
		instances:    make(map[customBuffKey]*customBuffInstance),
		endedToggles: make(map[customBuffKey]uint32),
		pendingLoss:  make(map[customBuffKey]*customBuffPendingLoss),
		selfEnds:     make(map[uint32]int64),
		rulesPath:    customBuffRulesPath(),
		soundDir:     customBuffSoundDirectory(),
		now:          time.Now,
		afterFunc: func(delay time.Duration, callback func()) customBuffTimer {
			return time.AfterFunc(delay, callback)
		},
	}
	manager.play = func(rule CustomBuffRule) {
		playCustomBuffSound(manager.soundDir, rule.SoundKind, rule.SoundFile, getSoundVolume())
	}
	manager.load()
	return manager
}

func (m *CustomBuffManager) load() {
	data, err := os.ReadFile(m.rulesPath)
	if err != nil {
		if !os.IsNotExist(err) {
			logger.Printf("[CustomBuff] 读取自定义配置失败: %v", err)
		}
		return
	}
	var file customBuffRulesFile
	if err := json.Unmarshal(data, &file); err != nil {
		logger.Printf("[CustomBuff] 自定义配置格式错误: %v", err)
		return
	}
	rules := make([]CustomBuffRule, 0, len(file.Rules))
	seen := make(map[string]struct{}, len(file.Rules))
	for _, rule := range file.Rules {
		normalized, err := normalizeCustomBuffRule(rule)
		if err != nil {
			logger.Printf("[CustomBuff] 跳过无效规则 %q: %v", rule.ID, err)
			continue
		}
		if _, duplicate := seen[normalized.ID]; normalized.ID == "" || duplicate {
			normalized.ID = newCustomBuffRuleID()
		}
		seen[normalized.ID] = struct{}{}
		rules = append(rules, normalized)
		if len(rules) == maxCustomBuffRules {
			break
		}
	}
	m.rules = rules
	m.pruneSoundsLocked()
}

// saveLocked persists the rules. The caller must hold m.mu.
func (m *CustomBuffManager) saveLocked() error {
	data, err := json.MarshalIndent(customBuffRulesFile{Version: customBuffRulesVersion, Rules: m.rules}, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(m.rulesPath, data); err != nil {
		return fmt.Errorf("保存自定义配置失败: %w", err)
	}
	m.pruneSoundsLocked()
	return nil
}

func newCustomBuffRuleID() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("rule-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(raw[:])
}

func truncateRunes(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit])
}

// customBuffConditionName resolves the client's name for a status, or "" when
// the status is not in the local database.
func customBuffConditionName(conditionID uint32) string {
	if db.DB == nil {
		return ""
	}
	name, found := conditionNameCache.lookup(int(conditionID))
	if !found {
		return ""
	}
	return name
}

// normalizeCustomBuffRule validates a rule coming from the UI, the settings
// file or an imported pack, and fills in derived fields.
func normalizeCustomBuffRule(rule CustomBuffRule) (CustomBuffRule, error) {
	rule.ID = strings.TrimSpace(rule.ID)

	switch rule.Target {
	case customBuffTargetSelf:
		rule.TargetName = ""
	case customBuffTargetBoss:
		rule.TargetName = truncateRunes(strings.TrimSpace(rule.TargetName), maxCustomBuffTargetNameRunes)
	default:
		return rule, errors.New("请选择提示对象（自己或 Boss）")
	}

	switch rule.Trigger {
	case customBuffTriggerCountdown:
		if rule.ThresholdSec < 1 || rule.ThresholdSec > maxCustomBuffThresholdSec {
			return rule, fmt.Errorf("倒计时提示需在 1～%d 秒之间", maxCustomBuffThresholdSec)
		}
		rule.NotifyOnGain = false
		rule.NotifyOnLose = false
		rule.StackThreshold = 0
	case customBuffTriggerToggle:
		if !rule.NotifyOnGain && !rule.NotifyOnLose {
			return rule, errors.New("切换提示至少要勾选“获得时”或“消失时”")
		}
		rule.ThresholdSec = 0
		rule.StackThreshold = 0
	case customBuffTriggerStack:
		if rule.StackThreshold < 1 || rule.StackThreshold > maxCustomBuffStackCount {
			return rule, fmt.Errorf("层数提示需在 1～%d 层之间", maxCustomBuffStackCount)
		}
		rule.ThresholdSec = 0
		rule.NotifyOnGain = false
		rule.NotifyOnLose = false
	default:
		return rule, errors.New("请选择提示方式（倒计时、切换或层数）")
	}

	switch rule.SoundKind {
	case customBuffSoundBuiltin:
		if rule.SoundFile == "" || rule.SoundFile != filepath.Base(rule.SoundFile) ||
			!strings.EqualFold(filepath.Ext(rule.SoundFile), ".wav") {
			return rule, errors.New("内置提示音无效")
		}
	case customBuffSoundCustom:
		if !customBuffSoundFilePattern.MatchString(rule.SoundFile) {
			return rule, errors.New("自定义提示音无效")
		}
	case customBuffSoundDefault, "":
		rule.SoundKind = customBuffSoundDefault
		rule.SoundFile = ""
		rule.SoundName = ""
	default:
		return rule, errors.New("提示音类型无效")
	}
	rule.SoundName = truncateRunes(strings.TrimSpace(rule.SoundName), maxCustomBuffSoundNameRunes)
	if rule.SoundKind != customBuffSoundDefault && rule.SoundName == "" {
		rule.SoundName = rule.SoundFile
	}

	// The local client tables are authoritative; the stored name only matters
	// for a status this client version does not know (e.g. an imported pack).
	if name := customBuffConditionName(rule.ConditionID); name != "" {
		rule.Name = name
	}
	rule.Name = truncateRunes(strings.TrimSpace(rule.Name), maxCustomBuffNameRunes)
	if rule.Name == "" {
		rule.Name = fmt.Sprintf("状态 %d", rule.ConditionID)
	}
	return rule, nil
}

// normalizeCustomBuffTargetName makes boss names comparable regardless of
// case, surrounding space and half/full-width colons.
func normalizeCustomBuffTargetName(name string) string {
	return strings.ToLower(strings.TrimSpace(strings.ReplaceAll(name, "：", ":")))
}

// matches reports whether the rule tracks the status change. A switched-off
// rule still tracks its status; Enabled only silences the reminder.
func (rule CustomBuffRule) matches(event customBuffEvent) bool {
	if rule.ConditionID != event.ConditionID || rule.Target != event.Target {
		return false
	}
	if rule.Target != customBuffTargetBoss || rule.TargetName == "" {
		return true
	}
	return strings.Contains(normalizeCustomBuffTargetName(event.EntityName), normalizeCustomBuffTargetName(rule.TargetName))
}

// WatchesCondition reports whether a rule covers the status on the given kind
// of target.
func (m *CustomBuffManager) WatchesCondition(conditionID uint32, target string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, rule := range m.rules {
		if rule.ConditionID == conditionID && rule.Target == target {
			return true
		}
	}
	return false
}

// NoteSelfCondition records the end time of a status on the local character.
func (m *CustomBuffManager) NoteSelfCondition(conditionID uint32, enabled bool, disableAt int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !enabled {
		delete(m.selfEnds, conditionID)
	} else if disableAt > 0 {
		m.selfEnds[conditionID] = disableAt
	}
}

// SelfConditionEnd returns the last end time seen for a status on the local
// character, or 0 when none is known.
func (m *CustomBuffManager) SelfConditionEnd(conditionID uint32) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.selfEnds[conditionID]
}

// HandleCondition applies one observed status change to every matching rule.
func (m *CustomBuffManager) HandleCondition(event customBuffEvent) {
	if event.DurationSec < 0 || event.DurationSec > maxCustomBuffDurationSec {
		event.DurationSec = 0
	}

	var reminders []CustomBuffRule
	m.mu.Lock()
	for _, rule := range m.rules {
		if !rule.matches(event) {
			continue
		}
		key := customBuffKey{ruleID: rule.ID, entityID: event.EntityID}
		existing := m.instances[key]

		if !event.Enabled {
			m.beginLossLocked(key, event.ConditionID, existing)
			continue
		}

		// A re-application within the grace period continues the status
		// that was just removed.
		resumed := false
		if pending := m.pendingLoss[key]; pending != nil {
			pending.timer.Stop()
			delete(m.pendingLoss, key)
			existing, resumed = pending.instance, true
		}

		if existing != nil && !resumed {
			// Condition packets are also sent for property updates; an
			// unchanged end time and stack count mean nothing changed.
			sameStacks := event.Stacks == 0 || event.Stacks == existing.stacks
			if event.DisableAt > 0 && existing.disableAt == event.DisableAt && sameStacks {
				continue
			}
			// A restored status without an end time says nothing new about
			// one that is already tracked, and must not reset its timer.
			if event.Restored && event.DisableAt <= 0 {
				continue
			}
		}
		instance := &customBuffInstance{
			conditionID: event.ConditionID,
			entityName:  event.EntityName,
			startedAt:   m.now(),
			durationSec: event.DurationSec,
			disableAt:   event.DisableAt,
			stacks:      event.Stacks,
		}
		if existing != nil {
			existing.stopTimer()
			if instance.stacks == 0 {
				instance.stacks = existing.stacks
			}
			instance.stackReached = existing.stackReached
		}
		m.instances[key] = instance
		delete(m.endedToggles, key)

		announce := !event.Restored && rule.Enabled
		if rule.Trigger == customBuffTriggerToggle && existing == nil && !resumed && rule.NotifyOnGain && announce {
			reminders = append(reminders, rule)
		}
		if rule.Trigger == customBuffTriggerStack && event.Stacks > 0 {
			reached := event.Stacks >= rule.StackThreshold
			if reached && !instance.stackReached && announce {
				reminders = append(reminders, rule)
			}
			instance.stackReached = reached
		}
		if m.armLocked(rule, key, instance) && rule.Enabled {
			reminders = append(reminders, rule)
		}
	}
	m.mu.Unlock()

	for _, rule := range reminders {
		m.play(rule)
	}
}

// beginLossLocked stops tracking a removed status and settles the removal once
// customBuffLossGrace passes without a re-application. The caller must hold m.mu.
func (m *CustomBuffManager) beginLossLocked(key customBuffKey, conditionID uint32, existing *customBuffInstance) {
	if m.pendingLoss[key] != nil {
		return
	}
	if existing == nil {
		if _, alreadyEnded := m.endedToggles[key]; alreadyEnded {
			return
		}
	} else {
		existing.stopTimer()
		delete(m.instances, key)
	}
	pending := &customBuffPendingLoss{conditionID: conditionID, instance: existing}
	pending.timer = m.afterFunc(customBuffLossGrace, func() {
		m.mu.Lock()
		if m.pendingLoss[key] != pending {
			m.mu.Unlock()
			return
		}
		delete(m.pendingLoss, key)
		rule, exists := m.ruleLocked(key.ruleID)
		remind := false
		if exists && rule.Trigger == customBuffTriggerToggle {
			_, alreadyEnded := m.endedToggles[key]
			remind = !alreadyEnded && rule.NotifyOnLose && rule.Enabled
			m.endedToggles[key] = conditionID
		}
		m.mu.Unlock()
		if remind {
			m.play(rule)
		}
	})
	m.pendingLoss[key] = pending
}

// armLocked (re)starts the timers of a tracked status for the rule's current
// settings and reports whether a countdown reminder is already due. The caller
// must hold m.mu.
func (m *CustomBuffManager) armLocked(rule CustomBuffRule, key customBuffKey, instance *customBuffInstance) bool {
	instance.stopTimer()
	if instance.durationSec <= 0 {
		return false
	}
	if rule.Trigger != customBuffTriggerCountdown {
		m.scheduleExpiryLocked(key, instance)
		return false
	}

	remaining := time.Duration(instance.durationSec)*time.Second - m.now().Sub(instance.startedAt)
	untilReminder := remaining - time.Duration(rule.ThresholdSec)*time.Second
	if untilReminder <= 0 {
		m.scheduleExpiryLocked(key, instance)
		return remaining > 0
	}
	instance.timer = m.afterFunc(untilReminder, func() {
		m.mu.Lock()
		if m.instances[key] != instance {
			m.mu.Unlock()
			return
		}
		m.scheduleExpiryLocked(key, instance)
		// Read the rule again: it may have been switched off or given a
		// different sound since the timer was armed.
		current, exists := m.ruleLocked(key.ruleID)
		m.mu.Unlock()
		if exists && current.Enabled {
			m.play(current)
		}
	})
	return false
}

// scheduleExpiryLocked forgets a timed status once it has run out, in case its
// removal packet never arrives. The caller must hold m.mu.
func (m *CustomBuffManager) scheduleExpiryLocked(key customBuffKey, instance *customBuffInstance) {
	remaining := time.Duration(instance.durationSec)*time.Second - m.now().Sub(instance.startedAt)
	if remaining < 0 {
		remaining = 0
	}
	instance.timer = m.afterFunc(remaining, func() {
		m.mu.Lock()
		if m.instances[key] == instance {
			delete(m.instances, key)
		}
		m.mu.Unlock()
	})
}

// ruleLocked finds a rule by ID. The caller must hold m.mu.
func (m *CustomBuffManager) ruleLocked(ruleID string) (CustomBuffRule, bool) {
	for _, rule := range m.rules {
		if rule.ID == ruleID {
			return rule, true
		}
	}
	return CustomBuffRule{}, false
}

// forgetLocked drops tracked statuses that satisfy drop. The caller must hold m.mu.
func (m *CustomBuffManager) forgetLocked(drop func(key customBuffKey, conditionID uint32) bool) {
	for key, instance := range m.instances {
		if drop(key, instance.conditionID) {
			instance.stopTimer()
			delete(m.instances, key)
		}
	}
	for key, conditionID := range m.endedToggles {
		if drop(key, conditionID) {
			delete(m.endedToggles, key)
		}
	}
	for key, pending := range m.pendingLoss {
		if drop(key, pending.conditionID) {
			pending.timer.Stop()
			delete(m.pendingLoss, key)
		}
	}
}

// ForgetEntity drops everything tracked for an entity that left the view.
func (m *CustomBuffManager) ForgetEntity(entityID uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.forgetLocked(func(key customBuffKey, _ uint32) bool { return key.entityID == entityID })
}

// ResetForChannelChange drops tracked statuses, which a channel change clears,
// except the ones that persist across channels.
func (m *CustomBuffManager) ResetForChannelChange() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.forgetLocked(func(_ customBuffKey, conditionID uint32) bool {
		return !isChannelPersistentStatus(conditionID)
	})
	for conditionID := range m.selfEnds {
		if !isChannelPersistentStatus(conditionID) {
			delete(m.selfEnds, conditionID)
		}
	}
}

// forgetRuleLocked drops live state belonging to one rule. The caller must hold m.mu.
func (m *CustomBuffManager) forgetRuleLocked(ruleID string) {
	m.forgetLocked(func(key customBuffKey, _ uint32) bool { return key.ruleID == ruleID })
}

// Rules returns a copy of the configured rules.
func (m *CustomBuffManager) Rules() []CustomBuffRule {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]CustomBuffRule(nil), m.rules...)
}

// Statuses returns every rule together with its live status, in rule order.
func (m *CustomBuffManager) Statuses() []CustomBuffRuleStatus {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	statuses := make([]CustomBuffRuleStatus, 0, len(m.rules))
	for _, rule := range m.rules {
		status := CustomBuffRuleStatus{Rule: rule, SoundMissing: !customBuffSoundAvailable(m.soundDir, rule)}
		var shown *customBuffInstance
		for key, instance := range m.instances {
			if key.ruleID != rule.ID {
				continue
			}
			status.ActiveCount++
			if shown == nil || customBuffInstanceShownFirst(instance, shown, now) {
				shown = instance
			}
		}
		if shown != nil {
			status.IsActive = true
			status.EntityName = shown.entityName
			status.HasDuration = shown.durationSec > 0
			status.Stacks = shown.stacks
			status.TotalTime = shown.durationSec
			status.RemainingTime = shown.remainingSeconds(now)
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// customBuffInstanceShownFirst picks which of several targets a rule's row
// shows: the timed status that ends soonest, otherwise the latest one.
func customBuffInstanceShownFirst(candidate, current *customBuffInstance, now time.Time) bool {
	candidateTimed, currentTimed := candidate.durationSec > 0, current.durationSec > 0
	if candidateTimed != currentTimed {
		return candidateTimed
	}
	if candidateTimed {
		return candidate.remainingSeconds(now) < current.remainingSeconds(now)
	}
	return candidate.startedAt.After(current.startedAt)
}

// SaveRule adds a rule (empty ID) or replaces the rule with the same ID.
func (m *CustomBuffManager) SaveRule(rule CustomBuffRule) (CustomBuffRule, error) {
	normalized, err := normalizeCustomBuffRule(rule)
	if err != nil {
		return rule, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if normalized.SoundKind == customBuffSoundCustom && !customBuffSoundAvailable(m.soundDir, normalized) {
		return rule, errors.New("提示音文件不存在，请重新选择")
	}

	previous := append([]CustomBuffRule(nil), m.rules...)
	index := -1
	for i := range m.rules {
		if normalized.ID != "" && m.rules[i].ID == normalized.ID {
			index = i
			break
		}
	}
	if index < 0 {
		if len(m.rules) >= maxCustomBuffRules {
			return rule, fmt.Errorf("最多只能添加 %d 条自定义规则", maxCustomBuffRules)
		}
		normalized.ID = newCustomBuffRuleID()
		m.rules = append(m.rules, normalized)
		if err := m.saveLocked(); err != nil {
			m.rules = previous
			return rule, err
		}
		return normalized, nil
	}

	replaced := m.rules[index]
	m.rules[index] = normalized
	if err := m.saveLocked(); err != nil {
		m.rules = previous
		return rule, err
	}
	if replaced.ConditionID != normalized.ConditionID || replaced.Target != normalized.Target ||
		replaced.TargetName != normalized.TargetName {
		// What was tracked belongs to a status or target the rule no longer watches.
		m.forgetRuleLocked(normalized.ID)
		return normalized, nil
	}
	for key, instance := range m.instances {
		if key.ruleID == normalized.ID {
			// Saving is not a status change, so a reminder that is already
			// due under the new settings is not played.
			instance.stackReached = normalized.Trigger == customBuffTriggerStack &&
				instance.stacks > 0 && instance.stacks >= normalized.StackThreshold
			m.armLocked(normalized, key, instance)
		}
	}
	return normalized, nil
}

// DeleteRule removes a rule.
func (m *CustomBuffManager) DeleteRule(ruleID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	previous := append([]CustomBuffRule(nil), m.rules...)
	kept := make([]CustomBuffRule, 0, len(m.rules))
	for _, rule := range m.rules {
		if rule.ID != ruleID {
			kept = append(kept, rule)
		}
	}
	if len(kept) == len(m.rules) {
		return nil
	}
	m.rules = kept
	if err := m.saveLocked(); err != nil {
		m.rules = previous
		return err
	}
	m.forgetRuleLocked(ruleID)
	return nil
}

// SetRuleEnabled switches one rule's reminder sound on or off.
func (m *CustomBuffManager) SetRuleEnabled(ruleID string, enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.rules {
		if m.rules[i].ID != ruleID {
			continue
		}
		if m.rules[i].Enabled == enabled {
			return nil
		}
		m.rules[i].Enabled = enabled
		if err := m.saveLocked(); err != nil {
			m.rules[i].Enabled = !enabled
			return err
		}
		return nil
	}
	return errors.New("规则不存在")
}
