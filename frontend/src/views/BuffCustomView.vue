<script setup lang="ts">
/**
 * Buff 通知 - 自定义配置：用户自选状态、对象、提示时机与提示音，并可导入导出。
 */

import { computed, onMounted, onUnmounted, ref } from 'vue'
import { showFailToast, showSuccessToast } from 'vant'
import {
  ApplyCustomBuffImport,
  ChooseCustomBuffImport,
  ChooseCustomBuffSound,
  DeleteCustomBuffRule,
  ExportCustomBuffRules,
  GetBuiltinBuffSounds,
  GetConditionCatalog,
  GetCustomBuffRules,
  PreviewCustomBuffSound,
  SaveCustomBuffRule,
  SetCustomBuffRuleEnabled,
} from '../../wailsjs/go/app/App'
import { app, db } from '../../wailsjs/go/models'
import { BrowserOpenURL } from '../../wailsjs/runtime/runtime'
import { getBuffIconUrl } from '../utils/buffIcons'

type RuleStatus = app.CustomBuffRuleStatus
type Rule = app.CustomBuffRule
type CatalogEntry = db.ConditionCatalogEntry
type Target = 'self' | 'boss'
type Trigger = 'countdown' | 'toggle' | 'stack'
type SoundKind = 'default' | 'builtin' | 'custom'

interface RuleDraft {
  id: string
  conditionId: number | null
  name: string
  enabled: boolean
  target: Target
  targetName: string
  trigger: Trigger
  thresholdSec: number
  notifyOnGain: boolean
  notifyOnLose: boolean
  stackThreshold: number
  soundKind: SoundKind
  // The builtin and custom choices are kept apart so switching the sound kind
  // back and forth does not lose either.
  builtinFile: string
  customFile: string
  customName: string
}

const MAX_THRESHOLD_SEC = 3600
const MAX_STACK_THRESHOLD = 99
const MAX_SEARCH_RESULTS = 60
const FEEDBACK_URL = 'https://github.com/MabinogiClub/BlonyMonitorV2/issues'

const statuses = ref<RuleStatus[]>([])
const catalog = ref<CatalogEntry[]>([])
const builtinSounds = ref<app.CustomBuffSound[]>([])
const loaded = ref(false)

const editorVisible = ref(false)
const draft = ref<RuleDraft>(newDraft())
const pickingBuff = ref(false)
const search = ref('')
const saving = ref(false)
const confirmingDelete = ref(false)

const importPreview = ref<app.CustomBuffImportPreview | null>(null)
const importing = ref(false)

let refreshTimer: number | null = null
let confirmDeleteTimer: number | null = null

const catalogById = computed(() => new Map(catalog.value.map(entry => [entry.id, entry])))

const searchResults = computed(() => {
  const keyword = search.value.trim().toLowerCase()
  if (!keyword) return catalog.value
  return catalog.value.filter(entry =>
    String(entry.id).startsWith(keyword) ||
    entry.name.toLowerCase().includes(keyword) ||
    entry.engName.toLowerCase().includes(keyword) ||
    entry.description.toLowerCase().includes(keyword))
})
const shownResults = computed(() => searchResults.value.slice(0, MAX_SEARCH_RESULTS))

const draftBuff = computed(() => {
  const id = draft.value.conditionId
  if (id === null) return null
  return catalogById.value.get(id) ?? { id, name: draft.value.name, engName: '', description: '' }
})

const draftProblem = computed(() => {
  const value = draft.value
  if (value.conditionId === null) return '请先选择一个状态'
  if (value.trigger === 'countdown') {
    if (!Number.isInteger(value.thresholdSec) || value.thresholdSec < 1 || value.thresholdSec > MAX_THRESHOLD_SEC) {
      return `倒计时需在 1～${MAX_THRESHOLD_SEC} 秒之间`
    }
  } else if (value.trigger === 'stack') {
    if (!Number.isInteger(value.stackThreshold) || value.stackThreshold < 1 || value.stackThreshold > MAX_STACK_THRESHOLD) {
      return `层数需在 1～${MAX_STACK_THRESHOLD} 层之间`
    }
  } else if (!value.notifyOnGain && !value.notifyOnLose) {
    return '至少勾选“获得时”或“消失时”'
  }
  if (value.soundKind === 'builtin' && !value.builtinFile) return '请选择一个内置提示音'
  if (value.soundKind === 'custom' && !value.customFile) return '请选择一个 WAV 文件'
  return ''
})

