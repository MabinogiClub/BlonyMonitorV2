<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import * as api from '../composables/useApi'

const portraits = import.meta.glob('../assets/tower-cards/*.png', { eager: true, query: '?url', import: 'default' }) as Record<string, string>
const gradeOptions = [
  { id: 'all', label: '全部' },
  { id: 'master', label: '大师' },
  { id: 'epic', label: '史诗' },
  { id: 'rare', label: '精良' },
  { id: 'normal', label: '普通' },
]
const attrOptions = [
  { id: 'all', label: '全属性' },
  { id: 'fire', label: '火' },
  { id: 'ice', label: '冰' },
  { id: 'lightning', label: '雷' },
]

const emptyState = (): TowerState => ({
  synced: false,
  updatedAt: 0,
  currentFloor: 1,
  highestCleared: 0,
  challenges: 0,
  usedToday: -1,
  challengeLimit: 10,
  ownedSpecies: 0,
  ownedCopies: 0,
  hasTeam: false,
  team: [],
  cards: [],
})

const state = ref<TowerState>(emptyState())
const recommendation = ref<TowerRecommendation | null>(null)
const section = ref<'recommend' | 'cards'>('recommend')
const manualFloor = ref<number | null>(null)
const gradeFilter = ref('all')
const attrFilter = ref('all')
const query = ref('')

const floor = computed(() => manualFloor.value ?? (state.value.currentFloor || 1))
const remainingChallenges = computed(() => {
  if (state.value.usedToday < 0) return null
  const limit = state.value.challengeLimit || 10
  return Math.max(0, limit - state.value.usedToday)
})
const ownedCards = computed(() => state.value.cards.filter(card => card.owned))
const visibleCards = computed(() => {
  const terms = query.value.trim().toLowerCase()
  return ownedCards.value
    .filter(card => gradeFilter.value === 'all' || card.grade === gradeFilter.value)
    .filter(card => attrFilter.value === 'all' || card.attr === attrFilter.value)
    .filter(card => !terms || `${card.name} ${card.group} ${card.jobLabel} ${card.slotLabel}`.toLowerCase().includes(terms))
    .slice()
    .sort((a, b) => gradeRank(a.grade) - gradeRank(b.grade) || b.bonus - a.bonus || a.id - b.id)
})

function gradeRank(grade: string): number {
  return { master: 0, epic: 1, rare: 2, normal: 3 }[grade] ?? 4
}

function portrait(id: number): string {
  return portraits[`../assets/tower-cards/${id}.png`] || ''
}

function pct(value: number): string {
  const abs = Math.abs(value)
  return `${value < 0 ? '-' : ''}${Math.trunc(abs / 100)}.${String(abs % 100).padStart(2, '0')}`
}

function shields(count: number): string {
  const filled = Math.max(0, Math.min(3, count))
  return `${'●'.repeat(filled)}${'○'.repeat(3 - filled)}`
}

function shiftFloor(delta: number) {
  manualFloor.value = Math.min(100, Math.max(1, floor.value + delta))
}

function setFloor(event: Event) {
  const value = Number((event.target as HTMLInputElement).value)
  manualFloor.value = Math.min(100, Math.max(1, Number.isFinite(value) ? value : 1))
}

async function loadState() {
  try {
    state.value = await api.getTowerState()
  } catch (error) {
    console.error('加载爱琳之塔失败:', error)
  }
}

async function loadRecommendation() {
  if (!state.value.synced) {
    recommendation.value = null
    return
  }
  try {
    recommendation.value = await api.getTowerRecommendation(floor.value)
  } catch (error) {
    console.error('计算卡牌推荐失败:', error)
  }
}

watch(floor, () => {
  void loadRecommendation()
})
watch(() => state.value.updatedAt, () => {
  void loadRecommendation()
})

onMounted(() => {
  void loadState()
  api.onEvent('tower-updated', loadState)
})
onUnmounted(() => {
  api.offEvent('tower-updated', loadState)
})
</script>

