<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import SvgIcon from '@jamescoyle/vue-icon'
import { mdiClipboardCheckOutline, mdiRefresh } from '@mdi/js'
import * as api from '../composables/useApi'
import { useAppStore } from '../stores/app'
import {
  ASSOCIATION_GRADE_REWARD,
  ASSOCIATION_NPCS,
  ASSOCIATION_WEEKLY_LIMIT,
  planAssociationRequests,
  type AssociationGrade,
  type AssociationNpc,
  type AssociationRequestRow,
} from '../data/associationRequest'
import { formatSelfName } from '../utils/selfName'

const appStore = useAppStore()
const counts = ref<Record<number, number>>({})
const loading = ref(false)
const gradeFilter = ref<'all' | AssociationGrade>('all')
const npcFilter = ref<'all' | AssociationNpc>('all')
const numberFormatter = new Intl.NumberFormat('zh-CN')
const selfName = computed(() => formatSelfName(appStore.selfInfo?.name || '', appStore.maskSelfName))
let inventoryLoadInFlight: Promise<void> | null = null
let inventoryRefreshQueued = false
let unmounted = false

const backpack = computed(() => new Map(Object.entries(counts.value).map(([id, amount]) => [Number(id), amount])))
const plan = computed(() => planAssociationRequests(backpack.value))
const chosenIds = computed(() => new Set(plan.value.chosen.map(row => row.id)))
const visibleRows = computed(() => plan.value.rows.filter(row => {
  if (gradeFilter.value !== 'all' && row.grade !== gradeFilter.value) return false
  if (npcFilter.value !== 'all' && row.npc !== npcFilter.value) return false
  return true
}))

function formatNumber(value: number): string {
  return numberFormatter.format(value)
}

function shortage(row: AssociationRequestRow): number {
  return Math.max(0, row.amount - row.have)
}

async function load() {
  if (inventoryLoadInFlight) {
    inventoryRefreshQueued = true
    return inventoryLoadInFlight
  }
  loading.value = true
  inventoryLoadInFlight = (async () => {
    try {
      const characterId = appStore.selfInfo?.id || ''
      const next = await api.getCharacterBackpackCounts(characterId)
      if (!unmounted && characterId === (appStore.selfInfo?.id || '')) counts.value = next
    } catch (error) {
      console.error('加载协会请求背包失败:', error)
    } finally {
      loading.value = false
      inventoryLoadInFlight = null
      if (inventoryRefreshQueued && !unmounted) {
        inventoryRefreshQueued = false
        void load()
      }
    }
  })()
  return inventoryLoadInFlight
}

watch(() => appStore.selfInfo?.id, () => {
  counts.value = {}
  void load()
})

onMounted(() => {
  void load()
  api.onEvent('inventory-updated', load)
})
onUnmounted(() => {
  unmounted = true
  api.offEvent('inventory-updated', load)
})
</script>