function newDraft(): RuleDraft {
  return {
    id: '',
    conditionId: null,
    name: '',
    enabled: true,
    target: 'self',
    targetName: '',
    trigger: 'countdown',
    thresholdSec: 30,
    notifyOnGain: true,
    notifyOnLose: true,
    stackThreshold: 5,
    soundKind: 'default',
    builtinFile: '',
    customFile: '',
    customName: '',
  }
}

function draftFromRule(rule: Rule): RuleDraft {
  const soundKind: SoundKind = rule.soundKind === 'builtin' || rule.soundKind === 'custom' ? rule.soundKind : 'default'
  const trigger: Trigger = rule.trigger === 'toggle' || rule.trigger === 'stack' ? rule.trigger : 'countdown'
  const isToggle = trigger === 'toggle'
  return {
    id: rule.id,
    conditionId: rule.conditionId,
    name: rule.name,
    enabled: rule.enabled,
    target: rule.target === 'boss' ? 'boss' : 'self',
    targetName: rule.targetName,
    trigger,
    thresholdSec: trigger === 'countdown' ? rule.thresholdSec : 30,
    notifyOnGain: isToggle ? rule.notifyOnGain : true,
    notifyOnLose: isToggle ? rule.notifyOnLose : true,
    stackThreshold: trigger === 'stack' ? rule.stackThreshold : 5,
    soundKind,
    builtinFile: soundKind === 'builtin' ? rule.soundFile : '',
    customFile: soundKind === 'custom' ? rule.soundFile : '',
    customName: soundKind === 'custom' ? rule.soundName : '',
  }
}

function draftSound(value: RuleDraft): app.CustomBuffSound {
  if (value.soundKind === 'builtin') {
    const builtin = builtinSounds.value.find(sound => sound.file === value.builtinFile)
    return app.CustomBuffSound.createFrom({ kind: 'builtin', file: value.builtinFile, name: builtin?.name ?? value.builtinFile })
  }
  if (value.soundKind === 'custom') {
    return app.CustomBuffSound.createFrom({ kind: 'custom', file: value.customFile, name: value.customName })
  }
  return app.CustomBuffSound.createFrom({ kind: 'default', file: '', name: '' })
}

function errorText(error: unknown): string {
  if (typeof error === 'string') return error
  if (error instanceof Error) return error.message
  return '操作失败'
}

function openFeedback() {
  if (typeof window !== 'undefined' && window.runtime) {
    BrowserOpenURL(FEEDBACK_URL)
    return
  }
  window.open(FEEDBACK_URL, '_blank', 'noopener,noreferrer')
}

async function loadStatuses() {
  try {
    statuses.value = await GetCustomBuffRules() || []
  } catch (error) {
    console.error('加载自定义 Buff 规则失败:', error)
  }
}

function buffName(entry: { id: number, name: string, engName: string }): string {
  return entry.name || entry.engName || `状态 ${entry.id}`
}

function targetText(rule: Rule): string {
  if (rule.target !== 'boss') return '自己'
  return rule.targetName ? `Boss：${rule.targetName}` : 'Boss'
}

function triggerText(rule: Rule): string {
  if (rule.trigger === 'stack') return `达到 ${rule.stackThreshold} 层时提示`
  if (rule.trigger !== 'toggle') return `剩余 ${rule.thresholdSec} 秒时提示`
  if (rule.notifyOnGain && rule.notifyOnLose) return '获得、消失时提示'
  return rule.notifyOnGain ? '获得时提示' : '消失时提示'
}

function soundText(rule: Rule): string {
  return rule.soundKind === 'default' ? '默认提示音' : rule.soundName
}

function formatTime(seconds: number): string {
  if (seconds <= 0) return '0:00'
  const m = Math.floor(seconds / 60)
  const s = seconds % 60
  return `${m}:${s.toString().padStart(2, '0')}`
}

function isTimed(status: RuleStatus): boolean {
  return status.isActive && status.hasDuration && status.totalTime > 0
}

function stateText(status: RuleStatus): string {
  if (!status.isActive) return '--:--'
  if (status.rule.trigger === 'stack' && status.stacks > 0) return `${status.stacks} 层`
  return isTimed(status) ? formatTime(status.remainingTime) : '生效中'
}

