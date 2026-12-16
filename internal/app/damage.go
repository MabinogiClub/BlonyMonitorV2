package app

import (
	"sort"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// addDamage 添加伤害记录
func (a *App) addDamage(attackerId, targetId uint64, skillId uint16, damage float32, isCritical bool, metadata ...DamageEventMeta) {
	// 与 packetCentiseconds 同源：没有数据包时间（合成调用）时也用事件时钟，
	// 避免和前面用 pkt.At 落下的记录落在两条时间轴上。
	now := eventNow()
	eventMeta := DamageEventMeta{}
	if len(metadata) > 0 {
		eventMeta = metadata[0]
		if eventMeta.Timestamp > 0 {
			now = eventMeta.Timestamp
		}
	}
	sourceAttackerIdStr := strconv.FormatUint(attackerId, 10)
	targetIdStr := strconv.FormatUint(targetId, 10)
	damageFloat := float64(damage)

	// 用于锁外操作的变量
	var shouldTriggerAttackerTimer bool
	var shouldTriggerTargetTimer bool
	var record DamageRecord
	var pendingAdjusted []DamageRecord
	var obsHit *obsSkillEvent

	// 在锁内完成所有数据更新
	a.mu.Lock()
	a.resetPendingDetailSegmentUnsafe("first damage after leaving battle")

	attackerIdStr, attackerName := a.resolveDamageAttackerUnsafe(sourceAttackerIdStr)
	targetName := a.getEntityNameUnsafe(targetIdStr)
	effectiveDamage, overflowDamage, adjusted := a.adjustDamageAfterKnownDeathUnsafe(targetIdStr, damageFloat)
	a.damageSeq++

	record = DamageRecord{
		Seq:            a.damageSeq,
		AttackerID:     attackerIdStr,
		AttackerName:   attackerName,
		TargetID:       targetIdStr,
		TargetName:     targetName,
		SkillID:        int(skillId),
		Damage:         effectiveDamage,
		RawDamage:      damageFloat,
		OverflowDamage: overflowDamage,
		Adjusted:       adjusted,
		IsCritical:     isCritical,
		At:             now,
	}

	a.damages = append(a.damages, record)
	a.targetDamages[targetIdStr] = append(a.targetDamages[targetIdStr], record)

	// 保留最近 2000 条记录（仅用于图表和最近记录展示）
	if len(a.damages) > 2000 {
		a.damages = a.damages[len(a.damages)-2000:]
	}

	attackerRaceID := a.getEntityRaceIDUnsafe(attackerIdStr)
	attackerIsPC := attackerRaceID >= 0 && isPC(attackerRaceID)
	if !attackerIsPC && a.selfId != "" && attackerIdStr == a.selfId {
		attackerIsPC = true
	}

	// 更新聚合统计（只统计PC造成的伤害；与受到伤害一致，使用 raceId 缓存而非 entities 存活状态）
	if attackerIsPC {
		// 更新攻击者统计
		attackerStat := a.attackerStats[attackerIdStr]
		if attackerStat == nil {
			attackerStat = &attackerAggStats{firstHit: now}
			a.attackerStats[attackerIdStr] = attackerStat
		}
		attackerStat.total += effectiveDamage
		attackerStat.hits++
		if isCritical {
			attackerStat.crits++
		}
		attackerStat.lastHit = now

		// 更新技能统计
		if a.skillStats[attackerIdStr] == nil {
			a.skillStats[attackerIdStr] = make(map[int]*skillAggStats)
		}
		skillStat := a.skillStats[attackerIdStr][int(skillId)]
		if skillStat == nil {
			skillStat = &skillAggStats{}
			a.skillStats[attackerIdStr][int(skillId)] = skillStat
		}
		skillStat.total += effectiveDamage
		skillStat.hits++
		if isCritical {
			skillStat.crits++
			if skillStat.crits == 1 || effectiveDamage < skillStat.critMin {
				skillStat.critMin = effectiveDamage
			}
			if effectiveDamage > skillStat.critMax {
				skillStat.critMax = effectiveDamage
			}
		} else {
			normalHits := skillStat.hits - skillStat.crits
			if normalHits == 1 || effectiveDamage < skillStat.min {
				skillStat.min = effectiveDamage
			}
			if effectiveDamage > skillStat.max {
				skillStat.max = effectiveDamage
			}
		}

		// 更新总伤害
		a.totalDamage += effectiveDamage

		// 更新图表聚合数据（每30秒一个桶，保留2小时）
		// 使用角色名称作为 key，这样同一玩家的不同实体ID会被合并
		chartTimestamp := now / timePrecisionScale
		a.updateChartAggData(attackerName, chartTimestamp, effectiveDamage)

		// 更新按目标分组的图表聚合数据（用于怪物跟踪模式）
		a.updateTargetChartAggData(targetIdStr, attackerName, chartTimestamp, effectiveDamage)

		// 标记需要触发计时器（锁外执行）
		shouldTriggerAttackerTimer = true
	}

	// 更新受到伤害聚合统计（所有伤害都统计，不限于PC）
	attackerRaceName := ""
	if attackerRaceID >= 0 && !attackerIsPC {
		attackerRaceName = a.getRaceNameUnsafe(attackerRaceID)
	}

	targetRaceID := a.getEntityRaceIDUnsafe(targetIdStr)
	targetIsPC := targetRaceID >= 0 && isPC(targetRaceID)
	targetRaceName := ""
	if targetRaceID >= 0 && !targetIsPC {
		targetRaceName = a.getRaceNameUnsafe(targetRaceID)
	}
	targetName = a.getEntityNameUnsafe(targetIdStr)

	targetStat := a.takenStats[targetIdStr]
	if targetStat == nil {
		targetStat = &targetAggStats{
			total:     0,
			attackers: make(map[string]*takenAggStats),
			firstHit:  now,
			name:      targetName,
			raceId:    targetRaceID,
			isPC:      targetIsPC,
		}
		a.takenStats[targetIdStr] = targetStat
	}
	targetStat.total += effectiveDamage
	targetStat.lastHit = now

	attackerTakenStat := targetStat.attackers[attackerIdStr]
	if attackerTakenStat == nil {
		attackerTakenStat = &takenAggStats{
			skills:   make(map[int]*takenSkillAggStats),
			firstHit: now,
			name:     attackerName,
			raceId:   attackerRaceID,
			isPC:     attackerIsPC,
		}
		targetStat.attackers[attackerIdStr] = attackerTakenStat
	}
	attackerTakenStat.total += effectiveDamage
	attackerTakenStat.hits++
	attackerTakenStat.lastHit = now
	if isCritical {
		attackerTakenStat.crits++
	}

	// 更新技能统计
	takenSkillStat := attackerTakenStat.skills[int(skillId)]
	if takenSkillStat == nil {
		takenSkillStat = &takenSkillAggStats{}
		attackerTakenStat.skills[int(skillId)] = takenSkillStat
	}
	takenSkillStat.total += effectiveDamage
	takenSkillStat.hits++
	if isCritical {
		takenSkillStat.crits++
		if takenSkillStat.crits == 1 || effectiveDamage < takenSkillStat.critMin {
			takenSkillStat.critMin = effectiveDamage
		}
		if effectiveDamage > takenSkillStat.critMax {
			takenSkillStat.critMax = effectiveDamage
		}
	} else {
		normalHits := takenSkillStat.hits - takenSkillStat.crits
		if normalHits == 1 || effectiveDamage < takenSkillStat.min {
			takenSkillStat.min = effectiveDamage
		}
		if effectiveDamage > takenSkillStat.max {
			takenSkillStat.max = effectiveDamage
		}
	}
	takenSkillStat.records = append(takenSkillStat.records, SkillHitRecord{
		Seq:                record.Seq,
		Damage:             effectiveDamage,
		RawDamage:          damageFloat,
		OverflowDamage:     overflowDamage,
		Adjusted:           adjusted,
		IsCritical:         isCritical,
		Timestamp:          now,
		CombatActionID:     eventMeta.CombatActionID,
		PrevCombatActionID: eventMeta.PrevCombatActionID,
		SubSkillID:         eventMeta.SubSkillID,
		HitOptions:         eventMeta.HitOptions,
	})

	// 标记需要触发目标计时器（锁外执行）
	shouldTriggerTargetTimer = true

	// 记录伤害事件日志
	a.eventLogs = append(a.eventLogs, EventLog{
		Seq:            record.Seq,
		Type:           "damage",
		At:             now,
		EntityID:       attackerIdStr,
		EntityName:     attackerName,
		RaceID:         attackerRaceID,
		RaceName:       attackerRaceName,
		IsPC:           attackerIsPC,
		TargetID:       targetIdStr,
		TargetName:     targetName,
		TargetRaceID:   targetRaceID,
		TargetRaceName: targetRaceName,
		TargetIsPC:     targetIsPC,
		SkillID:        int(skillId),
		SkillName:      a.getSkillNameUnsafe(int(skillId)),
		Damage:         effectiveDamage,
		RawDamage:      damageFloat,
		OverflowDamage: overflowDamage,
		Adjusted:       adjusted,
		IsCritical:     isCritical,
	})

	// 保留最近 500 条日志
	if len(a.eventLogs) > 500 {
		a.eventLogs = a.eventLogs[len(a.eventLogs)-500:]
	}

	if effectiveDamage > 0 && a.selfId != "" && sourceAttackerIdStr == a.selfId && a.obsHasViewers() {
		obsHit = &obsSkillEvent{
			SkillID: int(skillId),
			Name:    displayOBSSkillName(int(skillId), a.getSkillNameUnsafe(int(skillId))),
			Damage:  effectiveDamage,
			Crit:    isCritical,
			Seq:     record.Seq,
		}
	}

	// 释放锁
	pendingAdjusted = a.resolvePendingBossHPDamageWindowUnsafe(targetIdStr, a.damageSeq)
	a.mu.Unlock()

	// 锁外操作：触发计时器和发送事件
	if shouldTriggerAttackerTimer && a.attackerTimerMgr != nil {
		a.attackerTimerMgr.OnAttack(attackerIdStr)
	}
	if shouldTriggerTargetTimer && a.targetTimerMgr != nil {
		a.targetTimerMgr.OnHit(targetIdStr)
	}

	// 发送事件通知前端更新（移到锁外）
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "damage", record)
		for _, adjustedRecord := range pendingAdjusted {
			runtime.EventsEmit(a.ctx, "damage", adjustedRecord)
		}
	}
	if obsHit != nil {
		a.publishOBSSkill(obsHit)
	}
}

