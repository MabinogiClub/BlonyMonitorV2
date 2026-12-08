package app

import (
	"strconv"

	"blonymonitorv2/internal/packet"
)

func (a *App) restorePersistentConditions(characterData *packet.CharacterDataPacket) {
	if characterData == nil || characterData.Id == 0 || !isPC(int(characterData.RaceId)) {
		return
	}

	entityID := strconv.FormatUint(characterData.Id, 10)
	// 0x5209 is also emitted for pets/summons. Once the local character is
	// known, a different packet ID must never replace it. When an appearance
	// record is available, use its ownership/type metadata as an additional
	// guard against a pet packet whose character fields resemble a PC.
	a.mu.RLock()
	knownSelfID := a.selfId
	entity, entityKnown := a.entities[entityID]
	a.mu.RUnlock()
	if knownSelfID != "" && knownSelfID != entityID {
		return
	}
	if entityKnown && (entity.OwnerID != 0 || !entity.IsPC) {
		return
	}

	a.setSelfInfo(entityID, characterData.Name)
	// Must run before the events below, which would otherwise announce the
	// persistent statuses to custom rules as newly gained.
	a.restoreCustomBuffConditions(characterData)
	for _, condition := range characterData.Conditions {
		if condition == nil || !isChannelPersistentStatus(condition.CCId) || condition.Duration <= 0 {
			continue
		}
		a.addConditionEvent(
			characterData.Id,
			condition.CCId,
			true,
			condition.AttackerId,
			condition.DisableAt,
			condition.Duration,
			condition.DetailRaw,
			condition.Details,
		)
	}
}

// addConditionEvent ????????
func (a *App) addConditionEvent(entityId uint64, conditionId uint32, isEnable bool, attackerId uint64, disableAt int64, duration int64, rawDetail string, details map[string]packet.ConditionDetailValue) {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := nowCentiseconds()
	entityIdStr := strconv.FormatUint(entityId, 10)
	attackerIdStr := ""
	if attackerId != 0 {
		attackerIdStr = strconv.FormatUint(attackerId, 10)
	}
	a.recordStatusConditionUnsafe(entityId, conditionId, isEnable, rawDetail, details, now)

	entity, entityKnown := a.entities[entityIdStr]
	if entityKnown {
		if isEnable {
			exists := false
			for _, cid := range entity.Conditions {
				if cid == conditionId {
					exists = true
					break
				}
			}
			if !exists {
				entity.Conditions = append(entity.Conditions, conditionId)
			}

		} else {
			for i, cid := range entity.Conditions {
				if cid == conditionId {
					entity.Conditions = append(entity.Conditions[:i], entity.Conditions[i+1:]...)
					break
				}
			}

		}
	}
	if a.buffTimerMgr != nil {
		entityName := a.getEntityNameUnsafe(entityIdStr)
		if entityKnown {
			entityName = entity.Name
		}
		_, targetOnlyNotification := targetOnlyNotificationBuffs[conditionId]
		if targetOnlyNotification {
			entityName = a.targetDisplayNameUnsafe(entityIdStr, entityName)
		}
		isSelfNotification := entityIdStr == a.selfId && !targetOnlyNotification
		isMarkedBossNotification := targetOnlyNotification && shouldMonitorTargetBuffCoverage(entityName)
		if isEnable && (isSelfNotification || isMarkedBossNotification) {
			a.buffTimerMgr.StartTimer(conditionId, entityId, entityName, disableAt, duration)
		} else if !isEnable {
			a.buffTimerMgr.StopTimer(entityId, conditionId)
		}
	}
	a.notifyCustomBuffUnsafe(entityId, conditionId, isEnable, disableAt, duration, packet.ConditionStackCount(details), false)

	entityRaceID := a.getEntityRaceIDUnsafe(entityIdStr)
	entityIsPC := entityRaceID >= 0 && isPC(entityRaceID)
	entityRaceName := ""
	if entityRaceID >= 0 && !entityIsPC {
		entityRaceName = a.getRaceNameUnsafe(entityRaceID)
	}
	a.eventLogs = append(a.eventLogs, EventLog{
		Type:          "condition",
		At:            now,
		EntityID:      entityIdStr,
		EntityName:    a.getEntityNameUnsafe(entityIdStr),
		RaceID:        entityRaceID,
		RaceName:      entityRaceName,
		IsPC:          entityIsPC,
		ConditionID:   conditionId,
		ConditionName: a.getConditionNameUnsafe(conditionId),
		IsEnable:      isEnable,
		AttackerID:    attackerIdStr,
		AttackerName:  a.getEntityNameUnsafe(attackerIdStr),
	})

	if len(a.eventLogs) > 500 {
		a.eventLogs = a.eventLogs[len(a.eventLogs)-500:]
	}
}

// addFinishEvent ??????
// at 是触发该事件的数据包的抓包时刻（厘秒）；为 0 时退回本机时钟。
func (a *App) addFinishEvent(targetId uint64, attackerId uint64, at int64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := at
	if now <= 0 {
		now = nowCentiseconds()
	}
	targetIdStr := strconv.FormatUint(targetId, 10)
	attackerIdStr := ""
	if attackerId != 0 {
		attackerIdStr = strconv.FormatUint(attackerId, 10)
	}

	if targetStat, ok := a.takenStats[targetIdStr]; ok {
		prevDeathTime := targetStat.deathTime
		// 同一目标会反复收到 finish（0x7921 的语义并不等价于"此刻死亡"）：
		// 只有第一次才是真正的结束时刻，若让后续 finish 覆盖 deathTime，
		// duration 会被越推越长（实测单个目标被推后过 12 分钟）。
		if prevDeathTime == 0 || now < prevDeathTime {
			targetStat.deathTime = now
			if a.targetTimerMgr != nil {
				a.targetTimerMgr.OnDeath(targetIdStr)
			}
		}
	}

	targetRaceID := a.getEntityRaceIDUnsafe(targetIdStr)
	targetIsPC := targetRaceID >= 0 && isPC(targetRaceID)
	if targetIsPC {
		a.endStatusIntervalsForEntityUnsafe(targetIdStr, now)
	}
	targetRaceName := ""
	if targetRaceID >= 0 && !targetIsPC {
		targetRaceName = a.getRaceNameUnsafe(targetRaceID)
	}
	a.eventLogs = append(a.eventLogs, EventLog{
		Type:         "finish",
		At:           now,
		EntityID:     targetIdStr,
		EntityName:   a.getEntityNameUnsafe(targetIdStr),
		RaceID:       targetRaceID,
		RaceName:     targetRaceName,
		IsPC:         targetIsPC,
		AttackerID:   attackerIdStr,
		AttackerName: a.getEntityNameUnsafe(attackerIdStr),
	})

	if len(a.eventLogs) > 500 {
		a.eventLogs = a.eventLogs[len(a.eventLogs)-500:]
	}
}

// GetEventLogs ?????? (?????)
func (a *App) GetEventLogs(limit int, filter string) []EventLog {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if limit <= 0 || limit > len(a.eventLogs) {
		limit = len(a.eventLogs)
	}

	result := make([]EventLog, 0, limit)
	for i := len(a.eventLogs) - 1; i >= 0 && len(result) < limit; i-- {
		log := a.eventLogs[i]
		if filter != "" && filter != "all" && log.Type != filter {
			continue
		}
		result = append(result, log)
	}

	return result
}