function stateTitle(status: RuleStatus): string {
  if (!status.isActive) return ''
  const parts: string[] = []
  if (status.rule.target === 'boss' && status.entityName) {
    parts.push(status.activeCount > 1 ? `${status.entityName} 等 ${status.activeCount} 个目标` : status.entityName)
  }
  if (status.rule.trigger === 'countdown' && !status.hasDuration) {
    parts.push('这次没有收到持续时间，无法倒计时')
  }
  if (status.rule.trigger === 'stack' && isTimed(status)) {
    parts.push(`剩余 ${formatTime(status.remainingTime)}`)
  }
  return parts.join('；')
}

function progress(status: RuleStatus): number {
  if (!isTimed(status)) return 0
  return Math.max(0, Math.min(100, (status.remainingTime / status.totalTime) * 100))
}

// Countdown and stack rules turn red once their reminder threshold is reached.
function isDue(status: RuleStatus): boolean {
  if (status.rule.trigger === 'stack') {
    return status.isActive && status.stacks >= status.rule.stackThreshold
  }
  return isTimed(status) && status.rule.trigger === 'countdown' && status.remainingTime <= status.rule.thresholdSec
}

async function toggleEnabled(status: RuleStatus, enabled: boolean) {
  try {
    await SetCustomBuffRuleEnabled(status.rule.id, enabled)
    status.rule.enabled = enabled
  } catch (error) {
    showFailToast(errorText(error))
    await loadStatuses()
  }
}

function resetDeleteConfirmation() {
  confirmingDelete.value = false
  if (confirmDeleteTimer !== null) {
    clearTimeout(confirmDeleteTimer)
    confirmDeleteTimer = null
  }
}

function openEditor(rule?: Rule) {
  draft.value = rule ? draftFromRule(rule) : newDraft()
  pickingBuff.value = !rule
  search.value = ''
  resetDeleteConfirmation()
  editorVisible.value = true
}

function closeEditor() {
  editorVisible.value = false
  resetDeleteConfirmation()
}

function pickBuff(entry: CatalogEntry) {
  draft.value.conditionId = entry.id
  draft.value.name = buffName(entry)
  pickingBuff.value = false
}

async function selectSoundKind(kind: SoundKind) {
  const value = draft.value
  if (kind === 'builtin' && !value.builtinFile) {
    value.builtinFile = builtinSounds.value[0]?.file ?? ''
  }
  if (kind === 'custom' && !value.customFile) {
    // Nothing picked yet: stay on the current kind unless a file is chosen.
    await chooseCustomSound()
    return
  }
  value.soundKind = kind
}

async function chooseCustomSound() {
  try {
    const sound = await ChooseCustomBuffSound()
    if (!sound.kind) return
    draft.value.customFile = sound.file
    draft.value.customName = sound.name
    draft.value.soundKind = 'custom'
  } catch (error) {
    showFailToast(errorText(error))
  }
}

async function previewSound() {
  try {
    await PreviewCustomBuffSound(draftSound(draft.value))
  } catch (error) {
    showFailToast(errorText(error))
  }
}

async function saveDraft() {
  const value = draft.value
  if (draftProblem.value || value.conditionId === null || saving.value) return
  const sound = draftSound(value)
  saving.value = true
  try {
    await SaveCustomBuffRule(app.CustomBuffRule.createFrom({
      id: value.id,
      conditionId: value.conditionId,
      name: value.name,
      enabled: value.enabled,
      target: value.target,
      targetName: value.target === 'boss' ? value.targetName.trim() : '',
      trigger: value.trigger,
      thresholdSec: value.trigger === 'countdown' ? value.thresholdSec : 0,
      notifyOnGain: value.trigger === 'toggle' && value.notifyOnGain,
      notifyOnLose: value.trigger === 'toggle' && value.notifyOnLose,
      stackThreshold: value.trigger === 'stack' ? value.stackThreshold : 0,
      soundKind: sound.kind,
      soundFile: sound.file,
      soundName: sound.name,
    }))
    closeEditor()
    await loadStatuses()
  } catch (error) {
    showFailToast(errorText(error))
  } finally {
    saving.value = false
  }
}

async function deleteDraft() {
  if (!confirmingDelete.value) {
    // The first click only arms the button, so a slip does not delete a rule.
    confirmingDelete.value = true
    confirmDeleteTimer = window.setTimeout(resetDeleteConfirmation, 3000)
    return
  }
  try {
    await DeleteCustomBuffRule(draft.value.id)
    closeEditor()
    await loadStatuses()
  } catch (error) {
    showFailToast(errorText(error))
  }
}