// resolveDamageAttackerUnsafe applies EMA's summon attribution rules.
// The caller must hold a.mu for reading.
func (a *App) resolveDamageAttackerUnsafe(sourceAttackerID string) (string, string) {
	sourceEntity := a.entities[sourceAttackerID]
	creditedAttackerID := sourceAttackerID

	if sourceEntity != nil && sourceEntity.OwnerID != 0 {
		ownerID := strconv.FormatUint(sourceEntity.OwnerID, 10)
		ownerIsLocal := a.selfId != "" && ownerID == a.selfId
		ownerEntity := a.entities[ownerID]
		ownerIsPC := ownerEntity != nil && ownerEntity.IsPC
		if ownerIsLocal || ownerIsPC {
			creditedAttackerID = ownerID
		}
	}

	creditedToOwner := creditedAttackerID != sourceAttackerID
	if entity := a.entities[creditedAttackerID]; entity != nil && entity.Name != "" {
		return creditedAttackerID, entity.Name
	}
	if creditedToOwner && creditedAttackerID == a.selfId && a.selfName != "" {
		return creditedAttackerID, a.selfName
	}
	if !creditedToOwner {
		return creditedAttackerID, a.getEntityNameUnsafe(sourceAttackerID)
	}
	return creditedAttackerID, ""
}

