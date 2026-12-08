package app

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"blonymonitorv2/internal/packet"
)

type fakeCustomBuffTimer struct {
	dueAt    time.Time
	callback func()
	done     bool
}

func (timer *fakeCustomBuffTimer) Stop() bool {
	wasPending := !timer.done
	timer.done = true
	return wasPending
}

// customBuffHarness drives a CustomBuffManager with a fake clock and records
// the reminders it plays.
type customBuffHarness struct {
	t      *testing.T
	mgr    *CustomBuffManager
	now    time.Time
	timers []*fakeCustomBuffTimer
	played []CustomBuffRule
}

func newCustomBuffHarness(t *testing.T) *customBuffHarness {
	t.Helper()
	t.Setenv("MABI_WORK_DIR", t.TempDir())
	harness := &customBuffHarness{t: t, now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	harness.attach(NewCustomBuffManager(nil))
	return harness
}

func (h *customBuffHarness) attach(mgr *CustomBuffManager) {
	h.mgr = mgr
	mgr.now = func() time.Time { return h.now }
	mgr.afterFunc = func(delay time.Duration, callback func()) customBuffTimer {
		timer := &fakeCustomBuffTimer{dueAt: h.now.Add(delay), callback: callback}
		h.timers = append(h.timers, timer)
		return timer
	}
	mgr.play = func(rule CustomBuffRule) { h.played = append(h.played, rule) }
}

// advance moves the clock and fires the timers that became due, in order.
func (h *customBuffHarness) advance(duration time.Duration) {
	h.t.Helper()
	target := h.now.Add(duration)
	for {
		var next *fakeCustomBuffTimer
		for _, timer := range h.timers {
			if !timer.done && !timer.dueAt.After(target) && (next == nil || timer.dueAt.Before(next.dueAt)) {
				next = timer
			}
		}
		if next == nil {
			break
		}
		next.done = true
		h.now = next.dueAt
		next.callback()
	}
	h.now = target
}

func (h *customBuffHarness) save(rule CustomBuffRule) CustomBuffRule {
	h.t.Helper()
	saved, err := h.mgr.SaveRule(rule)
	if err != nil {
		h.t.Fatalf("SaveRule(%+v) error = %v", rule, err)
	}
	return saved
}

func (h *customBuffHarness) status(ruleID string) CustomBuffRuleStatus {
	h.t.Helper()
	for _, status := range h.mgr.Statuses() {
		if status.Rule.ID == ruleID {
			return status
		}
	}
	h.t.Fatalf("rule %q missing from statuses", ruleID)
	return CustomBuffRuleStatus{}
}

func (h *customBuffHarness) wantPlayed(count int) {
	h.t.Helper()
	if len(h.played) != count {
		h.t.Fatalf("played %d reminders, want %d", len(h.played), count)
	}
}

func selfCountdownRule(conditionID uint32, thresholdSec int64) CustomBuffRule {
	return CustomBuffRule{
		ConditionID:  conditionID,
		Enabled:      true,
		Target:       customBuffTargetSelf,
		Trigger:      customBuffTriggerCountdown,
		ThresholdSec: thresholdSec,
	}
}

func toggleRule(conditionID uint32, target string) CustomBuffRule {
	return CustomBuffRule{
		ConditionID:  conditionID,
		Enabled:      true,
		Target:       target,
		Trigger:      customBuffTriggerToggle,
		NotifyOnGain: true,
		NotifyOnLose: true,
	}
}

func selfEvent(conditionID uint32, enabled bool, disableAt, durationSec int64) customBuffEvent {
	return customBuffEvent{
		ConditionID: conditionID,
		EntityID:    1,
		EntityName:  "Self",
		Target:      customBuffTargetSelf,
		Enabled:     enabled,
		DisableAt:   disableAt,
		DurationSec: durationSec,
	}
}

func TestNormalizeCustomBuffRuleRejectsInvalidRules(t *testing.T) {
	valid := selfCountdownRule(835, 2)
	if _, err := normalizeCustomBuffRule(valid); err != nil {
		t.Fatalf("valid rule rejected: %v", err)
	}

	invalid := map[string]func(*CustomBuffRule){
		"unknown target":      func(rule *CustomBuffRule) { rule.Target = "party" },
		"unknown trigger":     func(rule *CustomBuffRule) { rule.Trigger = "always" },
		"zero threshold":      func(rule *CustomBuffRule) { rule.ThresholdSec = 0 },
		"huge threshold":      func(rule *CustomBuffRule) { rule.ThresholdSec = maxCustomBuffThresholdSec + 1 },
		"toggle without edge": func(rule *CustomBuffRule) { rule.Trigger = customBuffTriggerToggle },
		"zero stacks":         func(rule *CustomBuffRule) { rule.Trigger = customBuffTriggerStack },
		"huge stacks": func(rule *CustomBuffRule) {
			rule.Trigger, rule.StackThreshold = customBuffTriggerStack, maxCustomBuffStackCount+1
		},
		"unknown sound kind": func(rule *CustomBuffRule) { rule.SoundKind = "url" },
		"custom sound path": func(rule *CustomBuffRule) {
			rule.SoundKind, rule.SoundFile = customBuffSoundCustom, `..\..\evil.wav`
		},
		"builtin sound path": func(rule *CustomBuffRule) {
			rule.SoundKind, rule.SoundFile = customBuffSoundBuiltin, `..\secret.wav`
		},
	}
	for name, mutate := range invalid {
		rule := valid
		mutate(&rule)
		if _, err := normalizeCustomBuffRule(rule); err == nil {
			t.Errorf("%s: rule accepted, want error", name)
		}
	}
}

func TestNormalizeCustomBuffRuleClearsFieldsOfOtherModes(t *testing.T) {
	rule := selfCountdownRule(835, 2)
	rule.TargetName = "Boss"
	rule.NotifyOnGain = true
	normalized, err := normalizeCustomBuffRule(rule)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.TargetName != "" || normalized.NotifyOnGain {
		t.Fatalf("self countdown rule kept boss/toggle fields: %+v", normalized)
	}
	if normalized.SoundKind != customBuffSoundDefault {
		t.Fatalf("sound kind = %q, want default", normalized.SoundKind)
	}
	if normalized.Name == "" {
		t.Fatal("rule name is empty")
	}

	stack := stackRule(1098, 8)
	stack.ThresholdSec, stack.NotifyOnLose = 5, true
	normalized, err = normalizeCustomBuffRule(stack)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.ThresholdSec != 0 || normalized.NotifyOnLose || normalized.StackThreshold != 8 {
		t.Fatalf("stack rule kept fields of other modes: %+v", normalized)
	}
}

func TestCustomBuffCountdownRemindsAtThreshold(t *testing.T) {
	h := newCustomBuffHarness(t)
	rule := h.save(selfCountdownRule(835, 2))

	h.mgr.HandleCondition(selfEvent(835, true, 1000, 60))
	status := h.status(rule.ID)
	if !status.IsActive || !status.HasDuration || status.RemainingTime != 60 || status.TotalTime != 60 {
		t.Fatalf("status after gain = %+v", status)
	}

	h.advance(57 * time.Second)
	h.wantPlayed(0)
	h.advance(time.Second)
	h.wantPlayed(1)
	if h.played[0].ID != rule.ID {
		t.Fatalf("played rule %q, want %q", h.played[0].ID, rule.ID)
	}
	if status := h.status(rule.ID); !status.IsActive || status.RemainingTime != 2 {
		t.Fatalf("status at reminder = %+v", status)
	}

	// The removal packet may never arrive; the status still ends on time.
	h.advance(2 * time.Second)
	if h.status(rule.ID).IsActive {
		t.Fatal("status still active after its duration ran out")
	}
	h.wantPlayed(1)
}

func TestCustomBuffCountdownFollowsRefreshAndRemoval(t *testing.T) {
	h := newCustomBuffHarness(t)
	rule := h.save(selfCountdownRule(835, 10))

	h.mgr.HandleCondition(selfEvent(835, true, 1000, 60))
	h.advance(30 * time.Second)
	// The same end time is a property update, not a new application.
	h.mgr.HandleCondition(selfEvent(835, true, 1000, 60))
	if remaining := h.status(rule.ID).RemainingTime; remaining != 30 {
		t.Fatalf("remaining after repeated packet = %d, want 30", remaining)
	}
	// A new end time restarts the countdown.
	h.mgr.HandleCondition(selfEvent(835, true, 2000, 60))
	h.advance(40 * time.Second)
	h.wantPlayed(0)
	h.advance(10 * time.Second)
	h.wantPlayed(1)

	h.mgr.HandleCondition(selfEvent(835, true, 3000, 60))
	h.mgr.HandleCondition(selfEvent(835, false, 0, 0))
	if h.status(rule.ID).IsActive {
		t.Fatal("status still active after removal")
	}
	h.advance(2 * time.Minute)
	h.wantPlayed(1)
}

func TestCustomBuffCountdownAlreadyDue(t *testing.T) {
	h := newCustomBuffHarness(t)
	h.save(selfCountdownRule(835, 30))

	// Shorter than the threshold: the reminder is due as soon as it starts.
	h.mgr.HandleCondition(selfEvent(835, true, 1000, 20))
	h.wantPlayed(1)
	h.advance(time.Minute)
	h.wantPlayed(1)
}

func TestCustomBuffCountdownIgnoresUnknownDuration(t *testing.T) {
	h := newCustomBuffHarness(t)
	rule := h.save(selfCountdownRule(835, 30))

	for _, durationSec := range []int64{0, -5, maxCustomBuffDurationSec + 1} {
		h.mgr.HandleCondition(selfEvent(835, true, 0, durationSec))
		status := h.status(rule.ID)
		if !status.IsActive || status.HasDuration {
			t.Fatalf("duration %d: status = %+v, want active without duration", durationSec, status)
		}
		h.mgr.HandleCondition(selfEvent(835, false, 0, 0))
	}
	h.advance(time.Hour)
	h.wantPlayed(0)
}

func TestCustomBuffToggleRemindsOncePerChange(t *testing.T) {
	h := newCustomBuffHarness(t)
	rule := h.save(toggleRule(22, customBuffTargetSelf))

	h.mgr.HandleCondition(selfEvent(22, true, 0, 0))
	h.wantPlayed(1)
	// Repeated packets for a status that is already on are not a change.
	h.mgr.HandleCondition(selfEvent(22, true, 0, 0))
	h.wantPlayed(1)
	if !h.status(rule.ID).IsActive {
		t.Fatal("toggle status not active after gain")
	}

	h.mgr.HandleCondition(selfEvent(22, false, 0, 0))
	h.advance(customBuffLossGrace)
	h.wantPlayed(2)
	h.mgr.HandleCondition(selfEvent(22, false, 0, 0))
	h.advance(customBuffLossGrace)
	h.wantPlayed(2)

	h.mgr.HandleCondition(selfEvent(22, true, 0, 0))
	h.wantPlayed(3)
}

func TestCustomBuffToggleHonoursSelectedEdges(t *testing.T) {
	h := newCustomBuffHarness(t)
	gainOnly := toggleRule(22, customBuffTargetSelf)
	gainOnly.NotifyOnLose = false
	h.save(gainOnly)
	loseOnly := toggleRule(23, customBuffTargetSelf)
	loseOnly.NotifyOnGain = false
	h.save(loseOnly)

	h.mgr.HandleCondition(selfEvent(22, true, 0, 0))
	h.mgr.HandleCondition(selfEvent(23, true, 0, 0))
	h.wantPlayed(1)
	h.mgr.HandleCondition(selfEvent(22, false, 0, 0))
	h.mgr.HandleCondition(selfEvent(23, false, 0, 0))
	h.advance(customBuffLossGrace)
	h.wantPlayed(2)
}

func stackRule(conditionID uint32, threshold int) CustomBuffRule {
	return CustomBuffRule{
		ConditionID:    conditionID,
		Enabled:        true,
		Target:         customBuffTargetSelf,
		Trigger:        customBuffTriggerStack,
		StackThreshold: threshold,
	}
}

func stackEvent(conditionID uint32, enabled bool, stacks int, disableAt, durationSec int64) customBuffEvent {
	event := selfEvent(conditionID, enabled, disableAt, durationSec)
	event.Stacks = stacks
	return event
}

func TestCustomBuffToggleTreatsReapplicationAsRefresh(t *testing.T) {
	h := newCustomBuffHarness(t)
	rule := h.save(toggleRule(1098, customBuffTargetSelf))

	h.mgr.HandleCondition(selfEvent(1098, true, 1000, 30))
	h.wantPlayed(1)
	// A refresh is a removal followed by a re-application a few ms later.
	h.mgr.HandleCondition(selfEvent(1098, false, 0, 0))
	h.advance(15 * time.Millisecond)
	h.mgr.HandleCondition(selfEvent(1098, true, 2000, 30))
	h.advance(customBuffLossGrace)
	h.wantPlayed(1)
	if status := h.status(rule.ID); !status.IsActive || status.TotalTime != 30 {
		t.Fatalf("status after refresh = %+v", status)
	}

	h.mgr.HandleCondition(selfEvent(1098, false, 0, 0))
	h.advance(customBuffLossGrace)
	h.wantPlayed(2)
	if h.status(rule.ID).IsActive {
		t.Fatal("status still active after a real removal")
	}
}

func TestCustomBuffStackRemindsWhenThresholdReached(t *testing.T) {
	h := newCustomBuffHarness(t)
	rule := h.save(stackRule(1098, 8))

	// Azure Wound style: every new stack re-applies the status with a new end
	// time, and stays at the maximum of 10 while refreshed.
	stackTo := func(stacks int) {
		h.mgr.HandleCondition(stackEvent(1098, false, 0, 0, 0))
		h.advance(5 * time.Millisecond)
		h.mgr.HandleCondition(stackEvent(1098, true, stacks, int64(1000+stacks), 30))
		h.advance(2 * time.Second)
	}
	h.mgr.HandleCondition(stackEvent(1098, true, 1, 1000, 30))
	for stacks := 2; stacks <= 7; stacks++ {
		stackTo(stacks)
	}
	h.wantPlayed(0)
	stackTo(8)
	h.wantPlayed(1)
	stackTo(9)
	stackTo(10)
	stackTo(10)
	h.wantPlayed(1)
	if status := h.status(rule.ID); !status.IsActive || status.Stacks != 10 {
		t.Fatalf("status at max stacks = %+v", status)
	}

	// Running out clears every stack; building them up again reminds again.
	h.mgr.HandleCondition(stackEvent(1098, false, 0, 0, 0))
	h.advance(customBuffLossGrace)
	h.wantPlayed(1)
	h.mgr.HandleCondition(stackEvent(1098, true, 1, 3000, 30))
	for stacks := 2; stacks <= 8; stacks++ {
		stackTo(stacks)
	}
	h.wantPlayed(2)

	// Dropping below the threshold re-arms the reminder.
	h.mgr.HandleCondition(stackEvent(1098, true, 7, 4000, 30))
	h.mgr.HandleCondition(stackEvent(1098, true, 8, 4001, 30))
	h.wantPlayed(3)
}

func TestCustomBuffStackFollowsPermanentStatuses(t *testing.T) {
	h := newCustomBuffHarness(t)
	rule := h.save(stackRule(1080, 3))

	// Permanent stacking statuses change their count without a removal.
	for stacks := 1; stacks <= 4; stacks++ {
		h.mgr.HandleCondition(stackEvent(1080, true, stacks, -1, 0))
	}
	h.wantPlayed(1)
	h.mgr.HandleCondition(stackEvent(1080, true, 2, -1, 0))
	if status := h.status(rule.ID); status.Stacks != 2 {
		t.Fatalf("stacks = %d, want 2", status.Stacks)
	}
	h.mgr.HandleCondition(stackEvent(1080, true, 3, -1, 0))
	h.wantPlayed(2)
}

func TestCustomBuffStackRestoredAboveThresholdIsSilent(t *testing.T) {
	h := newCustomBuffHarness(t)
	h.save(stackRule(1080, 3))

	restored := stackEvent(1080, true, 4, -1, 0)
	restored.Restored = true
	h.mgr.HandleCondition(restored)
	h.mgr.HandleCondition(stackEvent(1080, true, 5, -1, 0))
	h.wantPlayed(0)
}

func TestCustomBuffRestoredStatusIsNotAnnounced(t *testing.T) {
	h := newCustomBuffHarness(t)
	toggle := h.save(toggleRule(22, customBuffTargetSelf))
	countdown := h.save(selfCountdownRule(835, 10))

	restoredToggle := selfEvent(22, true, 0, 0)
	restoredToggle.Restored = true
	h.mgr.HandleCondition(restoredToggle)
	restoredCountdown := selfEvent(835, true, 1000, 60)
	restoredCountdown.Restored = true
	h.mgr.HandleCondition(restoredCountdown)
	h.wantPlayed(0)
	if !h.status(toggle.ID).IsActive || !h.status(countdown.ID).IsActive {
		t.Fatal("restored statuses are not tracked")
	}

	// A restore without an end time must not reset a running countdown.
	h.advance(20 * time.Second)
	restoredCountdown.DisableAt, restoredCountdown.DurationSec = 0, 0
	h.mgr.HandleCondition(restoredCountdown)
	if status := h.status(countdown.ID); !status.HasDuration || status.RemainingTime != 40 {
		t.Fatalf("status after bare restore = %+v", status)
	}

	h.advance(30 * time.Second)
	h.wantPlayed(1)
	h.mgr.HandleCondition(selfEvent(22, false, 0, 0))
	h.advance(customBuffLossGrace)
	h.wantPlayed(2)
}

func TestCustomBuffDisabledRuleTracksSilently(t *testing.T) {
	h := newCustomBuffHarness(t)
	rule := selfCountdownRule(835, 10)
	rule.Enabled = false
	saved := h.save(rule)

	h.mgr.HandleCondition(selfEvent(835, true, 1000, 60))
	if !h.status(saved.ID).IsActive {
		t.Fatal("switched-off rule does not track its status")
	}
	// Switching the sound on mid-status still reminds on time.
	h.advance(20 * time.Second)
	if err := h.mgr.SetRuleEnabled(saved.ID, true); err != nil {
		t.Fatal(err)
	}
	h.advance(30 * time.Second)
	h.wantPlayed(1)

	h.mgr.HandleCondition(selfEvent(835, true, 2000, 60))
	if err := h.mgr.SetRuleEnabled(saved.ID, false); err != nil {
		t.Fatal(err)
	}
	h.advance(time.Minute)
	h.wantPlayed(1)
}

func TestCustomBuffRuleEditRearmsRunningStatus(t *testing.T) {
	h := newCustomBuffHarness(t)
	rule := h.save(selfCountdownRule(835, 10))
	h.mgr.HandleCondition(selfEvent(835, true, 1000, 60))

	h.advance(10 * time.Second)
	rule.ThresholdSec = 30
	h.save(rule)
	h.advance(19 * time.Second)
	h.wantPlayed(0)
	h.advance(time.Second)
	h.wantPlayed(1)

	// Watching another status drops what was tracked for the old one.
	rule.ConditionID = 836
	h.save(rule)
	if h.status(rule.ID).IsActive {
		t.Fatal("rule still shows the status it no longer watches")
	}
}

func TestCustomBuffBossRuleMatchesByTargetAndName(t *testing.T) {
	h := newCustomBuffHarness(t)
	anyBoss := h.save(toggleRule(1026, customBuffTargetBoss))
	named := toggleRule(1026, customBuffTargetBoss)
	named.TargetName = "格伦贝尔纳"
	namedRule := h.save(named)
	h.save(toggleRule(1026, customBuffTargetSelf))

	if !h.mgr.WatchesCondition(1026, customBuffTargetBoss) || h.mgr.WatchesCondition(1027, customBuffTargetBoss) {
		t.Fatal("WatchesCondition does not reflect the rules")
	}

	bossEvent := func(entityID uint64, name string, enabled bool) customBuffEvent {
		return customBuffEvent{ConditionID: 1026, EntityID: entityID, EntityName: name, Target: customBuffTargetBoss, Enabled: enabled}
	}
	h.mgr.HandleCondition(bossEvent(10, "巨魔", true))
	h.wantPlayed(1)
	if h.played[0].ID != anyBoss.ID {
		t.Fatalf("played %q, want the unnamed boss rule", h.played[0].ID)
	}

	h.mgr.HandleCondition(bossEvent(11, "被污染的格伦贝尔纳", true))
	h.wantPlayed(3)
	if status := h.status(namedRule.ID); status.ActiveCount != 1 || status.EntityName != "被污染的格伦贝尔纳" {
		t.Fatalf("named rule status = %+v", status)
	}
	if status := h.status(anyBoss.ID); status.ActiveCount != 2 {
		t.Fatalf("unnamed rule tracks %d targets, want 2", status.ActiveCount)
	}

	// Leaving the view is not the status ending.
	h.mgr.ForgetEntity(11)
	h.wantPlayed(3)
	if status := h.status(anyBoss.ID); status.ActiveCount != 1 {
		t.Fatalf("unnamed rule tracks %d targets after one left, want 1", status.ActiveCount)
	}
}

func TestCustomBuffChannelChangeKeepsPersistentStatuses(t *testing.T) {
	h := newCustomBuffHarness(t)
	persistent := h.save(selfCountdownRule(63, 10))
	cleared := h.save(selfCountdownRule(835, 10))
	h.mgr.HandleCondition(selfEvent(63, true, 1000, 600))
	h.mgr.HandleCondition(selfEvent(835, true, 2000, 600))
	h.mgr.NoteSelfCondition(63, true, 1000)
	h.mgr.NoteSelfCondition(835, true, 2000)

	h.mgr.ResetForChannelChange()
	if !h.status(persistent.ID).IsActive {
		t.Fatal("channel-persistent status was dropped")
	}
	if h.status(cleared.ID).IsActive {
		t.Fatal("status cleared by a channel change is still tracked")
	}
	if h.mgr.SelfConditionEnd(63) != 1000 || h.mgr.SelfConditionEnd(835) != 0 {
		t.Fatal("remembered end times do not match the channel change")
	}
	h.advance(time.Hour)
	h.wantPlayed(1)
}

func TestCustomBuffRulesPersist(t *testing.T) {
	h := newCustomBuffHarness(t)
	countdown := h.save(selfCountdownRule(835, 2))
	boss := toggleRule(1026, customBuffTargetBoss)
	boss.TargetName = "Boss"
	h.save(boss)
	if err := h.mgr.DeleteRule(countdown.ID); err != nil {
		t.Fatal(err)
	}

	reloaded := NewCustomBuffManager(nil).Rules()
	if len(reloaded) != 1 {
		t.Fatalf("reloaded %d rules, want 1", len(reloaded))
	}
	got := reloaded[0]
	if got.ConditionID != 1026 || got.Target != customBuffTargetBoss || got.TargetName != "Boss" ||
		got.Trigger != customBuffTriggerToggle || !got.NotifyOnGain || !got.NotifyOnLose || !got.Enabled {
		t.Fatalf("reloaded rule = %+v", got)
	}
}

func TestCustomBuffRuleLimit(t *testing.T) {
	h := newCustomBuffHarness(t)
	for i := 0; i < maxCustomBuffRules; i++ {
		h.save(selfCountdownRule(uint32(i+1), 5))
	}
	if _, err := h.mgr.SaveRule(selfCountdownRule(9999, 5)); err == nil {
		t.Fatal("rule beyond the limit accepted")
	}
}

// testWav returns a small valid WAV whose content depends on seed.
func testWav(seed byte) []byte {
	data := append([]byte(nil), defaultCustomBuffSound()...)
	data[len(data)-1] = seed
	return data
}

func TestStoreCustomBuffSoundValidatesAndDeduplicates(t *testing.T) {
	dir := t.TempDir()
	if _, err := storeCustomBuffSound(dir, []byte("ID3 not a wav file")); err == nil {
		t.Fatal("non-WAV data accepted")
	}
	oversized := append(testWav(1), make([]byte, maxCustomBuffSoundBytes)...)
	if _, err := storeCustomBuffSound(dir, oversized); err == nil {
		t.Fatal("oversized sound accepted")
	}

	first, err := storeCustomBuffSound(dir, testWav(1))
	if err != nil {
		t.Fatal(err)
	}
	again, err := storeCustomBuffSound(dir, testWav(1))
	if err != nil {
		t.Fatal(err)
	}
	other, err := storeCustomBuffSound(dir, testWav(2))
	if err != nil {
		t.Fatal(err)
	}
	if first != again || first == other {
		t.Fatalf("names = %q, %q, %q; want same content to share a name", first, again, other)
	}
	if !customBuffSoundFilePattern.MatchString(first) {
		t.Fatalf("stored name %q does not match the sound file pattern", first)
	}
	if path := customBuffSoundPath(dir, customBuffSoundCustom, `..\evil.wav`); path != "" {
		t.Fatalf("path for an unsafe name = %q, want empty", path)
	}
}

func TestCustomBuffUnusedSoundsArePrunedAfterGracePeriod(t *testing.T) {
	h := newCustomBuffHarness(t)
	used, err := storeCustomBuffSound(h.mgr.soundDir, testWav(1))
	if err != nil {
		t.Fatal(err)
	}
	unused, err := storeCustomBuffSound(h.mgr.soundDir, testWav(2))
	if err != nil {
		t.Fatal(err)
	}
	rule := selfCountdownRule(835, 2)
	rule.SoundKind, rule.SoundFile, rule.SoundName = customBuffSoundCustom, used, "mine.wav"
	saved := h.save(rule)

	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(h.mgr.soundDir, name))
		return err == nil
	}
	if !exists(used) || !exists(unused) {
		t.Fatal("a freshly stored sound was pruned")
	}

	// Files keep their real timestamps, so move the manager's clock instead.
	h.now = time.Now().Add(2 * customBuffSoundGracePeriod)
	if err := h.mgr.SetRuleEnabled(saved.ID, false); err != nil {
		t.Fatal(err)
	}
	if !exists(used) {
		t.Fatal("a sound still used by a rule was pruned")
	}
	if exists(unused) {
		t.Fatal("an unused sound survived the grace period")
	}

	rule.ID = ""
	rule.SoundFile = unused
	if _, err := h.mgr.SaveRule(rule); err == nil {
		t.Fatal("rule with a missing sound file accepted")
	}
}