async function exportRules() {
  try {
    const path = await ExportCustomBuffRules()
    if (path) showSuccessToast('已导出配置包')
  } catch (error) {
    showFailToast(errorText(error))
  }
}

async function chooseImport() {
  try {
    const preview = await ChooseCustomBuffImport()
    if (preview.selected) importPreview.value = preview
  } catch (error) {
    showFailToast(errorText(error))
  }
}

async function applyImport(replace: boolean) {
  if (importing.value) return
  importing.value = true
  try {
    const result = await ApplyCustomBuffImport(replace)
    importPreview.value = null
    await loadStatuses()
    const parts = [`新增 ${result.added} 条`]
    if (result.updated > 0) parts.push(`更新 ${result.updated} 条`)
    if (result.skipped > 0) parts.push(`跳过 ${result.skipped} 条`)
    showSuccessToast(parts.join('，'))
  } catch (error) {
    showFailToast(errorText(error))
  } finally {
    importing.value = false
  }
}

function hideBrokenIcon(event: Event) {
  (event.target as HTMLElement).style.visibility = 'hidden'
}

onMounted(async () => {
  await loadStatuses()
  loaded.value = true
  refreshTimer = window.setInterval(loadStatuses, 1000)
  try {
    const [conditions, sounds] = await Promise.all([GetConditionCatalog(), GetBuiltinBuffSounds()])
    catalog.value = conditions || []
    builtinSounds.value = sounds || []
  } catch (error) {
    console.error('加载状态列表失败:', error)
  }
})

onUnmounted(() => {
  if (refreshTimer !== null) clearInterval(refreshTimer)
  resetDeleteConfirmation()
})
</script>