// GetDamageByAttacker 获取按攻击者分组的伤害统计
func (a *App) GetDamageByAttacker() []DamageStats {
	exportDamage := a.getExportDamage()

	a.mu.RLock()
	defer a.mu.RUnlock()
	adjustedTotal := a.aggregateAdjustedPCDamageUnsafe(exportDamage)
	for _, cumulative := range a.cumulativeAttackerStats {
		adjustedTotal += cumulative.total
	}

	attackerIDs := make(map[string]struct{}, len(a.attackerStats)+len(a.cumulativeAttackerStats))
	for id := range a.attackerStats {
		attackerIDs[id] = struct{}{}
	}
	for id := range a.cumulativeAttackerStats {
		attackerIDs[id] = struct{}{}
	}

	result := make([]DamageStats, 0, len(attackerIDs))
	now := eventNow()
	for id := range attackerIDs {
		stats := a.attackerStats[id]
		cumulative := a.cumulativeAttackerStats[id]
		attackerTotal, hits, crits := a.aggregateAttackerHitRecordsUnsafe(id, exportDamage)
		combatDuration := 0.0
		name := ""
		if cumulative != nil {
			attackerTotal += cumulative.total
			hits += cumulative.hits
			crits += cumulative.crits
			combatDuration = cumulative.combatDuration
			name = cumulative.name
		}

		dps := 0.0
		status := "idle"
		isActive := stats != nil && now-stats.lastHit < 8*timePrecisionScale
		if isActive {
			status = "active"
		}

		if stats != nil {
			segmentEnd := stats.lastHit
			if isActive && now > stats.firstHit {
				segmentEnd = now
			}
			combatDuration += durationSeconds(stats.firstHit, segmentEnd)
		}
		if combatDuration > 0 {
			dps = attackerTotal / combatDuration
		}

		percent := 0.0
		if adjustedTotal > 0 {
			percent = (attackerTotal / adjustedTotal) * 100
		}

		if stats != nil || name == "" {
			name = a.getEntityNameUnsafe(id)
		}
		result = append(result, DamageStats{
			ID:          id,
			Name:        name,
			TotalDamage: attackerTotal,
			DPS:         dps,
			Percent:     percent,
			HitCount:    hits,
			CritCount:   crits,
			Status:      status,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].TotalDamage > result[j].TotalDamage
	})

	return result
}