<template>
  <div class="tower-view">
    <div class="tower-tabs" role="tablist" aria-label="爱琳之塔">
      <button type="button" class="tower-tab" :class="{ active: section === 'recommend' }" @click="section = 'recommend'">卡牌推荐</button>
      <button type="button" class="tower-tab" :class="{ active: section === 'cards' }" @click="section = 'cards'">我的卡牌</button>
    </div>

    <div v-if="!state.synced" class="tower-empty">
      登录游戏并打开爱琳之塔后，这里会记录你的卡牌、体力和当前层数。
    </div>

    <div v-else-if="section === 'recommend'" class="tower-scroll">
      <div class="tower-summary">
        <div>
          <strong>第 {{ floor }} 层</strong>
          <span v-if="remainingChallenges !== null" class="remaining">剩余挑战 {{ remainingChallenges }}/{{ state.challengeLimit || 10 }}</span>
          <span>已通过 {{ state.highestCleared }} 层 · {{ state.ownedSpecies }} 种 · {{ state.ownedCopies }} 张</span>
        </div>
        <div class="floor-stepper">
          <button type="button" @click="shiftFloor(-1)">-</button>
          <input :value="floor" type="number" min="1" max="100" @change="setFloor">
          <button type="button" @click="shiftFloor(1)">+</button>
        </div>
      </div>

      <div v-if="recommendation" class="floor-facts">
        <span v-if="recommendation.boss">Boss</span>
        <span>基础 {{ pct(recommendation.baseRate) }}%</span>
        <span>{{ recommendation.resistLabel }}抗性 -{{ pct(recommendation.penalty) }}%</span>
        <span v-if="recommendation.weak">{{ recommendation.weakLabel }}弱点 +{{ pct(recommendation.weakBonus) }}%</span>
        <span v-else>无弱点</span>
        <span>战斗 {{ recommendation.baseTimeSeconds }} 秒</span>
        <span>通关 +{{ recommendation.bufPoint }}pt</span>
      </div>
      <p class="tower-note">推荐按你现在的体力计算。同一种卡共用体力，用过之后胜率会下降。连续失败才出现的爱琳庇护没有算进去。</p>

      <section v-if="recommendation?.current" class="team-block">
        <h3>当前远征队 · {{ pct(recommendation.current.winRate) }}%</h3>
        <div class="team-row">
          <div v-for="card in recommendation.current.cards" :key="`current-${card.slot}`" class="team-card" :class="card.grade">
            <img :src="portrait(card.id)" :alt="card.name">
            <strong>{{ card.slotLabel }} · {{ card.name }}</strong>
            <span>{{ card.gradeLabel }} · {{ card.attrLabel }}</span>
            <span>{{ card.jobLabel }} · {{ card.group }}</span>
            <span>体力 {{ shields(card.shields) }} · 缩短 {{ card.timeReduceSeconds }} 秒</span>
          </div>
        </div>
      </section>

      <article v-for="(team, index) in recommendation?.teams || []" :key="index" class="team-block">
        <h3>{{ index === 0 ? '胜率最高' : `备选 ${index + 1}` }} · {{ pct(team.winRate) }}% · 缩短 {{ team.timeReduceSeconds }} 秒</h3>
        <div class="team-row">
          <div v-for="card in team.cards" :key="`${index}-${card.slot}`" class="team-card" :class="card.grade">
            <img :src="portrait(card.id)" :alt="card.name">
            <strong>{{ card.slotLabel }} · {{ card.name }}</strong>
            <span>{{ card.gradeLabel }} · {{ card.attrLabel }}</span>
            <span>{{ card.jobLabel }} · {{ card.group }}</span>
            <span>体力 {{ shields(card.shields) }}<template v-if="card.shields < 3"> · {{ pct(card.effective) }}%</template> · 缩短 {{ card.timeReduceSeconds }} 秒</span>
          </div>
        </div>
        <ul class="breakdown">
          <li>基础 {{ pct(team.base) }}%</li>
          <li>卡牌 {{ pct(team.cardsBonus) }}%</li>
          <li v-if="team.group">队伍协同 +{{ pct(team.group) }}%</li>
          <li v-if="team.job">职业协同 +{{ pct(team.job) }}%</li>
          <li v-if="team.weak">弱点 +{{ pct(team.weak) }}%</li>
          <li v-if="team.resist">抗性 -{{ pct(team.resist) }}%</li>
          <li v-if="team.position">布置 +{{ pct(team.position) }}%</li>
          <li v-if="team.positionFull">完整布置 +{{ pct(team.positionFull) }}%</li>
        </ul>
      </article>
      <div v-if="recommendation && recommendation.teams.length === 0" class="tower-empty">持有的卡牌不足 3 张，还排不出远征队。</div>
    </div>

    <div v-else class="tower-scroll">
      <div class="card-filters">
        <button v-for="item in gradeOptions" :key="item.id" type="button" :class="{ active: gradeFilter === item.id }" @click="gradeFilter = item.id">{{ item.label }}</button>
        <button v-for="item in attrOptions" :key="item.id" type="button" :class="{ active: attrFilter === item.id }" @click="attrFilter = item.id">{{ item.label }}</button>
        <input v-model="query" type="search" placeholder="搜索名称、职业、群组">
      </div>
      <div class="card-count">{{ visibleCards.length }} / {{ ownedCards.length }} 张</div>
      <div v-if="visibleCards.length === 0" class="tower-empty">没有符合条件的卡牌。</div>
      <div v-else class="card-grid">
        <article v-for="card in visibleCards" :key="card.id" class="card-tile" :class="card.grade">
          <div class="card-portrait">
            <img :src="portrait(card.id)" :alt="card.name">
            <b>x{{ card.count }}</b>
          </div>
          <strong>{{ card.name }}</strong>
          <div class="card-tags">
            <em :class="card.grade">{{ card.gradeLabel }}</em>
            <em :class="card.attr">{{ card.attrLabel }}</em>
            <em>{{ card.slotLabel }}</em>
          </div>
          <p>{{ card.jobLabel }} · {{ card.group }}</p>
          <p>体力 {{ shields(card.shields) }}<template v-if="card.shields < 3"> · {{ pct(card.effective) }}%</template></p>
          <p>缩短 {{ card.timeReduceSeconds }} 秒 · +{{ card.bonus }}%</p>
        </article>
      </div>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.tower-view {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  color: #ddd;
}