<template>
  <div class="custom-buffs">
    <div class="experimental-notice">
      实验功能，如有问题请通过<button type="button" class="link-button" @click="openFeedback">issue</button>提交反馈
    </div>

    <div class="toolbar">
      <button type="button" class="tool-button primary" @click="openEditor()">添加规则</button>
      <button type="button" class="tool-button" @click="chooseImport">导入</button>
      <button type="button" class="tool-button" :disabled="statuses.length === 0" @click="exportRules">导出</button>
      <span class="rule-count">{{ statuses.length }} 条规则</span>
    </div>

    <div v-if="loaded && statuses.length === 0" class="empty-state">
      <p class="empty-title">还没有自定义规则</p>
      <p>点击“添加规则”选择要提示的状态，或导入别人分享的配置包。</p>
    </div>

    <div v-else class="rule-list">
      <div
        v-for="status in statuses"
        :key="status.rule.id"
        class="rule-row"
        :class="{ running: status.isActive, muted: !status.rule.enabled }"
      >
        <button type="button" class="rule-main" title="点击编辑" @click="openEditor(status.rule)">
          <span class="buff-icon-wrap">
            <img
              class="buff-icon"
              :src="getBuffIconUrl(status.rule.conditionId)"
              alt=""
              @error="hideBrokenIcon"
            >
          </span>
          <span class="rule-body">
            <span class="rule-line">
              <span class="rule-name">
                {{ status.rule.name }}<span class="buff-id">({{ status.rule.conditionId }})</span>
              </span>
              <span
                class="rule-state"
                :class="{ active: status.isActive, due: isDue(status) }"
                :title="stateTitle(status)"
              >
                {{ stateText(status) }}
              </span>
            </span>
            <span class="rule-meta">
              <span class="target-tag" :class="status.rule.target">{{ targetText(status.rule) }}</span>
              <span class="meta-text">{{ triggerText(status.rule) }}</span>
              <span class="meta-text sound" :class="{ missing: status.soundMissing }">
                {{ status.soundMissing ? '提示音文件丢失，将使用默认提示音' : soundText(status.rule) }}
              </span>
            </span>
            <span class="rule-bar">
              <span
                class="rule-bar-fill"
                :class="{ due: isDue(status) }"
                :style="{ width: `${progress(status)}%` }"
              />
            </span>
          </span>
        </button>
        <van-switch
          class="rule-switch"
          :model-value="status.rule.enabled"
          size="16px"
          title="提示音开关"
          @update:model-value="toggleEnabled(status, $event)"
        />
      </div>
    </div>

    <!-- 规则编辑 -->
    <van-popup
      v-model:show="editorVisible"
      position="center"
      round
      teleport="body"
      :style="{ width: '430px', maxWidth: '94vw' }"
      @closed="resetDeleteConfirmation"
    >
      <div class="buff-dialog">
        <div class="dialog-header">
          <h3>{{ draft.id ? '编辑规则' : '添加规则' }}</h3>
        </div>

        <div class="dialog-content">
          <!-- 状态选择 -->
          <div class="field">
            <div class="field-label">状态</div>
            <div v-if="draftBuff && !pickingBuff" class="picked-buff">
              <img class="buff-icon" :src="getBuffIconUrl(draftBuff.id)" alt="" @error="hideBrokenIcon">
              <div class="picked-text">
                <div class="picked-name">
                  {{ buffName(draftBuff) }}<span class="buff-id">({{ draftBuff.id }})</span>
                </div>
                <div v-if="draftBuff.description || draftBuff.engName" class="picked-desc">
                  {{ draftBuff.description || draftBuff.engName }}
                </div>
              </div>
              <button type="button" class="tool-button" @click="pickingBuff = true">更换</button>
            </div>
            <div v-else class="buff-picker">
              <input
                v-model="search"
                class="text-input"
                type="search"
                placeholder="搜索名称、英文名或 ID"
                spellcheck="false"
              >
              <div class="picker-list">
                <button
                  v-for="entry in shownResults"
                  :key="entry.id"
                  type="button"
                  class="picker-item"
                  :class="{ selected: entry.id === draft.conditionId }"
                  @click="pickBuff(entry)"
                >
                  <img class="buff-icon small" :src="getBuffIconUrl(entry.id)" alt="" loading="lazy" @error="hideBrokenIcon">
                  <span class="picker-text">
                    <span class="picker-name">
                      {{ buffName(entry) }}<span class="buff-id">({{ entry.id }})</span>
                      <span v-if="entry.name && entry.engName" class="picker-eng">{{ entry.engName }}</span>
                    </span>
                    <span v-if="entry.description" class="picker-desc">{{ entry.description }}</span>
                  </span>
                </button>
                <div v-if="catalog.length === 0" class="picker-note">状态列表加载中…</div>
                <div v-else-if="searchResults.length === 0" class="picker-note">没有匹配的状态</div>
                <div v-else-if="searchResults.length > shownResults.length" class="picker-note">
                  还有 {{ searchResults.length - shownResults.length }} 个结果，请输入更多关键字
                </div>
              </div>
              <button v-if="draftBuff" type="button" class="link-button" @click="pickingBuff = false">保持当前选择</button>
            </div>
          </div>

          <!-- 对象 -->
          <div class="field">
            <div class="field-label">提示对象</div>
            <div class="segmented">
              <button type="button" :class="{ active: draft.target === 'self' }" @click="draft.target = 'self'">自己</button>
              <button type="button" :class="{ active: draft.target === 'boss' }" @click="draft.target = 'boss'">Boss</button>
            </div>
            <template v-if="draft.target === 'boss'">
              <input
                v-model="draft.targetName"
                class="text-input"
                type="text"
                maxlength="40"
                placeholder="Boss 名称关键字（留空 = 任意怪物）"
                spellcheck="false"
              >
              <p class="field-hint">“Boss”指怪物（不含玩家、宠物和召唤物）。填写名称关键字后，只有名称包含它的怪物才会提示。</p>
            </template>
          </div>

          <!-- 提示方式 -->
          <div class="field">
            <div class="field-label">提示方式</div>
            <div class="segmented">
              <button type="button" :class="{ active: draft.trigger === 'countdown' }" @click="draft.trigger = 'countdown'">倒计时</button>
              <button type="button" :class="{ active: draft.trigger === 'toggle' }" @click="draft.trigger = 'toggle'">切换</button>
              <button type="button" :class="{ active: draft.trigger === 'stack' }" @click="draft.trigger = 'stack'">层数</button>
            </div>
            <template v-if="draft.trigger === 'countdown'">
              <label class="inline-row">
                剩余
                <input
                  v-model.number="draft.thresholdSec"
                  class="text-input number"
                  type="number"
                  min="1"
                  :max="MAX_THRESHOLD_SEC"
                  step="1"
                >
                秒时提示
              </label>
              <p class="field-hint">需要状态带有持续时间；没有时长的开关类状态请用“切换”。</p>
            </template>
            <template v-else-if="draft.trigger === 'stack'">
              <label class="inline-row">
                达到
                <input
                  v-model.number="draft.stackThreshold"
                  class="text-input number"
                  type="number"
                  min="1"
                  :max="MAX_STACK_THRESHOLD"
                  step="1"
                >
                层时提示
              </label>
              <p class="field-hint">适合“湛蓝内伤”这类叠层的状态。层数降到这以下或状态消失后，再次达到时会重新提示。</p>
            </template>
            <template v-else>
              <div class="inline-row">
                <label class="check"><input v-model="draft.notifyOnGain" type="checkbox"> 获得时</label>
                <label class="check"><input v-model="draft.notifyOnLose" type="checkbox"> 消失时</label>
              </div>
              <p class="field-hint">适合“魔法盾”这类开启 / 关闭的状态。</p>
            </template>
          </div>

          <!-- 提示音 -->
          <div class="field">
            <div class="field-label">提示音</div>
            <div class="segmented">
              <button type="button" :class="{ active: draft.soundKind === 'default' }" @click="selectSoundKind('default')">默认</button>
              <button
                type="button"
                :class="{ active: draft.soundKind === 'builtin' }"
                :disabled="builtinSounds.length === 0"
                @click="selectSoundKind('builtin')"
              >
                内置
              </button>
              <button type="button" :class="{ active: draft.soundKind === 'custom' }" @click="selectSoundKind('custom')">自定义</button>
            </div>
            <div class="inline-row sound-row">
              <select v-if="draft.soundKind === 'builtin'" v-model="draft.builtinFile" class="text-input sound-choice">
                <option v-for="sound in builtinSounds" :key="sound.file" :value="sound.file">{{ sound.name }}</option>
              </select>
              <template v-else-if="draft.soundKind === 'custom'">
                <span class="sound-choice sound-file" :title="draft.customName">{{ draft.customName }}</span>
                <button type="button" class="tool-button" @click="chooseCustomSound">更换文件</button>
              </template>
              <span v-else class="sound-choice sound-file">默认提示音</span>
              <button type="button" class="tool-button" @click="previewSound">试听</button>
            </div>
            <p class="field-hint">自定义提示音仅支持 WAV 文件（最大 8 MB），导出配置包时会一并打包。</p>
          </div>
        </div>

        <div class="dialog-footer">
          <button v-if="draft.id" type="button" class="tool-button danger" @click="deleteDraft">
            {{ confirmingDelete ? '再点一次确认删除' : '删除' }}
          </button>
          <span class="footer-problem">{{ draftProblem }}</span>
          <button type="button" class="tool-button" @click="closeEditor">取消</button>
          <button type="button" class="tool-button primary" :disabled="!!draftProblem || saving" @click="saveDraft">保存</button>
        </div>
      </div>
    </van-popup>

    <!-- 导入确认 -->
    <van-popup
      :show="importPreview !== null"
      position="center"
      round
      teleport="body"
      :style="{ width: '380px', maxWidth: '94vw' }"
      @click-overlay="importPreview = null"
    >
      <div v-if="importPreview" class="buff-dialog">
        <div class="dialog-header">
          <h3>导入配置包</h3>
        </div>
        <div class="dialog-content">
          <p class="import-file">{{ importPreview.fileName }}</p>
          <p class="import-summary">
            包含 {{ importPreview.ruleCount }} 条规则、{{ importPreview.soundCount }} 个自定义提示音<template v-if="importPreview.skipped > 0">（另有 {{ importPreview.skipped }} 条无效规则已跳过）</template>。
          </p>
          <p v-if="statuses.length > 0" class="field-hint">
            合并：保留现有规则，状态、对象和提示时机都相同的规则会被配置包里的覆盖。<br>
            替换：删除现有的 {{ statuses.length }} 条规则，只保留配置包里的规则。
          </p>
        </div>
        <div class="dialog-footer">
          <span class="footer-problem" />
          <button type="button" class="tool-button" :disabled="importing" @click="importPreview = null">取消</button>
          <button
            v-if="statuses.length > 0"
            type="button"
            class="tool-button danger"
            :disabled="importing"
            @click="applyImport(true)"
          >
            替换现有规则
          </button>
          <button type="button" class="tool-button primary" :disabled="importing" @click="applyImport(false)">
            {{ statuses.length > 0 ? '合并' : '导入' }}
          </button>
        </div>
      </div>
    </van-popup>
  </div>