// GetDamageBySkill 获取按技能分组的伤害统计
func (a *App) GetDamageBySkill() []AttackerWithSkills {
	exportDamage := a.getExportDamage()

	a.mu.RLock()
	defer a.mu.RUnlock()
	adjustedTotal := a.aggregateAdjustedPCDamageUnsafe(exportDamage)
	for _, cumulative := range a.cumulativeAttackerStats {
		adjustedTotal += cumulative.total
	}

	attackerIDs := make(map[string]struct{}, len(a.skillStats)+len(a.cumulativeAttackerStats))
	for id := range a.skillStats {
		attackerIDs[id] = struct{}{}
	}
	for id := range a.cumulativeAttackerStats {
		attackerIDs[id] = struct{}{}
	}

	result := make([]AttackerWithSkills, 0, len(attackerIDs))
	now := eventNow()
	for attackerId := range attackerIDs {
		skillMap := a.skillStats[attackerId]
		attackerStat := a.attackerStats[attackerId]
		cumulative := a.cumulativeAttackerStats[attackerId]

		attackerTotal, _, _ := a.aggregateAttackerHitRecordsUnsafe(attackerId, exportDamage)
		combatDuration := 0.0
		name := ""
		if cumulative != nil {
			attackerTotal += cumulative.total
			combatDuration = cumulative.combatDuration
			name = cumulative.name
		}

		status := "idle"
		isActive := attackerStat != nil && now-attackerStat.lastHit < 8*timePrecisionScale
		if isActive {
			status = "active"
		}

		dps := 0.0
		if attackerStat != nil {
			segmentEnd := attackerStat.lastHit
			if isActive && now > attackerStat.firstHit {
				segmentEnd = now
			}
			combatDuration += durationSeconds(attackerStat.firstHit, segmentEnd)
		}
		if combatDuration > 0 {
			dps = attackerTotal / combatDuration
		}

		percent := 0.0
		if adjustedTotal > 0 {
			percent = (attackerTotal / adjustedTotal) * 100
		}

		mergedSkillRecords := make(map[int][]SkillHitRecord)
		for _, targetStat := range a.takenStats {
			att := targetStat.attackers[attackerId]
			if att == nil {
				continue
			}
			for skillID, skillStat := range att.skills {
				mergedSkillRecords[skillID] = append(mergedSkillRecords[skillID], skillStat.records...)
			}
		}

		skillIDs := make(map[int]struct{}, len(skillMap))
		for skillID := range skillMap {
			skillIDs[skillID] = struct{}{}
		}
		if cumulative != nil {
			for skillID := range cumulative.skills {
				skillIDs[skillID] = struct{}{}
			}
		}

		skills := make([]SkillDamageStats, 0, len(skillIDs))
		for skillId := range skillIDs {
			records := mergedSkillRecords[skillId]
			var cumulativeSkill *skillAggStats
			if cumulative != nil {
				cumulativeSkill = cumulative.skills[skillId]
			}
			skills = append(skills, mergedSkillDamageStats(
				skillId,
				cumulativeSkill,
				records,
				exportDamage,
				attackerTotal,
				a.getSkillNameUnsafe(skillId),
			))
		}

		sort.Slice(skills, func(i, j int) bool {
			return skills[i].TotalDamage > skills[j].TotalDamage
		})

		if attackerStat != nil || name == "" {
			name = a.getEntityNameUnsafe(attackerId)
		}
		result = append(result, AttackerWithSkills{
			ID:          attackerId,
			Name:        name,
			TotalDamage: attackerTotal,
			DPS:         dps,
			Percent:     percent,
			Skills:      skills,
			Status:      status,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].TotalDamage > result[j].TotalDamage
	})

	return result
}