func TestCustomBuffPackRoundTrip(t *testing.T) {
	source := newCustomBuffHarness(t)
	sound, err := storeCustomBuffSound(source.mgr.soundDir, testWav(7))
	if err != nil {
		t.Fatal(err)
	}
	withSound := selfCountdownRule(835, 2)
	withSound.SoundKind, withSound.SoundFile, withSound.SoundName = customBuffSoundCustom, sound, "ding.wav"
	source.save(withSound)
	boss := toggleRule(1026, customBuffTargetBoss)
	boss.TargetName = "Boss"
	source.save(boss)

	data, err := source.mgr.ExportPack()
	if err != nil {
		t.Fatal(err)
	}
	packPath := filepath.Join(t.TempDir(), "share"+customBuffPackExtension)
	if err := os.WriteFile(packPath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	// Import on a machine that has neither the rules nor the sound.
	target := newCustomBuffHarness(t)
	existing := target.save(selfCountdownRule(835, 2))
	other := target.save(selfCountdownRule(900, 5))
	if _, err := target.mgr.ApplyImport(false); err == nil {
		t.Fatal("ApplyImport without a staged pack succeeded")
	}

	preview, err := target.mgr.StageImport(packPath)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Selected || preview.RuleCount != 2 || preview.SoundCount != 1 || preview.FileName != filepath.Base(packPath) {
		t.Fatalf("preview = %+v", preview)
	}
	if len(target.mgr.Rules()) != 2 {
		t.Fatal("staging a pack changed the rules")
	}

	result, err := target.mgr.ApplyImport(false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Added != 1 || result.Updated != 1 || result.Skipped != 0 {
		t.Fatalf("merge result = %+v, want 1 added and 1 updated", result)
	}
	rules := target.mgr.Rules()
	if len(rules) != 3 {
		t.Fatalf("merged into %d rules, want 3", len(rules))
	}
	if rules[0].ID != existing.ID || rules[0].SoundKind != customBuffSoundCustom || rules[0].SoundName != "ding.wav" {
		t.Fatalf("matching rule was not updated in place: %+v", rules[0])
	}
	if rules[1].ID != other.ID {
		t.Fatalf("unrelated rule changed: %+v", rules[1])
	}
	if rules[2].ID == "" || rules[2].TargetName != "Boss" || rules[2].Trigger != customBuffTriggerToggle {
		t.Fatalf("imported rule = %+v", rules[2])
	}
	stored, err := os.ReadFile(filepath.Join(target.mgr.soundDir, rules[0].SoundFile))
	if err != nil || !bytes.Equal(stored, testWav(7)) {
		t.Fatalf("imported sound not stored intact: %v", err)
	}
	if _, err := target.mgr.ApplyImport(false); err == nil {
		t.Fatal("a staged pack could be applied twice")
	}

	// Replacing discards the rules that are not in the pack.
	if _, err := target.mgr.StageImport(packPath); err != nil {
		t.Fatal(err)
	}
	result, err = target.mgr.ApplyImport(true)
	if err != nil {
		t.Fatal(err)
	}
	if result.Added != 2 || result.Updated != 0 || len(target.mgr.Rules()) != 2 {
		t.Fatalf("replace result = %+v with %d rules", result, len(target.mgr.Rules()))
	}
	if len(NewCustomBuffManager(nil).Rules()) != 2 {
		t.Fatal("imported rules were not saved")
	}
}

func TestCustomBuffExportWithoutRulesFails(t *testing.T) {
	h := newCustomBuffHarness(t)
	if _, err := h.mgr.ExportPack(); err == nil {
		t.Fatal("exporting no rules succeeded")
	}
}

func TestCustomBuffExportDowngradesMissingSound(t *testing.T) {
	h := newCustomBuffHarness(t)
	sound, err := storeCustomBuffSound(h.mgr.soundDir, testWav(3))
	if err != nil {
		t.Fatal(err)
	}
	rule := selfCountdownRule(835, 2)
	rule.SoundKind, rule.SoundFile, rule.SoundName = customBuffSoundCustom, sound, "gone.wav"
	h.save(rule)
	if err := os.Remove(filepath.Join(h.mgr.soundDir, sound)); err != nil {
		t.Fatal(err)
	}

	data, err := h.mgr.ExportPack()
	if err != nil {
		t.Fatal(err)
	}
	pack, err := parseCustomBuffPack(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(pack.rules) != 1 || pack.rules[0].SoundKind != customBuffSoundDefault || len(pack.sounds) != 0 {
		t.Fatalf("pack = %+v, want the rule with the default sound", pack.rules)
	}
}

func buildTestZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, data := range files {
		entry, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestParseCustomBuffPackRejectsForeignFiles(t *testing.T) {
	cases := map[string][]byte{
		"not a zip":         []byte("just some text"),
		"zip without rules": buildTestZip(t, map[string][]byte{"readme.txt": []byte("hi")}),
		"other format": buildTestZip(t, map[string][]byte{
			customBuffPackManifest: []byte(`{"format":"something-else","version":1,"rules":[]}`),
		}),
		"newer version": buildTestZip(t, map[string][]byte{
			customBuffPackManifest: []byte(`{"format":"blonymonitor-custom-buffs","version":99,"rules":[{"conditionId":1,"target":"self","trigger":"countdown","thresholdSec":5}]}`),
		}),
		"no usable rules": buildTestZip(t, map[string][]byte{
			customBuffPackManifest: []byte(`{"format":"blonymonitor-custom-buffs","version":1,"rules":[{"conditionId":1,"target":"nobody","trigger":"countdown","thresholdSec":5}]}`),
		}),
		"oversized manifest": buildTestZip(t, map[string][]byte{
			customBuffPackManifest: bytes.Repeat([]byte(" "), maxCustomBuffManifestBytes+1),
		}),
	}
	for name, data := range cases {
		if _, err := parseCustomBuffPack(data); err == nil {
			t.Errorf("%s: pack accepted, want error", name)
		}
	}
}

func TestParseCustomBuffPackSanitizesRules(t *testing.T) {
	manifest := `{"format":"blonymonitor-custom-buffs","version":1,"rules":[
		{"id":"keep-me","conditionId":835,"enabled":true,"target":"self","trigger":"countdown","thresholdSec":5,"soundKind":"custom","soundFile":"0123456789abcdef.wav","soundName":"ok.wav"},
		{"conditionId":836,"enabled":true,"target":"self","trigger":"countdown","thresholdSec":5,"soundKind":"custom","soundFile":"fedcba9876543210.wav"},
		{"conditionId":837,"enabled":true,"target":"self","trigger":"countdown","thresholdSec":5,"soundKind":"custom","soundFile":"aaaaaaaaaaaaaaaa.wav"},
		{"conditionId":838,"enabled":true,"target":"self","trigger":"countdown","thresholdSec":5,"soundKind":"custom","soundFile":"../../evil.wav"},
		{"conditionId":839,"enabled":true,"target":"self","trigger":"countdown","thresholdSec":0}
	]}`
	data := buildTestZip(t, map[string][]byte{
		customBuffPackManifest:                          []byte(manifest),
		customBuffPackSoundDir + "0123456789abcdef.wav": testWav(1),
		customBuffPackSoundDir + "aaaaaaaaaaaaaaaa.wav": []byte("MZ this is not audio"),
		"../../evil.wav":                                testWav(2),
	})

	pack, err := parseCustomBuffPack(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(pack.rules) != 3 || pack.skipped != 2 {
		t.Fatalf("parsed %d rules and skipped %d, want 3 and 2", len(pack.rules), pack.skipped)
	}
	if pack.rules[0].ID != "" {
		t.Fatalf("imported rule kept its ID %q", pack.rules[0].ID)
	}
	if pack.rules[0].SoundKind != customBuffSoundCustom || len(pack.sounds) != 1 {
		t.Fatalf("valid sound was not kept: %+v, %d sounds", pack.rules[0], len(pack.sounds))
	}
	for _, rule := range pack.rules[1:] {
		if rule.SoundKind != customBuffSoundDefault || rule.SoundFile != "" {
			t.Fatalf("rule %d with a missing or invalid sound kept it: %+v", rule.ConditionID, rule)
		}
	}
}

func TestCustomBuffImportStoresSoundUnderContentName(t *testing.T) {
	// A pack may name a sound anything that looks like a stored name; what is
	// written must still be named after the content.
	manifest := `{"format":"blonymonitor-custom-buffs","version":1,"rules":[
		{"conditionId":835,"enabled":true,"target":"self","trigger":"countdown","thresholdSec":5,"soundKind":"custom","soundFile":"0000000000000000.wav","soundName":"x.wav"}
	]}`
	packPath := filepath.Join(t.TempDir(), "pack.bmbuff")
	if err := os.WriteFile(packPath, buildTestZip(t, map[string][]byte{
		customBuffPackManifest:                          []byte(manifest),
		customBuffPackSoundDir + "0000000000000000.wav": testWav(9),
	}), 0o644); err != nil {
		t.Fatal(err)
	}

	h := newCustomBuffHarness(t)
	if _, err := h.mgr.StageImport(packPath); err != nil {
		t.Fatal(err)
	}
	if _, err := h.mgr.ApplyImport(false); err != nil {
		t.Fatal(err)
	}
	want, err := storeCustomBuffSound(t.TempDir(), testWav(9))
	if err != nil {
		t.Fatal(err)
	}
	rules := h.mgr.Rules()
	if len(rules) != 1 || rules[0].SoundFile != want {
		t.Fatalf("imported rule sound = %+v, want file %q", rules, want)
	}
	if status := h.status(rules[0].ID); status.SoundMissing {
		t.Fatal("imported sound reported missing")
	}
}

func TestDefaultCustomBuffSoundIsPlayableWav(t *testing.T) {
	data := defaultCustomBuffSound()
	if err := validateCustomBuffSound(data); err != nil {
		t.Fatal(err)
	}
	prepared, duration := prepareWavData(data, 50)
	if len(prepared) != len(data) || duration <= 0 || duration > time.Second {
		t.Fatalf("prepared %d bytes lasting %v from %d bytes", len(prepared), duration, len(data))
	}
}

// dotNetMillisAt encodes a local time the way condition packets encode an
// end time: milliseconds since year 1 in the server's wall clock.
func dotNetMillisAt(at time.Time) int64 {
	_, zoneOffset := at.Zone()
	return at.UnixMilli() + 62_135_596_800_000 + int64(zoneOffset)*1000
}

// newCustomBuffApp returns an App wired to a harness, with the local
// character, another player, a pet and two monsters in view.
func newCustomBuffApp(t *testing.T) (*App, *customBuffHarness) {
	t.Helper()
	h := newCustomBuffHarness(t)
	a := NewApp()
	a.customBuffMgr = h.mgr
	a.selfId = "1"
	a.selfName = "Self"
	primeTestResourceName(t, raceNameCache, testMonsterRaceID)
	for _, conditionID := range []int{22, 23, 63, 835} {
		primeTestResourceName(t, conditionNameCache, conditionID)
	}
	a.entities["1"] = &EntityInfo{ID: "1", Name: "Self", IsPC: true, RaceID: 10001}
	a.entities["2"] = &EntityInfo{ID: "2", Name: "Teammate", IsPC: true, RaceID: 10002}
	a.entities["3"] = &EntityInfo{ID: "3", Name: "Pet", OwnerID: 1, RaceID: testMonsterRaceID}
	a.entities["10"] = &EntityInfo{ID: "10", Name: "Glas Ghaibhleann", RaceID: testMonsterRaceID}
	a.entities["11"] = &EntityInfo{ID: "11", Name: "Wolf", RaceID: testMonsterRaceID}
	return a, h
}

const testMonsterRaceID = 987654

// primeTestResourceName answers a name lookup from the cache, because tests
// run without the client database and the event log looks names up.
func primeTestResourceName(t *testing.T, cache *resourceNameCache, id int) {
	t.Helper()
	cache.mu.Lock()
	_, alreadyCached := cache.items[id]
	if !alreadyCached {
		cache.items[id] = cachedResourceName{name: "test"}
	}
	cache.mu.Unlock()
	if alreadyCached {
		return
	}
	t.Cleanup(func() {
		cache.mu.Lock()
		delete(cache.items, id)
		cache.mu.Unlock()
	})
}

func TestCustomBuffAppRoutesStatusesByTarget(t *testing.T) {
	a, h := newCustomBuffApp(t)
	selfRule := h.save(toggleRule(22, customBuffTargetSelf))
	bossRule := h.save(toggleRule(22, customBuffTargetBoss))

	gain := func(entityID uint64) { a.addConditionEvent(entityID, 22, true, 0, 0, 0, "", nil) }

	// Other players, pets and unknown entities are neither "self" nor "boss".
	gain(2)
	gain(3)
	gain(99)
	h.wantPlayed(0)

	gain(1)
	h.wantPlayed(1)
	if h.played[0].ID != selfRule.ID {
		t.Fatalf("self status played rule %q", h.played[0].ID)
	}
	gain(10)
	h.wantPlayed(2)
	if h.played[1].ID != bossRule.ID {
		t.Fatalf("monster status played rule %q", h.played[1].ID)
	}
	if status := h.status(bossRule.ID); status.EntityName != "Glas Ghaibhleann" {
		t.Fatalf("boss rule shows %q", status.EntityName)
	}

	a.addConditionEvent(1, 22, false, 0, 0, 0, "", nil)
	h.advance(customBuffLossGrace)
	h.wantPlayed(3)
}

func TestCustomBuffAppFallsBackToEndTimeForDuration(t *testing.T) {
	a, h := newCustomBuffApp(t)
	rule := h.save(selfCountdownRule(835, 10))

	disableAt := dotNetMillisAt(time.Now().Add(90 * time.Second))
	a.addConditionEvent(1, 835, true, 0, disableAt, 0, "", nil)
	status := h.status(rule.ID)
	if !status.HasDuration || status.TotalTime < 88 || status.TotalTime > 91 {
		t.Fatalf("status = %+v, want a duration of about 90s taken from the end time", status)
	}

	// A duration reported by the packet wins over the clock-based estimate.
	a.addConditionEvent(1, 835, true, 0, disableAt+1, 45, "", nil)
	if status := h.status(rule.ID); status.TotalTime != 45 {
		t.Fatalf("total time = %d, want the packet's 45", status.TotalTime)
	}
}

func TestCustomBuffAppSeedsStatusesOfAppearingEntities(t *testing.T) {
	a, h := newCustomBuffApp(t)
	rule := h.save(toggleRule(22, customBuffTargetBoss))
	timed := toggleRule(23, customBuffTargetBoss)
	timedRule := h.save(timed)

	a.addEntity(&packet.EntityInfo{
		Id:     20,
		Name:   "Ogre",
		RaceId: testMonsterRaceID,
		CharacterConditionMap: map[uint32]*packet.EntityCharacterCondition{
			22: {CCId: 22},
			23: {CCId: 23, DisableAt: dotNetMillisAt(time.Now().Add(2 * time.Minute))},
		},
	})
	// Statuses a monster already had are tracked, not announced.
	h.wantPlayed(0)
	if !h.status(rule.ID).IsActive {
		t.Fatal("status of an appearing monster is not tracked")
	}
	if status := h.status(timedRule.ID); !status.HasDuration || status.TotalTime < 118 || status.TotalTime > 121 {
		t.Fatalf("timed status = %+v, want about 120s remaining", status)
	}

	a.addConditionEvent(20, 22, false, 0, 0, 0, "", nil)
	h.advance(customBuffLossGrace)
	h.wantPlayed(1)
}

func TestCustomBuffAppRestoresCharacterDataSilently(t *testing.T) {
	a, h := newCustomBuffApp(t)
	persistent := h.save(toggleRule(63, customBuffTargetSelf))
	ordinary := h.save(toggleRule(22, customBuffTargetSelf))

	disableAt := dotNetMillisAt(time.Now().Add(10 * time.Minute))
	a.restoreCustomBuffConditions(&packet.CharacterDataPacket{
		Id:     1,
		Name:   "Self",
		RaceId: 10001,
		Conditions: []*packet.CharacterConditionPacket{
			{EntityCharacterCondition: packet.EntityCharacterCondition{CCId: 63, DisableAt: disableAt, Duration: 600}},
			{EntityCharacterCondition: packet.EntityCharacterCondition{CCId: 22}},
		},
	})
	// restorePersistentConditions then replays channel-persistent statuses as
	// ordinary condition events; they are already known and stay silent.
	a.addConditionEvent(1, 63, true, 0, disableAt, 600, "", nil)
	h.wantPlayed(0)
	if !h.status(persistent.ID).IsActive || !h.status(ordinary.ID).IsActive {
		t.Fatal("statuses listed in the character data are not tracked")
	}
	if h.mgr.SelfConditionEnd(63) != disableAt {
		t.Fatal("end time from the character data was not remembered")
	}
}

func TestCustomBuffAppNewRulePicksUpRunningStatus(t *testing.T) {
	a, h := newCustomBuffApp(t)

	// The status starts before any rule watches it.
	disableAt := dotNetMillisAt(time.Now().Add(5 * time.Minute))
	a.addConditionEvent(1, 835, true, 0, disableAt, 300, "", nil)
	a.addConditionEvent(1, 22, true, 0, 0, 0, "", nil)

	countdown, err := a.SaveCustomBuffRule(selfCountdownRule(835, 10))
	if err != nil {
		t.Fatal(err)
	}
	toggle, err := a.SaveCustomBuffRule(toggleRule(22, customBuffTargetSelf))
	if err != nil {
		t.Fatal(err)
	}
	h.wantPlayed(0)
	if status := h.status(countdown.ID); !status.HasDuration || status.TotalTime < 298 || status.TotalTime > 301 {
		t.Fatalf("new countdown rule status = %+v, want about 300s remaining", status)
	}
	if !h.status(toggle.ID).IsActive {
		t.Fatal("new toggle rule does not show the status that is already on")
	}

	a.addConditionEvent(1, 835, false, 0, 0, 0, "", nil)
	if h.mgr.SelfConditionEnd(835) != 0 {
		t.Fatal("end time kept after the status ended")
	}
}

func TestCustomBuffAppForgetsRemovedEntities(t *testing.T) {
	a, h := newCustomBuffApp(t)
	rule := h.save(toggleRule(22, customBuffTargetBoss))
	a.addConditionEvent(10, 22, true, 0, 0, 0, "", nil)
	h.wantPlayed(1)

	// processPacket ignores packets without a message body.
	a.processPacket(&packet.GamePacket{Op: opcodeEntityRemove, Id: 10, Msg: packet.Message{}})
	if h.status(rule.ID).IsActive {
		t.Fatal("status of a removed entity is still tracked")
	}
	h.wantPlayed(1)
}