</template>

<style scoped lang="scss">
.custom-buffs {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-height: 100%;
  padding: 0 10px;
}

.experimental-notice {
  margin-top: 4px;
  padding: 5px 8px;
  border: 1px solid rgba(255, 193, 7, 0.35);
  border-radius: 4px;
  color: #ffd54f;
  background: rgba(255, 193, 7, 0.08);
  font-size: 11px;
  line-height: 1.5;

  .link-button {
    margin: 0 2px;
    text-decoration: underline;
  }
}

.toolbar {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 2px 0 4px;
}

.rule-count {
  margin-left: auto;
  color: #777;
  font-size: 11px;
}

.tool-button {
  flex-shrink: 0;
  height: 24px;
  padding: 0 10px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  border-radius: 4px;
  color: #ddd;
  background: rgba(255, 255, 255, 0.06);
  font-family: inherit;
  font-size: 11px;
  cursor: pointer;

  &:hover:not(:disabled) {
    background: rgba(255, 255, 255, 0.12);
  }

  &:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }

  &.primary {
    border-color: #42a5f5;
    color: #fff;
    background: rgba(66, 165, 245, 0.35);

    &:hover:not(:disabled) {
      background: rgba(66, 165, 245, 0.5);
    }
  }

  &.danger {
    border-color: rgba(238, 10, 36, 0.6);
    color: #ff8a8a;
  }
}