// GetDamageTaken 获取受到伤害统计
func (a *App) GetDamageTaken() []TargetDamageStats {
	if a.analysisLoggingEnabled() {
		damageTakenStarted := time.Now()
		defer func() { a.recordDamageTaken(time.Since(damageTakenStarted)) }()
	}
	exportDamage := a.getExportDamage()

	a.mu.RLock()
	defer a.mu.RUnlock()

	result := make([]TargetDamageStats, 0)
	now := eventNow()
	retainedTargets := a.retainedTakenTargetIDsUnsafe(0, false)
	for targetId, targetStat := range a.takenStats {
		if _, ok := retainedTargets[targetId]; !ok {
			continue
		}
		targetTotal := a.aggregateTargetHitRecordsUnsafe(targetId, exportDamage)
		attackers := make([]AttackerWithSkills, 0)

		for attackerId, stats := range targetStat.attackers {
			attackerTotal := 0.0
			for _, skillStat := range stats.skills {
				t, _, _, _, _, _, _, _, _ := aggregateHitRecordsWithExport(skillStat.records, exportDamage)
				attackerTotal += t
			}

			percent := 0.0
			if targetTotal > 0 {
				percent = (attackerTotal / targetTotal) * 100
			}

			attackerIsActive := now-stats.lastHit < 8*timePrecisionScale

			var endTime int64
			if attackerIsActive {
				endTime = now
				if targetStat.deathTime > 0 {
					endTime = targetStat.deathTime
				}
			} else {
				endTime = stats.lastHit
			}

			attackerDps := attackerTotal / durationSeconds(targetStat.firstHit, endTime)

			skills := make([]SkillDamageStats, 0)
			for skillId, skillStat := range stats.skills {
				if len(skillStat.records) == 0 {
					continue
				}
				skills = append(skills, a.buildSkillDamageStatsFromRecordsUnsafe(skillId, skillStat.records, exportDamage, attackerTotal))
			}

			// 按伤害排序技能
			sort.Slice(skills, func(i, j int) bool {
				// 主排序：按伤害降序
				if skills[i].TotalDamage != skills[j].TotalDamage {
					return skills[i].TotalDamage > skills[j].TotalDamage
				}
				// 次排序：按技能ID排序（保证稳定性）
				return skills[i].SkillID < skills[j].SkillID
			})

			// 计算该攻击者的状态
			attackerStatus := "idle"
			if now-stats.lastHit < 8*timePrecisionScale {
				attackerStatus = "active"
			}

			attackers = append(attackers, AttackerWithSkills{
				ID:          attackerId,
				Name:        formatDisplayName(attackerId, stats.name, stats.raceId, stats.isPC),
				TotalDamage: attackerTotal,
				DPS:         attackerDps,
				Percent:     percent,
				IsPC:        stats.isPC,
				Skills:      skills,
				Status:      attackerStatus,
			})
		}

		sort.Slice(attackers, func(i, j int) bool {
			// 主排序：按伤害降序
			if attackers[i].TotalDamage != attackers[j].TotalDamage {
				return attackers[i].TotalDamage > attackers[j].TotalDamage
			}
			// 次排序：按ID排序（保证稳定性）
			return attackers[i].ID < attackers[j].ID
		})

		// 计算状态：根据死亡时间和最后受击时间判断
		status := "idle"
		targetIsActive := false
		if targetStat.deathTime > 0 {
			status = "dead"
		} else if now-targetStat.lastHit < 8*timePrecisionScale {
			status = "active"
			targetIsActive = true
		}

		// 计算DPS和存活时间
		// 根据目标状态决定使用哪个时间点
		var endTime int64
		if status == "dead" {
			// 已死亡：使用死亡时间（固定值）
			endTime = targetStat.deathTime
		} else if targetIsActive {
			// active：使用当前时间（实时刷新）
			endTime = now
		} else {
			// idle：使用最后受击时间（固定值）
			endTime = targetStat.lastHit
		}

		duration := durationSeconds(targetStat.firstHit, endTime)
		dps := targetTotal / duration
		participants := make(map[string]buffParticipant)
		for attackerID, attackerStats := range targetStat.attackers {
			if !attackerStats.isPC {
				continue
			}
			participants[attackerID] = buffParticipant{
				name:   formatDisplayName(attackerID, attackerStats.name, attackerStats.raceId, true),
				isSelf: attackerID == a.selfId,
			}
		}
		targetDisplayName := formatDisplayName(targetId, targetStat.name, targetStat.raceId, targetStat.isPC)
		buffCoverage, targetBuffCoverage := a.buildBuffCoverageForTargetUnsafe(targetStat.firstHit, endTime, targetId, targetDisplayName, participants, targetStat.name)

		result = append(result, TargetDamageStats{
			ID:                 targetId,
			Name:               formatDisplayName(targetId, targetStat.name, targetStat.raceId, targetStat.isPC),
			TotalDamage:        targetTotal,
			DPS:                dps,
			Duration:           duration,
			Attackers:          attackers,
			Status:             status,
			AppearedAt:         targetStat.firstHit,
			EndedAt:            endTime,
			BuffCoverage:       buffCoverage,
			TargetBuffCoverage: targetBuffCoverage,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		// 主排序：按伤害降序
		if result[i].TotalDamage != result[j].TotalDamage {
			return result[i].TotalDamage > result[j].TotalDamage
		}
		// 次排序：按ID排序（保证稳定性）
		return result[i].ID < result[j].ID
	})

	return result
}

// updateChartAggData 更新图表聚合数据
// 按角色名称聚合（而非实体ID），这样同一个玩家在不同情况下（如进塔）会合并统计
// 注意：调用此方法前必须持有写锁
func (a *App) updateChartAggData(attackerName string, timestamp int64, damage float64) {
	// 使用角色名称作为 key（而非实体ID）
	// 这样同一个玩家即使有多个实体ID也会被合并
	chartData := a.chartAggData[attackerName]
	if chartData == nil {
		chartData = &chartAttackerData{
			buckets: make(map[int64]float64),
			times:   make([]int64, 0),
		}
		a.chartAggData[attackerName] = chartData
	}

	// 计算时间桶（对齐到30秒）
	bucket := timestamp - (timestamp % ChartBucketSeconds)

	// 如果是新的时间桶，添加到时间列表
	if _, exists := chartData.buckets[bucket]; !exists {
		chartData.times = append(chartData.times, bucket)
	}

	// 累加伤害到对应时间桶
	chartData.buckets[bucket] += damage

	// 清理过期数据（超过2小时的）
	cutoff := timestamp - ChartMaxDurationSecs
	newTimes := make([]int64, 0, len(chartData.times))
	for _, t := range chartData.times {
		if t >= cutoff {
			newTimes = append(newTimes, t)
		} else {
			delete(chartData.buckets, t)
		}
	}
	chartData.times = newTimes
}

// GetChartData 获取图表数据
// 从聚合数据中读取，每30秒一个数据点，最多显示2小时（240个点）
// 只返回已完成的时间桶，排除当前正在进行的时间桶，避免数据跳动
// 数据按角色名称聚合，同一玩家的不同实体ID会被合并
func (a *App) GetChartData() []ChartSeries {
	a.mu.RLock()
	defer a.mu.RUnlock()

	// 计算当前正在进行的时间桶（需要排除）
	now := time.Now().Unix()
	currentBucket := now - (now % ChartBucketSeconds)

	result := make([]ChartSeries, 0)

	for attackerName, chartData := range a.chartAggData {
		if chartData == nil || len(chartData.times) == 0 {
			continue
		}

		// 收集并排序时间点
		times := make([]int64, len(chartData.times))
		copy(times, chartData.times)
		sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })

		// 计算每30秒的DPS（伤害/30秒 = 每秒伤害）
		// 只包含已完成的时间桶（排除当前正在进行的）
		data := make([]ChartDataPoint, 0, len(times))
		for _, t := range times {
			// 跳过当前正在进行的时间桶
			if t >= currentBucket {
				continue
			}
			damage := chartData.buckets[t]
			// 每30秒的伤害量除以30得到每秒伤害（DPS）
			dps := damage / float64(ChartBucketSeconds)
			data = append(data, ChartDataPoint{
				Time:   t * 1000, // 转换为毫秒给前端
				Damage: dps,
			})
		}

		// 只有有数据的才添加到结果
		// 现在 key 就是角色名称，ID 和 Name 都使用它
		if len(data) > 0 {
			result = append(result, ChartSeries{
				ID:   attackerName,
				Name: attackerName,
				Data: data,
			})
		}
	}

	// 按平均DPS排序（计算所有时间段的平均DPS）
	sort.Slice(result, func(i, j int) bool {
		iAvg := 0.0
		jAvg := 0.0
		if len(result[i].Data) > 0 {
			sum := 0.0
			for _, point := range result[i].Data {
				sum += point.Damage
			}
			iAvg = sum / float64(len(result[i].Data))
		}
		if len(result[j].Data) > 0 {
			sum := 0.0
			for _, point := range result[j].Data {
				sum += point.Damage
			}
			jAvg = sum / float64(len(result[j].Data))
		}
		return iAvg > jAvg
	})

	return result
}

