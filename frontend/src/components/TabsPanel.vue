<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useAppStore } from '../stores/app'
import * as api from '../composables/useApi'
import HomeView from '../views/HomeView.vue'
import DamageView from '../views/DamageView.vue'
import TakenView from '../views/TakenView.vue'
import HistoryView from '../views/HistoryView.vue'
import TimelineView from '../views/TimelineView.vue'
import EntitiesView from '../views/EntitiesView.vue'
import BuffTimerView from '../views/BuffTimerView.vue'
import BuffCustomView from '../views/BuffCustomView.vue'
import FarmView from '../views/FarmView.vue'
import EquipmentView from '../views/EquipmentView.vue'
import InventoryView from '../views/InventoryView.vue'
import TowerView from '../views/TowerView.vue'
import TradeView from '../views/TradeView.vue'

const appStore = useAppStore()
const dpsTabs = [
  { name: 'bySkill', title: '造成伤害' },
  { name: 'taken', title: '受到伤害' },
  { name: 'history', title: '历史记录' },
  { name: 'timeline', title: '玩家时间轴' },
]
const buffTabs = [
  { name: 'buffTimer', title: '默认配置' },
  { name: 'buffCustom', title: '自定义配置' },
]
const tradeTabs = [
  { name: 'tradeFerry', title: '商船时间表' },
  { name: 'tradeBarter', title: '以物换物' },
  { name: 'tradeSmuggler', title: '走私商人' },
]
const secondaryTabGroups = [
  { label: 'DPS统计', tabs: dpsTabs },
  { label: 'Buff通知', tabs: buffTabs },
  { label: '贸易助手', tabs: tradeTabs },
]
const isTradePage = computed(() => tradeTabs.some(tab => tab.name === appStore.activeTab))
const secondaryTabGroup = computed(() =>
  secondaryTabGroups.find(group => group.tabs.some(tab => tab.name === appStore.activeTab)))
const isDpsPage = computed(() => dpsTabs.some(tab => tab.name === appStore.activeTab))

const damageFallback = ref(false)
function onDamageFallback() {
  damageFallback.value = true
}

onMounted(async () => {
  api.onEvent('damage-fallback', onDamageFallback)
  try {
    damageFallback.value = damageFallback.value || await api.isDamageFallbackActive()
  } catch (e) {
    console.error('Failed to get damage fallback state:', e)
  }
})

onUnmounted(() => {
  api.offEvent('damage-fallback', onDamageFallback)
})
</script>

<template>
  <div class="data-panel">
    <div v-if="secondaryTabGroup" class="secondary-tabs" role="tablist" :aria-label="secondaryTabGroup.label">
      <button
        v-for="tab in secondaryTabGroup.tabs"
        :key="tab.name"
        type="button"
        role="tab"
        class="secondary-tab"
        :class="{ active: appStore.activeTab === tab.name }"
        :aria-selected="appStore.activeTab === tab.name"
        @click="appStore.setActiveTab(tab.name)"
      >
        {{ tab.title }}
      </button>
    </div>

    <div v-if="isDpsPage && damageFallback" class="damage-fallback-notice" role="status">
      当前客户端的伤害数据无法解密，普通技能伤害暂按掉血量推算，可能偏低
    </div>

    <div
      class="tab-content-wrapper"
      :class="{
        'history-tab-content': appStore.activeTab === 'history',
        'inventory-tab-content': appStore.activeTab === 'inventory',
        'tower-tab-content': appStore.activeTab === 'tower',
      }"
    >
      <HomeView v-if="appStore.activeTab === 'home'" />
      <DamageView v-else-if="appStore.activeTab === 'bySkill'" />
      <TakenView v-else-if="appStore.activeTab === 'taken'" />
      <HistoryView v-else-if="appStore.activeTab === 'history'" />
      <TimelineView v-else-if="appStore.activeTab === 'timeline'" />
      <EntitiesView v-else-if="appStore.activeTab === 'entities'" />
      <BuffTimerView v-else-if="appStore.activeTab === 'buffTimer'" />
      <BuffCustomView v-else-if="appStore.activeTab === 'buffCustom'" />
      <FarmView v-else-if="appStore.activeTab === 'farm'" />
      <TradeView v-else-if="isTradePage" :section="appStore.activeTab" />
      <EquipmentView v-else-if="appStore.activeTab === 'equipment'" />
      <InventoryView v-else-if="appStore.activeTab === 'inventory'" />
      <TowerView v-else-if="appStore.activeTab === 'tower'" />
    </div>
  </div>
</template>

<style lang="scss" scoped>
.data-panel {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
  overflow: visible;
  background: rgba(20, 20, 20, 0.8);
}

.secondary-tabs {
  overflow-x: auto;
  height: 36px;
  min-height: 36px;
  flex-shrink: 0;
  padding: 0 8px;
  display: flex;
  align-items: stretch;
  gap: 2px;
  background: rgba(30, 30, 30, 0.8);
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
}

.secondary-tab {
  flex-shrink: 0;
  min-width: 72px;
  padding: 0 10px;
  position: relative;
  border: 0;
  color: #888;
  background: transparent;
  font-family: inherit;
  font-size: 11px;
  cursor: pointer;

  &:hover {
    color: #ccc;
    background: rgba(255, 255, 255, 0.04);
  }

  &.active {
    color: #fff;
    font-weight: 500;

    &::after {
      content: '';
      position: absolute;
      right: 10px;
      bottom: 0;
      left: 10px;
      height: 2px;
      background: #42a5f5;
    }
  }
}

.damage-fallback-notice {
  flex-shrink: 0;
  margin: 6px 6px 0;
  padding: 5px 8px;
  border: 1px solid rgba(255, 193, 7, 0.35);
  border-radius: 4px;
  color: #ffd54f;
  background: rgba(255, 193, 7, 0.08);
  font-size: 11px;
  line-height: 1.5;
}

.tab-content-wrapper {
  flex: 1;
  min-height: 0;
  min-width: 0;
  overflow-y: auto;
  padding: 6px;
  background: transparent;

  &.history-tab-content {
    overflow: hidden;
    padding: 4px 6px;
  }

  &.inventory-tab-content,
  &.tower-tab-content {
    min-width: 0;
    overflow: hidden;
    box-sizing: border-box;
  }

  &:has(.home-view) {
    padding: 0;
  }

  &::-webkit-scrollbar {
    width: 4px;
  }

  &::-webkit-scrollbar-track {
    background: transparent;
  }

  &::-webkit-scrollbar-thumb {
    background: rgba(255, 255, 255, 0.2);
    border-radius: 2px;
  }
}
</style>