<template>
  <div class="association-view">
    <header class="association-heading">
      <div class="heading-title">
        <svg-icon type="mdi" :path="mdiClipboardCheckOutline" :size="18" />
        <h2>协会请求</h2>
      </div>
      <div class="heading-actions">
        <span v-if="appStore.selfInfo">当前角色：{{ selfName }}</span>
        <span v-else>等待角色信息</span>
        <button type="button" title="刷新背包数据" aria-label="刷新背包数据" :disabled="loading" @click="load">
          <svg-icon type="mdi" :path="mdiRefresh" :size="17" />
        </button>
      </div>
    </header>
    <p class="association-note">
      泰伦收采集，波拉收制作。每周 {{ ASSOCIATION_WEEKLY_LIMIT }} 次，周三 07:00 重置。
      A {{ formatNumber(ASSOCIATION_GRADE_REWARD.A.coins) }} / B {{ formatNumber(ASSOCIATION_GRADE_REWARD.B.coins) }} / C {{ formatNumber(ASSOCIATION_GRADE_REWARD.C.coins) }} 硬币。
      本赛季没有 D 级。商店买来的物品交不了，除草锄、短弓、手套、扳手要交自己做的。
    </p>

    <section class="plan-summary" aria-label="本周推荐">
      <div>
        <strong>本周 {{ plan.chosen.length }} 个</strong>
        <span>可交 {{ plan.readyCount }} · 现在 {{ formatNumber(plan.readyCoins) }} 硬币</span>
      </div>
      <span>补齐后 {{ formatNumber(plan.planCoins) }} 硬币 · {{ formatNumber(plan.planExp) }} 经验</span>
    </section>

    <ol class="chosen-list">
      <li v-for="row in plan.chosen" :key="row.id" :class="{ ready: row.ready }">
        <span class="grade" :class="row.grade">{{ row.grade }}</span>
        <span class="npc">{{ ASSOCIATION_NPCS[row.npc] }}</span>
        <strong :title="row.name">{{ row.name }}</strong>
        <span class="amount">{{ formatNumber(row.have) }}/{{ formatNumber(row.amount) }}</span>
        <span class="reward">{{ formatNumber(row.coins) }}</span>
        <span class="state">{{ row.ready ? '可交' : `还差 ${formatNumber(shortage(row))}` }}</span>
      </li>
    </ol>

    <div class="filters" role="tablist" aria-label="筛选委托">
      <button type="button" :class="{ active: npcFilter === 'all' }" @click="npcFilter = 'all'">全部</button>
      <button type="button" :class="{ active: npcFilter === 'tyrone' }" @click="npcFilter = 'tyrone'">泰伦</button>
      <button type="button" :class="{ active: npcFilter === 'folla' }" @click="npcFilter = 'folla'">波拉</button>
      <span class="filter-gap" />
      <button type="button" :class="{ active: gradeFilter === 'all' }" @click="gradeFilter = 'all'">全等级</button>
      <button v-for="grade in (['A', 'B', 'C'] as AssociationGrade[])" :key="grade" type="button" :class="{ active: gradeFilter === grade }" @click="gradeFilter = grade">{{ grade }}</button>
    </div>

    <div class="request-list">
      <article v-for="row in visibleRows" :key="row.id" class="request-row" :class="{ ready: row.ready, picked: chosenIds.has(row.id) }">
        <span class="grade" :class="row.grade">{{ row.grade }}</span>
        <div class="request-main">
          <strong :title="row.name">{{ row.name }}</strong>
          <span>{{ ASSOCIATION_NPCS[row.npc] }}<template v-if="row.crafted"> · 需制作</template><template v-if="chosenIds.has(row.id)"> · 本周</template></span>
        </div>
        <span class="amount" :class="{ enough: row.ready }">{{ formatNumber(row.have) }}/{{ formatNumber(row.amount) }}</span>
        <span class="reward">{{ formatNumber(row.coins) }}</span>
      </article>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.association-view { color: #ddd; }
.association-heading { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; margin: 2px 0 4px; }
.heading-title, .heading-actions { display: flex; align-items: center; gap: 8px; }
.heading-title { color: #ffd54f; }
h2 { margin: 0; color: #eee; font-size: 14px; font-weight: 600; }
.heading-actions { color: #999; font-size: 10px; }
.heading-actions button { display: grid; place-items: center; width: 24px; height: 24px; border: 1px solid rgba(255,255,255,.12); border-radius: 4px; color: #bbb; background: rgba(255,255,255,.04); cursor: pointer; }
.heading-actions button:disabled { opacity: .45; cursor: default; }
.association-note { margin: 0 0 8px; color: #888; font-size: 10px; line-height: 1.45; }
.plan-summary { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; margin-bottom: 6px; color: #aaa; font-size: 10px; }
.plan-summary strong { margin-right: 8px; color: #eee; font-size: 12px; }
.plan-summary div { display: flex; align-items: baseline; gap: 0; flex-wrap: wrap; }
.chosen-list { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 3px; margin: 0 0 10px; padding: 0; list-style: none; }
.chosen-list li, .request-row { display: flex; align-items: center; gap: 5px; min-width: 0; padding: 4px 6px; border: 1px solid rgba(255,255,255,.08); border-radius: 3px; background: rgba(35,35,35,.45); font-size: 10px; }
.chosen-list li.ready, .request-row.ready { border-color: rgba(129,199,132,.45); }
.request-row.picked { background: rgba(255,213,79,.06); }
.grade { flex: 0 0 16px; color: #111; font-size: 10px; font-weight: 700; line-height: 16px; text-align: center; border-radius: 2px; }
.grade.A { background: #ffd54f; }
.grade.B { background: #90caf9; }
.grade.C { background: #a5d6a7; }
.npc { flex: 0 0 24px; color: #999; }
.chosen-list strong, .request-main strong { min-width: 0; overflow: hidden; color: #eee; font-size: 11px; font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
.chosen-list strong { flex: 1; }
.amount, .reward, .state { flex-shrink: 0; font-variant-numeric: tabular-nums; }
.amount { color: #888; }
.amount.enough, .chosen-list li.ready .state { color: #81c784; }
.reward { color: #ffd54f; }
.state { width: 52px; color: #777; text-align: right; }
.filters { display: flex; align-items: center; gap: 4px; margin: 0 0 6px; }
.filters button { padding: 3px 8px; border: 1px solid rgba(255,255,255,.1); border-radius: 3px; color: #999; background: transparent; font: inherit; font-size: 10px; cursor: pointer; }
.filters button.active { color: #fff; border-color: rgba(255,213,79,.45); background: rgba(255,213,79,.12); }
.filter-gap { width: 6px; }
.request-list { display: grid; gap: 3px; }
.request-main { display: grid; flex: 1; min-width: 0; }
.request-main span { overflow: hidden; color: #777; font-size: 9px; text-overflow: ellipsis; white-space: nowrap; }
@media (max-width: 640px) { .chosen-list { grid-template-columns: 1fr; } }
</style>