// updateTargetChartAggData 更新按目标分组的图表聚合数据
// 用于怪物跟踪模式下显示针对特定怪物的DPS曲线
// 注意：调用此方法前必须持有写锁
func (a *App) updateTargetChartAggData(targetId string, attackerName string, timestamp int64, damage float64) {
	targetChart := a.targetChartAggData[targetId]
	if targetChart == nil {
		targetChart = make(map[string]*chartAttackerData)
		a.targetChartAggData[targetId] = targetChart
	}

	chartData := targetChart[attackerName]
	if chartData == nil {
		chartData = &chartAttackerData{
			buckets: make(map[int64]float64),
			times:   make([]int64, 0),
		}
		targetChart[attackerName] = chartData
	}

	// 计算时间桶（对齐到30秒）
	bucket := timestamp - (timestamp % ChartBucketSeconds)

	// 如果是新的时间桶，添加到时间列表
	if _, exists := chartData.buckets[bucket]; !exists {
		chartData.times = append(chartData.times, bucket)
	}

	// 累加伤害到对应时间桶
	chartData.buckets[bucket] += damage

	// 清理过期数据（超过2小时的）
	cutoff := timestamp - ChartMaxDurationSecs
	newTimes := make([]int64, 0, len(chartData.times))
	for _, t := range chartData.times {
		if t >= cutoff {
			newTimes = append(newTimes, t)
		} else {
			delete(chartData.buckets, t)
		}
	}
	chartData.times = newTimes
}