.link-button {
  align-self: flex-start;
  padding: 0;
  border: 0;
  color: #42a5f5;
  background: transparent;
  font-family: inherit;
  font-size: 11px;
  cursor: pointer;
}

.empty-state {
  padding: 36px 16px;
  color: #888;
  font-size: 11px;
  line-height: 1.6;
  text-align: center;

  p {
    margin: 0;
  }

  .empty-title {
    margin-bottom: 4px;
    color: #bbb;
    font-size: 12px;
  }
}

.rule-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.rule-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 2px;
  border-radius: 6px;

  &.running {
    background: rgba(66, 165, 245, 0.08);
  }

  &.muted .rule-main {
    opacity: 0.6;
  }
}

.rule-main {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0;
  border: 0;
  color: inherit;
  background: transparent;
  font-family: inherit;
  text-align: left;
  cursor: pointer;
}

.buff-icon-wrap {
  width: 28px;
  height: 28px;
  flex-shrink: 0;
}

.buff-icon {
  width: 28px;
  height: 28px;
  flex-shrink: 0;
  border-radius: 4px;
  object-fit: cover;
  image-rendering: pixelated;

  &.small {
    width: 22px;
    height: 22px;
  }
}

.rule-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.rule-line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.rule-name {
  overflow: hidden;
  color: #ddd;
  font-size: 11px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.buff-id {
  color: #888;
  font-weight: 400;
}

.rule-state {
  flex-shrink: 0;
  color: #555;
  font-family: 'Courier New', monospace;
  font-size: 12px;
  font-weight: 700;

  &.active {
    color: #42a5f5;
  }

  &.due {
    color: #ee0a24;
  }
}

.rule-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: #999;
  font-size: 10px;
  white-space: nowrap;
}

.target-tag {
  flex-shrink: 0;
  max-width: 45%;
  overflow: hidden;
  padding: 0 5px;
  border-radius: 3px;
  color: #9ccc65;
  background: rgba(156, 204, 101, 0.14);
  line-height: 15px;
  text-overflow: ellipsis;

  &.boss {
    color: #ffb74d;
    background: rgba(255, 183, 77, 0.14);
  }
}

.meta-text {
  flex-shrink: 0;

  &.sound {
    flex-shrink: 1;
    min-width: 0;
    overflow: hidden;
    color: #777;
    text-overflow: ellipsis;

    &.missing {
      color: #ff976a;
    }
  }
}

.rule-bar {
  height: 3px;
  overflow: hidden;
  border-radius: 2px;
  background: rgba(255, 255, 255, 0.08);
}

.rule-bar-fill {
  display: block;
  height: 100%;
  border-radius: 2px;
  background: #42a5f5;
  transition: width 0.3s linear;

  &.due {
    background: #ee0a24;
  }
}