.tower-tabs {
  height: 34px;
  display: flex;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
}

.tower-tab {
  flex: 1;
  border: 0;
  color: #888;
  background: transparent;
  font-family: inherit;
  font-size: 12px;
  cursor: pointer;

  &.active {
    color: #fff;
    box-shadow: inset 0 -2px 0 #42a5f5;
  }
}

.tower-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 8px;
}

.tower-empty {
  margin: 16px 8px;
  color: #9a9a9a;
  font-size: 12px;
  line-height: 1.6;
}

.tower-summary,
.floor-facts,
.card-filters,
.card-title,
.card-tags {
  display: flex;
  align-items: center;
  gap: 8px;
}

.tower-summary {
  justify-content: space-between;

  strong {
    display: block;
    color: #fff;
    font-size: 14px;
  }

  span {
    display: block;
    color: #9a9a9a;
    font-size: 11px;
  }

  .remaining {
    color: #ffe082;
  }
}

.floor-stepper {
  display: flex;
  align-items: center;
  gap: 4px;

  button,
  input {
    height: 24px;
    border: 1px solid rgba(255, 255, 255, 0.14);
    border-radius: 4px;
    color: #eee;
    background: rgba(255, 255, 255, 0.04);
    font-family: inherit;
  }

  button {
    width: 24px;
    cursor: pointer;
  }

  input {
    width: 52px;
    text-align: center;
  }
}

.floor-facts,
.tower-note,
.card-count {
  margin: 8px 0;
  color: #aaa;
  font-size: 11px;
  line-height: 1.5;
}

.floor-facts {
  flex-wrap: wrap;
}

.team-block {
  margin-bottom: 12px;
  padding: 8px;
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 6px;
  background: rgba(255, 255, 255, 0.03);

  h3 {
    margin: 0 0 8px;
    color: #fff;
    font-size: 12px;
    font-weight: 600;
  }
}

.team-row {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}

.team-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  min-width: 0;
  text-align: center;
}

.team-card img {
  width: 72px;
  height: 92px;
  object-fit: cover;
  border-radius: 4px;
  background: #111;
}

.team-card strong {
  color: #fff;
  font-size: 12px;
}

.team-card span {
  color: #bdbdbd;
  font-size: 11px;
}

.card-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(116px, 1fr));
  gap: 8px;
}

.card-tile {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 3px;
  min-width: 0;
  padding: 6px;
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 6px;
  text-align: center;

  &.master { border-color: rgba(255, 237, 119, 0.55); }
  &.epic { border-color: rgba(227, 195, 255, 0.55); }
  &.rare { border-color: rgba(24, 255, 0, 0.35); }

  strong {
    color: #fff;
    font-size: 12px;
  }

  p {
    margin: 0;
    color: #bdbdbd;
    font-size: 10px;
  }
}

.card-portrait {
  position: relative;
  width: 100%;

  img {
    display: block;
    width: 100%;
    aspect-ratio: 142 / 180;
    object-fit: cover;
    border-radius: 4px;
    background: #111;
  }

  b {
    position: absolute;
    right: 4px;
    bottom: 4px;
    color: #fff;
    font-size: 11px;
    text-shadow: 0 1px 2px #000;
  }
}

.breakdown {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 10px;
  margin: 8px 0 0;
  padding: 0;
  list-style: none;
  color: #9ccc65;
  font-size: 11px;
}

.card-filters {
  flex-wrap: wrap;

  button,
  input {
    height: 24px;
    border: 1px solid rgba(255, 255, 255, 0.12);
    border-radius: 4px;
    color: #ccc;
    background: transparent;
    font-family: inherit;
    font-size: 11px;
  }

  button {
    padding: 0 8px;
    cursor: pointer;

    &.active {
      color: #fff;
      background: rgba(66, 165, 245, 0.2);
    }
  }

  input {
    flex: 1;
    min-width: 120px;
    padding: 0 8px;
  }
}

.team-card.master strong { color: #ffed77; }
.team-card.epic strong { color: #e3c3ff; }
.team-card.rare strong { color: #b2ff59; }

.card-tags {
  flex-wrap: wrap;
  justify-content: center;
  gap: 3px;
}

.card-tags em {
  padding: 0 4px;
  border-radius: 3px;
  color: #ddd;
  background: rgba(255, 255, 255, 0.08);
  font-style: normal;
  font-size: 10px;

  &.master { color: #ffed77; }
  &.epic { color: #e3c3ff; }
  &.rare { color: #7dff78; }
  &.fire { color: #ff8a65; }
  &.ice { color: #81d4fa; }
  &.lightning { color: #fff176; }
}
</style>
