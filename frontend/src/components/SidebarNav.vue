<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import SvgIcon from '@jamescoyle/vue-icon'
import {
  mdiAccountGroupOutline,
  mdiBellRingOutline,
  mdiBagPersonalOutline,
  mdiCastle,
  mdiCogOutline,
  mdiHome,
  mdiSproutOutline,
  mdiSwordCross,
  mdiTruckCargoContainer,
  mdiTshirtCrew,
} from '@mdi/js'
import { useAppStore } from '../stores/app'

const appStore = useAppStore()
// Pages with secondary tabs: the page's tabs, the first being its default.
const pageTabs: Record<string, string[]> = {
  dps: ['bySkill', 'taken', 'history', 'timeline'],
  buff: ['buffTimer', 'buffCustom'],
  trade: ['tradeFerry', 'tradeBarter', 'tradeSmuggler'],
}
// The tab each of those pages was last on, so returning to a page restores it.
const lastTabs = ref<Record<string, string>>({})

function pageOfTab(tab: string) {
  return Object.keys(pageTabs).find(page => pageTabs[page].includes(tab)) ?? tab
}

const navigation = [
  { name: 'home', title: '首页', icon: mdiHome },
  { name: 'dps', title: 'DPS统计', icon: mdiSwordCross },
  { name: 'entities', title: '角色列表', icon: mdiAccountGroupOutline },
  { name: 'buff', title: 'Buff通知', icon: mdiBellRingOutline },
  { name: 'farm', title: '塔汀农场', icon: mdiSproutOutline },
  { name: 'trade', title: '贸易助手', icon: mdiTruckCargoContainer },
  { name: 'equipment', title: '装备耐久', icon: mdiTshirtCrew },
  { name: 'inventory', title: '背包管理', icon: mdiBagPersonalOutline },
  { name: 'tower', title: '爱琳之塔', icon: mdiCastle },
]

const activePage = computed(() => pageOfTab(appStore.activeTab))

watch(() => appStore.activeTab, (tab) => {
  const page = pageOfTab(tab)
  if (page in pageTabs) lastTabs.value[page] = tab
}, { immediate: true })

function selectPage(name: string) {
  appStore.setActiveTab(name in pageTabs ? lastTabs.value[name] ?? pageTabs[name][0] : name)
}
</script>

<template>
  <nav class="sidebar-nav" aria-label="主导航">
    <button
      v-for="item in navigation"
      :key="item.name"
      type="button"
      class="nav-item"
      :class="{ active: activePage === item.name }"
      :aria-current="activePage === item.name ? 'page' : undefined"
      :title="item.title"
      @click="selectPage(item.name)"
    >
      <svg-icon type="mdi" :path="item.icon" :size="19" class="nav-icon" />
      <span class="nav-label">{{ item.title }}</span>
    </button>

    <button
      type="button"
      class="nav-item settings-item"
      :class="{ active: appStore.advancedSettingsVisible }"
      :aria-expanded="appStore.advancedSettingsVisible"
      title="高级设置"
      @click="appStore.requestAdvancedSettings('general')"
    >
      <svg-icon type="mdi" :path="mdiCogOutline" :size="19" class="nav-icon" />
      <span class="nav-label">设置</span>
    </button>
  </nav>
</template>

<style lang="scss" scoped>
.sidebar-nav {
  width: 104px;
  min-width: 104px;
  height: 100%;
  padding: 6px;
  display: flex;
  flex-direction: column;
  gap: 3px;
  overflow-y: auto;
  background: rgba(25, 25, 25, 0.94);
  border-right: 1px solid rgba(255, 255, 255, 0.1);
}

.nav-item {
  width: 100%;
  min-height: 48px;
  padding: 6px 5px;
  border: 0;
  border-radius: 4px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  color: #969696;
  background: transparent;
  cursor: pointer;
  font-family: inherit;
  transition: color 0.15s ease, background-color 0.15s ease;

  &:hover {
    color: #ddd;
    background: rgba(255, 255, 255, 0.06);
  }

  &.active {
    color: #fff;
    background: rgba(66, 165, 245, 0.18);
    box-shadow: inset 3px 0 0 #42a5f5;
  }
}

.nav-icon {
  flex-shrink: 0;
}

.settings-item {
  margin-top: auto;
  border-top: 1px solid rgba(255, 255, 255, 0.08);
}

.nav-label {
  width: 100%;
  overflow: hidden;
  color: inherit;
  font-size: 11px;
  line-height: 1.2;
  text-align: center;
  white-space: nowrap;
}

.sidebar-nav::-webkit-scrollbar {
  width: 3px;
}

.sidebar-nav::-webkit-scrollbar-thumb {
  background: rgba(255, 255, 255, 0.16);
}
</style>