.rule-switch {
  flex-shrink: 0;
  transform: scale(0.85);
  transform-origin: center right;
}

.buff-dialog {
  display: flex;
  flex-direction: column;
  max-height: 88vh;
  background: rgba(40, 40, 40, 0.98);
}

.dialog-header {
  padding: 12px 16px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);

  h3 {
    margin: 0;
    color: #fff;
    font-size: 14px;
  }
}

.dialog-content {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 12px 16px;

  &::-webkit-scrollbar {
    width: 4px;
  }

  &::-webkit-scrollbar-thumb {
    border-radius: 2px;
    background: rgba(255, 255, 255, 0.2);
  }
}

.dialog-footer {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 10px 16px;
  border-top: 1px solid rgba(255, 255, 255, 0.1);
}

.footer-problem {
  flex: 1;
  min-width: 0;
  color: #ff976a;
  font-size: 11px;
  text-align: right;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;

  & + & {
    margin-top: 14px;
  }
}

.field-label {
  color: #fff;
  font-size: 12px;
  font-weight: 600;
}

.field-hint {
  margin: 0;
  color: #999;
  font-size: 11px;
  line-height: 1.5;
}

.text-input {
  width: 100%;
  height: 26px;
  box-sizing: border-box;
  padding: 0 8px;
  border: 1px solid rgba(255, 255, 255, 0.2);
  border-radius: 4px;
  outline: none;
  color: #fff;
  background: rgba(50, 50, 50, 0.9);
  font-family: inherit;
  font-size: 12px;

  &:focus {
    border-color: #42a5f5;
  }

  &::placeholder {
    color: #777;
  }

  &.number {
    width: 76px;
  }
}

.segmented {
  display: flex;
  align-self: flex-start;
  overflow: hidden;
  border: 1px solid rgba(255, 255, 255, 0.18);
  border-radius: 4px;

  button {
    min-width: 64px;
    height: 24px;
    padding: 0 12px;
    border: 0;
    color: #bbb;
    background: transparent;
    font-family: inherit;
    font-size: 11px;
    cursor: pointer;

    & + button {
      border-left: 1px solid rgba(255, 255, 255, 0.18);
    }

    &.active {
      color: #fff;
      background: rgba(66, 165, 245, 0.4);
    }

    &:disabled {
      opacity: 0.45;
      cursor: not-allowed;
    }
  }
}

.inline-row {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #ccc;
  font-size: 12px;
}

.check {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-right: 8px;
  cursor: pointer;
}

.sound-choice {
  flex: 1;
  min-width: 0;
}

.sound-file {
  overflow: hidden;
  color: #ccc;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picked-buff {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: 4px;
  background: rgba(255, 255, 255, 0.05);
}

.picked-text {
  flex: 1;
  min-width: 0;
}

.picked-name {
  overflow: hidden;
  color: #eee;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picked-desc {
  margin-top: 2px;
  color: #999;
  font-size: 11px;
  line-height: 1.4;
}

.buff-picker {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.picker-list {
  height: 190px;
  overflow-y: auto;
  border: 1px solid rgba(255, 255, 255, 0.12);
  border-radius: 4px;
  background: rgba(0, 0, 0, 0.2);

  &::-webkit-scrollbar {
    width: 4px;
  }

  &::-webkit-scrollbar-thumb {
    border-radius: 2px;
    background: rgba(255, 255, 255, 0.2);
  }
}

.picker-item {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px;
  border: 0;
  color: inherit;
  background: transparent;
  font-family: inherit;
  text-align: left;
  cursor: pointer;

  &:hover {
    background: rgba(255, 255, 255, 0.07);
  }

  &.selected {
    background: rgba(66, 165, 245, 0.2);
  }
}

.picker-text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.picker-name {
  overflow: hidden;
  color: #ddd;
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picker-eng {
  margin-left: 6px;
  color: #777;
}

.picker-desc {
  overflow: hidden;
  color: #888;
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picker-note {
  padding: 8px;
  color: #777;
  font-size: 11px;
  text-align: center;
}

.import-file {
  margin: 0 0 6px;
  overflow-wrap: anywhere;
  color: #fff;
  font-size: 12px;
  font-weight: 600;
}

.import-summary {
  margin: 0 0 8px;
  color: #ccc;
  font-size: 12px;
  line-height: 1.5;
}
</style>