// GetChartDataForTarget 获取针对特定目标的图表数据
// 与 GetChartData 类似，但只返回对指定目标造成伤害的DPS曲线
func (a *App) GetChartDataForTarget(targetId string) []ChartSeries {
	a.mu.RLock()
	defer a.mu.RUnlock()

	// 计算当前正在进行的时间桶（需要排除）
	now := time.Now().Unix()
	currentBucket := now - (now % ChartBucketSeconds)

	result := make([]ChartSeries, 0)

	targetChart := a.targetChartAggData[targetId]
	if targetChart == nil {
		return result
	}

	for attackerName, chartData := range targetChart {
		if chartData == nil || len(chartData.times) == 0 {
			continue
		}

		// 收集并排序时间点
		times := make([]int64, len(chartData.times))
		copy(times, chartData.times)
		sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })

		// 计算每30秒的DPS（伤害/30秒 = 每秒伤害）
		// 只包含已完成的时间桶（排除当前正在进行的）
		data := make([]ChartDataPoint, 0, len(times))
		for _, t := range times {
			if t >= currentBucket {
				continue
			}
			damage := chartData.buckets[t]
			dps := damage / float64(ChartBucketSeconds)
			data = append(data, ChartDataPoint{
				Time:   t * 1000, // 转换为毫秒给前端
				Damage: dps,
			})
		}

		if len(data) > 0 {
			result = append(result, ChartSeries{
				ID:   attackerName,
				Name: attackerName,
				Data: data,
			})
		}
	}

	// 按平均DPS排序
	sort.Slice(result, func(i, j int) bool {
		iAvg := 0.0
		jAvg := 0.0
		if len(result[i].Data) > 0 {
			sum := 0.0
			for _, point := range result[i].Data {
				sum += point.Damage
			}
			iAvg = sum / float64(len(result[i].Data))
		}
		if len(result[j].Data) > 0 {
			sum := 0.0
			for _, point := range result[j].Data {
				sum += point.Damage
			}
			jAvg = sum / float64(len(result[j].Data))
		}
		return iAvg > jAvg
	})

	return result
}

// HasActivePlayer 检查是否有活跃玩家（最近8秒内有攻击）
// 用于前端判断是否需要更新图表
func (a *App) HasActivePlayer() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	now := eventNow()
	for _, stats := range a.attackerStats {
		if now-stats.lastHit < 8*timePrecisionScale {
			return true
		}
	}
	return false
}

// GetRecentDamages 获取最近伤害记录
func (a *App) GetRecentDamages(limit int) []DamageRecord {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if len(a.damages) <= limit {
		result := make([]DamageRecord, len(a.damages))
		copy(result, a.damages)
		return result
	}
	result := make([]DamageRecord, limit)
	copy(result, a.damages[len(a.damages)-limit:])
	return result
}

// -.-.-.-.-.-.-.-.-.-.-.-.-.-.-.-.-.-.-.-.-.-.-.-.-.
// 获取ID后缀用于区分同种族的不同个体
func getIdSuffix(id string) string {
	if len(id) > 4 {
		return id[len(id)-4:]
	}
	return id
}

// 根据缓存信息生成显示名称
// PC: 使用名字
// 怪物: 使用种族名 + ID后缀（从数据库查询）
func formatDisplayName(id, name string, raceId int, isPC bool) string {
	if isPC && name != "" {
		return name
	} else {
		// 非PC优先从数据库获取种族名（走进程内缓存，见 resource_cache.go）
		raceName := raceNameCache.name(raceId)
		if raceName != "" {
			return raceName + " #" + getIdSuffix(id)
		}
		if name != "" {
			return name + " #" + getIdSuffix(id)
		}
	}

	// 最后返回ID的后6位
	if len(id) > 6 {
		return id[len(id)-6:]
	}
	return id
}
