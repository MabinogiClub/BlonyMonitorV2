/**
 * 后端 API 封装
 * 统一管理与 Go 后端的通信
 * 使用 Composable 模式提供响应式 API 调用
 */

import { constants } from '../../wailsjs/go/models'
import type { SmugglerNotice } from '../utils/smuggler'

const isWailsReady = () => !!window.go?.app?.App && !!window.runtime

export async function getSmugglerNotice(): Promise<SmugglerNotice | null> {
  if (!isWailsReady()) return null
  const notice = await window.go.app.App.GetSmugglerNotice()
  if (!notice || !['forecast', 'appear', 'disappear_forecast'].includes(notice.type)) return null
  return { ...notice, type: notice.type as SmugglerNotice['type'] }
}

const eventUnsubscribers = new Map<string, Map<(...args: any[]) => void, () => void>>()

let previewFarmEnabled = false
let previewFarmReadyNotificationEnabled = true
let previewFarmSpecialNotificationEnabled = true
let previewFarmRecommendationGoal: 'keys' | 'coins' = 'keys'
let previewFarmRecommendationCaptureEnabled = false
let previewFarmMaterialQualities = { normal: true, advanced: false, highest: false }
let previewFarmNoMaterials = false

function previewFarmState(): FarmState {
  const slots: Array<Pick<FarmPlotState, 'kind' | 'label'>> = [
    { kind: 'field', label: '农田 1' },
    { kind: 'field', label: '农田 2' },
    { kind: 'field', label: '农田 3' },
    { kind: 'field', label: '农田 4' },
    { kind: 'field', label: '农田 5' },
    { kind: 'field', label: '农田 6' },
    { kind: 'redPear', label: '红梨木 1' },
    { kind: 'rubber', label: '橡胶树 1' },
    { kind: 'spider', label: '蜘蛛古木' },
    { kind: 'redPear', label: '红梨木 2' },
    { kind: 'rubber', label: '橡胶树 2' },
    { kind: 'quartz', label: '石英矿脉' },
  ]
  const samples: Record<number, Partial<FarmPlotState>> = {
    0: { planted: true, cropName: '黑莓', support: 18, quality: 'normal', progress: 34, remainingSeconds: 95, fertility: true },
    1: { planted: true, cropName: '茉莉', support: 45, quality: 'advanced', progress: 72, remainingSeconds: 106, fertility: true },
    6: { planted: true, cropName: '红梨树', support: 45, quality: 'advanced', progress: 58, remainingSeconds: 54, special: true },
    7: { planted: true, cropName: '橡胶树', support: 78, quality: 'highest', progress: 100, remainingSeconds: 0, ready: true },
    8: { planted: true, cropName: '蜘蛛古木', support: 5, quality: 'normal', progress: 21, remainingSeconds: 156 },
  }
  return {
    enabled: previewFarmEnabled,
    readyNotificationEnabled: previewFarmReadyNotificationEnabled,
    specialNotificationEnabled: previewFarmSpecialNotificationEnabled,
    fertility: 62,
    fertilityMax: 100,
    fertilityKnown: true,
    energy: 71,
    energyMax: 100,
    energyKnown: true,
    synced: true,
    updatedAt: Date.now(),
    accountId: 'character:preview',
    coinsSpent: 16800,
    energySpent: 42,
    todayCoinsSpent: 6200,
    todayEnergySpent: 10,
    todayLifeCoinsAdded: 1300,
    todayLifeCoinsSpent: 0,
    lifeCoinsAdded: 5200,
    lifeCoinsSpent: 5000,
    lifeCoinsBalance: 183595,
    lifeCoinsKnown: true,
    cropCounts: { 黑莓: 4, 茉莉: 2, 红梨树: 1 },
    todayCropCounts: { 黑莓: 4, 茉莉: 2, 红梨树: 1 },
    yesterdayCropCounts: { 黑莓: 3, 茉莉: 3, 红梨树: 1 },
    dailyTrend: Array.from({ length: 30 }, (_, index) => ({
      date: new Date(Date.now() - (29 - index) * 86400000).toISOString().slice(0, 10),
      coinsSpent: [0, 1200, 5000, 2400, 6200, 1200, 5000][index % 7],
      energySpent: [0, 8, 12, 5, 10, 4, 7][index % 7],
      cropCounts: { 黑莓: index % 5, 茉莉: index % 3 },
      lifeCoinsAdded: [0, 968, 2000, 1300, 0, 0, 0][index % 7],
      lifeCoinsSpent: [0, 0, 0, 0, 5000, 0, 0][index % 7],
      lifeCoinsBalance: 178595 + index * 1000,
    })),
    plots: slots.map((slot, index) => ({
      index,
      ...slot,
      unlocked: true,
      planted: false,
      support: 0,
      quality: 'empty',
      special: false,
      fertility: false,
      progress: 0,
      ready: false,
      ...samples[index],
    })),
  }
}

// Keep the UI compatible with an older generated Wails model until it is
// regenerated. The daily trend already carries the same values, so missing
// fields can be filled from the current statistics day.
function normalizeFarmState(state: FarmState): FarmState {
  const latest = state.dailyTrend?.[state.dailyTrend.length - 1]
  return {
    ...state,
    todayCoinsSpent: state.todayCoinsSpent ?? latest?.coinsSpent ?? 0,
    todayEnergySpent: state.todayEnergySpent ?? latest?.energySpent ?? 0,
    todayLifeCoinsAdded: state.todayLifeCoinsAdded ?? latest?.lifeCoinsAdded ?? 0,
    todayLifeCoinsSpent: state.todayLifeCoinsSpent ?? latest?.lifeCoinsSpent ?? 0,
  }
}

function previewFarmRecommendationState(): FarmRecommendationState {
  const samples: FarmOrderRecommendation[] = [
    {
      rank: 1,
      dbKey: 26,
      name: '卡普港口服饰设计师的订单',
      remainingDeliveries: 4,
      maximumDeliveries: 5,
      coinReward: 685,
      coinRewardMin: 200,
      coinRewardMax: 750,
      keyReward: 2,
      keyRewardMin: 1,
      keyRewardMax: 2,
      materialRewards: { 铁板: 1 },
      materialRewardMin: 1,
      materialRewardMax: 2,
      refreshRecommended: false,
      materialSufficient: false,
      requiresCrafting: true,
      requiresPlanting: true,
      estimatedSeconds: 3030,
      deliverySeconds: 300,
      targetPerHour: previewFarmRecommendationGoal === 'keys' ? 2.376 : 813.861,
      eligible: true,
      suggestedCrops: [
        { itemId: 5040996, name: '黑莓', count: 2 },
        { itemId: 5040998, name: '茉莉', count: 4 },
      ],
      suggestedProductions: [
        { itemId: 5041003, name: '黑莓汁', count: 1 },
        { itemId: 5041007, name: '茉莉香水', count: 1 },
      ],
    },
    {
      rank: 2,
      dbKey: 23,
      name: '敦巴伦居民的订单',
      remainingDeliveries: 2,
      maximumDeliveries: 5,
      coinReward: 532,
      coinRewardMin: 200,
      coinRewardMax: 750,
      keyReward: 2,
      keyRewardMin: 1,
      keyRewardMax: 2,
      materialRewards: { 涂料: 1 },
      materialRewardMin: 1,
      materialRewardMax: 2,
      refreshRecommended: false,
      materialSufficient: false,
      requiresCrafting: true,
      requiresPlanting: true,
      estimatedSeconds: 3360,
      deliverySeconds: 300,
      targetPerHour: previewFarmRecommendationGoal === 'keys' ? 2.143 : 570,
      eligible: true,
      suggestedCrops: [
        { itemId: 5040999, name: '红梨', count: 2 },
        { itemId: 5041002, name: '石英', count: 1 },
      ],
      suggestedProductions: [{ itemId: 5041022, name: '黎明之弓', count: 1 }],
    },
    {
      rank: 3,
      dbKey: 29,
      name: '塔拉“大佬”的订单',
      remainingDeliveries: 5,
      maximumDeliveries: 5,
      coinReward: 910,
      coinRewardMin: 300,
      coinRewardMax: 1000,
      keyReward: 3,
      keyRewardMin: 1,
      keyRewardMax: 3,
      materialRewardMin: 1,
      materialRewardMax: 3,
      refreshRecommended: false,
      materialSufficient: true,
      requiresCrafting: false,
      requiresPlanting: false,
      deliveryStatus: 'delivering',
      deliveryRemainingSeconds: 248,
      estimatedSeconds: 248,
      deliverySeconds: 600,
      targetPerHour: 0,
      eligible: false,
    },
  ]
  return {
    goal: previewFarmRecommendationGoal,
    useNormalMaterials: previewFarmMaterialQualities.normal,
    useAdvancedMaterials: previewFarmMaterialQualities.advanced,
    useHighestMaterials: previewFarmMaterialQualities.highest,
    useNoMaterials: previewFarmNoMaterials,
    dataReady: true,
    ordersSynced: true,
    inventorySynced: true,
    recipesSynced: true,
    syncedAt: Date.now(),
    storageLevel: 5,
    storageUsed: 369,
    storageCapacity: 13000,
    storageItems: [
      { itemId: 5040996, name: '黑莓', count: 18, quality: 'normal', category: 'crop', icon: 'item_seasonalfarming_06_s' },
      { itemId: 5041029, name: '高级黑莓', count: 1, quality: 'advanced', category: 'crop', icon: 'item_seasonalfarming_06_h' },
      { itemId: 5041036, name: '最高级黑莓', count: 9, quality: 'highest', category: 'crop', icon: 'item_seasonalfarming_06_p' },
      { itemId: 5040997, name: '秋葵', count: 40, quality: 'normal', category: 'crop', icon: 'item_seasonalfarming_05_s' },
      { itemId: 5040998, name: '茉莉', count: 15, quality: 'normal', category: 'crop', icon: 'item_seasonalfarming_07_s' },
      { itemId: 5041031, name: '高级茉莉', count: 81, quality: 'advanced', category: 'crop', icon: 'item_seasonalfarming_07_h' },
      { itemId: 5040999, name: '红梨', count: 18, quality: 'normal', category: 'crop', icon: 'item_seasonalfarming_08_s' },
      { itemId: 5041000, name: '橡胶', count: 46, quality: 'normal', category: 'crop', icon: 'item_seasonalfarming_09_s' },
      { itemId: 5041001, name: '魔法蜘蛛丝', count: 28, quality: 'normal', category: 'crop', icon: 'item_seasonalfarming_04_s' },
      { itemId: 5041002, name: '石英', count: 44, quality: 'normal', category: 'crop', icon: 'item_seasonalfarming_10_s' },
      { itemId: 5041003, name: '黑莓汁', count: 3, quality: 'none', category: 'product', icon: 'item_seasonalfarming_15' },
      { itemId: 5041006, name: '星星色拉', count: 2, quality: 'none', category: 'product', icon: 'item_seasonalfarming_18' },
      { itemId: 5041013, name: '红月耳环', count: 1, quality: 'none', category: 'product', icon: 'item_seasonalfarming_25' },
      { itemId: 5041022, name: '黎明之弓', count: 2, quality: 'none', category: 'product', icon: 'item_seasonalfarming_34' },
      { itemId: 5041044, name: '储存库升级用砖块', count: 6, quality: 'none', category: 'upgrade', icon: 'item_brick' },
      { itemId: 5041045, name: '储存库升级用铁板', count: 4, quality: 'none', category: 'upgrade', icon: 'item_metalplate' },
      { itemId: 5041046, name: '储存库升级用涂料', count: 2, quality: 'none', category: 'upgrade', icon: 'item_paint' },
    ],
    captureEnabled: previewFarmRecommendationCaptureEnabled,
    captureFile: 'blonymonitor-farm-recommendation-capture.jsonl',
    statusMessage: '已根据当前订单和储存库生成推荐',
    plantingSuggestions: [
      { itemId: 5040996, name: '黑莓', count: 8, plotKind: 'field' },
      { itemId: 5040998, name: '茉莉', count: 6, plotKind: 'field' },
      { itemId: 5041002, name: '石英', count: 2, plotKind: 'quartz' },
    ],
    plantingProductions: [
      { itemId: 5041003, name: '黑莓汁', count: 2 },
      { itemId: 5041013, name: '红月耳环', count: 1 },
    ],
    plantingReferenceCount: 3,
    recommendations: samples.sort((a, b) => {
      if (a.eligible !== b.eligible) return a.eligible ? -1 : 1
      return b.targetPerHour - a.targetPerHour
    }).map((item, index) => ({ ...item, rank: index + 1 })),
  }
}

type RawFarmStorageItem = Omit<FarmStorageItem, 'quality' | 'category'> & {
  quality: string
  category: string
}

type RawFarmRecommendationAmount = Omit<FarmRecommendationAmount, 'plotKind' | 'factory'> & {
  plotKind?: string
  factory?: string
}

type RawFarmOrderRecommendation = Omit<FarmOrderRecommendation, 'deliveryStatus' | 'suggestedCrops' | 'suggestedProductions'> & {
  deliveryStatus?: string
  suggestedCrops?: RawFarmRecommendationAmount[]
  suggestedProductions?: RawFarmRecommendationAmount[]
}

type RawFarmRecommendationState = Omit<FarmRecommendationState, 'goal' | 'storageItems' | 'plantingSuggestions' | 'plantingProductions' | 'plantingReferenceCount' | 'recommendations'> & {
  goal: string
  storageItems?: RawFarmStorageItem[]
  plantingSuggestions?: RawFarmRecommendationAmount[]
  plantingProductions?: RawFarmRecommendationAmount[]
  plantingReferenceCount?: number
  recommendations?: RawFarmOrderRecommendation[]
}

function normalizeFarmRecommendationAmount(item: RawFarmRecommendationAmount): FarmRecommendationAmount {
  const plotKind = item.plotKind === 'field'
    || item.plotKind === 'redPear'
    || item.plotKind === 'rubber'
    || item.plotKind === 'spider'
    || item.plotKind === 'quartz'
    ? item.plotKind
    : undefined
  const factory = item.factory === 'abundant'
    || item.factory === 'gentle'
    || item.factory === 'delicate'
    || item.factory === 'shining'
    ? item.factory
    : undefined
  return { ...item, plotKind, factory }
}

function normalizeFarmRecommendationState(state: RawFarmRecommendationState): FarmRecommendationState {
  return {
    ...state,
    goal: state.goal === 'coins' ? 'coins' : 'keys',
    useNoMaterials: !!state.useNoMaterials,
    storageLevel: state.storageLevel || 0,
    storageUsed: state.storageUsed || 0,
    storageCapacity: state.storageCapacity || 0,
    storageItems: (state.storageItems || []).map(item => ({
      ...item,
      quality: item.quality === 'advanced' || item.quality === 'highest' || item.quality === 'normal' ? item.quality : 'none',
      category: item.category === 'product' || item.category === 'upgrade' ? item.category : 'crop',
    })),
    plantingSuggestions: (state.plantingSuggestions || []).map(normalizeFarmRecommendationAmount),
    plantingProductions: (state.plantingProductions || []).map(normalizeFarmRecommendationAmount),
    plantingReferenceCount: state.plantingReferenceCount || 0,
    recommendations: (state.recommendations || []).map(order => ({
      ...order,
      deliveryStatus: order.deliveryStatus === 'delivering' || order.deliveryStatus === 'completed'
        ? order.deliveryStatus
        : undefined,
      suggestedCrops: order.suggestedCrops?.map(normalizeFarmRecommendationAmount),
      suggestedProductions: order.suggestedProductions?.map(normalizeFarmRecommendationAmount),
    })),
  }
}

const previewAttackers: AttackerStats[] = [
  {
    id: '100001',
    name: 'Mirai',
    totalDamage: 2864200,
    dps: 53128,
    percent: 42.8,
    status: 'active',
    skills: [
      { skillId: 40001, totalDamage: 1180000, hitCount: 18, critCount: 7, avgDamage: 65555, minDamage: 32000, maxDamage: 142000, percent: 41.2 },
      { skillId: 40002, totalDamage: 954200, hitCount: 11, critCount: 4, avgDamage: 86745, minDamage: 41000, maxDamage: 188000, percent: 33.3 },
      { skillId: 40003, totalDamage: 730000, hitCount: 24, critCount: 6, avgDamage: 30416, minDamage: 12000, maxDamage: 76000, percent: 25.5 }
    ]
  },
  {
    id: '100002',
    name: '铃兰',
    totalDamage: 2110500,
    dps: 39120,
    percent: 31.5,
    status: 'active',
    skills: [
      { skillId: 41001, totalDamage: 1280000, hitCount: 16, critCount: 5, avgDamage: 80000, minDamage: 36000, maxDamage: 160000, percent: 60.6 },
      { skillId: 41002, totalDamage: 830500, hitCount: 29, critCount: 8, avgDamage: 28637, minDamage: 9000, maxDamage: 84000, percent: 39.4 }
    ]
  },
  {
    id: '100003',
    name: 'Nora',
    totalDamage: 1016200,
    dps: 18818,
    percent: 15.2,
    status: 'idle',
    skills: [
      { skillId: 42001, totalDamage: 616200, hitCount: 21, critCount: 3, avgDamage: 29342, minDamage: 11000, maxDamage: 72000, percent: 60.6 },
      { skillId: 42002, totalDamage: 400000, hitCount: 8, critCount: 2, avgDamage: 50000, minDamage: 26000, maxDamage: 99000, percent: 39.4 }
    ]
  },
  {
    id: '100004',
    name: 'Kuro',
    totalDamage: 703000,
    dps: 13018,
    percent: 10.5,
    status: 'idle',
    skills: [
      { skillId: 43001, totalDamage: 703000, hitCount: 32, critCount: 4, avgDamage: 21968, minDamage: 8000, maxDamage: 66000, percent: 100 }
    ]
  }
]

const previewBuffCoverage: PlayerBuffCoverage[] = [
  {
    playerId: '100001',
    playerName: 'Mirai',
    isSelf: true,
    battleSeconds: 54,
    buffs: [
      { conditionId: 515, conditionName: '状态支援', activeSeconds: 32.4, coveragePercent: 60, segments: [] },
      {
        conditionId: 680,
        conditionName: '战争序曲',
        activeSeconds: 46.8,
        coveragePercent: 86.7,
        strengthField: 'MCMBAMAX',
        averageStrength: 50.531799,
        minStrength: 48.2,
        maxStrength: 53.1,
        segments: [
          { startedAt: 100, endedAt: 2780, startOffset: 0, endOffset: 26.8, activeSeconds: 26.8, strength: 48.2 },
          { startedAt: 2780, endedAt: 4780, startOffset: 26.8, endOffset: 46.8, activeSeconds: 20, strength: 53.1 },
        ],
      },
      { conditionId: 192, conditionName: '活跃进行曲', activeSeconds: 7.2, coveragePercent: 13.3, strengthField: 'LSMA', averageStrength: 48.718998, segments: [] },
      { conditionId: 193, conditionName: '行进曲', activeSeconds: 0, coveragePercent: 0, strengthField: 'SPDPC', segments: [] },
      { conditionId: 681, conditionName: '忍耐之歌', activeSeconds: 0, coveragePercent: 0, segments: [] },
      { conditionId: 194, conditionName: '丰收之歌', activeSeconds: 0, coveragePercent: 0, segments: [] },
      { conditionId: 1225, conditionName: '超燃咚咚', activeSeconds: 18.5, coveragePercent: 34.3, segments: [] },
    ],
  },
]

const previewTargets: TakenStats[] = [
  {
    id: '900001',
    name: '格伦贝尔纳 · 幻影守卫',
    totalDamage: 4790000,
    dps: 88703,
    duration: 54,
    status: 'dead',
    buffCoverage: previewBuffCoverage,
    attackers: [
      { ...previewAttackers[0], totalDamage: 1980000, dps: 36666, percent: 41.3 },
      { ...previewAttackers[1], totalDamage: 1660000, dps: 30740, percent: 34.7 },
      { ...previewAttackers[2], totalDamage: 720000, dps: 13333, percent: 15.0 },
      { ...previewAttackers[3], totalDamage: 430000, dps: 7962, percent: 9.0 }
    ]
  },
  {
    id: '900002',
    name: '寒霜祭司',
    totalDamage: 1263900,
    dps: 30092,
    duration: 42,
    status: 'dead',
    attackers: [
      { ...previewAttackers[0], totalDamage: 564200, dps: 13433, percent: 44.6 },
      { ...previewAttackers[1], totalDamage: 450500, dps: 10726, percent: 35.6 },
      { ...previewAttackers[2], totalDamage: 249200, dps: 5933, percent: 19.8 }
    ]
  },
  {
    id: '900003',
    name: '余烬魔像',
    totalDamage: 637000,
    dps: 21233,
    duration: 30,
    status: 'active',
    attackers: [
      { ...previewAttackers[0], totalDamage: 320000, dps: 10666, percent: 50.2 },
      { ...previewAttackers[3], totalDamage: 317000, dps: 10566, percent: 49.8 }
    ]
  }
]

/**
 * 获取 Npcap 状态
 */
export async function getNpcapStatus(): Promise<NpcapStatus> {
  if (!isWailsReady()) {
    return { installed: true, message: '' }
  }
  return window.go.app.App.GetNpcapStatus()
}

export async function getLatestAnnouncement(): Promise<ServerAnnouncement> {
  if (!isWailsReady()) {
    return { available: false, found: false, timestamp: 0, title: '', html: '' }
  }
  return window.go.app.App.GetLatestAnnouncement()
}

/**
 * 打开 Npcap 下载页
 */
export function openNpcapDownloadPage(): void {
  if (!isWailsReady()) return
  window.go.app.App.OpenNpcapDownloadPage()
}

/**
 * 重新检测 Npcap
 */
export async function recheckNpcap(): Promise<NpcapStatus> {
  if (!isWailsReady()) {
    return { installed: true, message: '' }
  }
  return window.go.app.App.RecheckNpcap()
}

/**
 * 获取连接状态
 */
export async function isConnected(): Promise<boolean> {
  if (!isWailsReady()) return false
  return window.go.app.App.IsConnected()
}

/**
 * 获取频道名称
 */
export async function getChannelName(): Promise<string> {
  if (!isWailsReady()) return ''
  return window.go.app.App.GetChannelName()
}

/**
 * 获取所有频道列表
 */
export async function getAllChannels(): Promise<constants.ChannelInfo[]> {
  if (!isWailsReady()) return []
  return window.go.app.App.GetAllChannels()
}

/**
 * 获取完整频道配置（包含服务器和频道信息）
 */
export async function getChannelConfig(): Promise<ChannelConfig> {
  if (!isWailsReady()) return { servers: [] }
  return window.go.app.App.GetChannelConfig()
}

/**
 * 获取是否自动检测频道
 */
export async function getAutoDetect(): Promise<boolean> {
  if (!isWailsReady()) return true
  return window.go.app.App.GetAutoDetect()
}

/**
 * 获取当前选择的频道号
 */
export async function getSelectedChannel(): Promise<number> {
  if (!isWailsReady()) return 0
  return window.go.app.App.GetSelectedChannel()
}

/**
 * 设置是否自动检测频道
 */
export async function setAutoDetect(auto: boolean): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetAutoDetect(auto)
}

/**
 * 手动设置频道
 */
export async function setChannel(channel: number): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetChannel(channel)
}

/**
 * 设置加速器兼容模式
 */
export async function setAcceleratorMode(enabled: boolean): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetAcceleratorMode(enabled)
}

/**
 * 获取所有技能名称映射
 */
export async function getAllSkillNames(): Promise<Record<number, string>> {
  if (!isWailsReady()) {
    return {
      40001: '终焉之击',
      40002: '星陨爆裂',
      40003: '连环斩',
      41001: '符文风暴',
      41002: '灵魂冲击',
      42001: '影袭',
      42002: '月光斩',
      43001: '烈焰弹'
    }
  }
  return window.go.app.App.GetAllSkillNames()
}

/**
 * 获取所有状态名称映射
 */
export async function getAllConditionNames(): Promise<Record<number, string>> {
  if (!isWailsReady()) return {}
  return window.go.app.App.GetAllConditionNames()
}

/**
 * 获取所有技能图标映射 (base64)
 */
export async function getAllSkillIcons(): Promise<Record<number, string>> {
  if (!isWailsReady()) return {}
  return window.go.app.App.GetAllSkillIcons()
}

/**
 * 获取区域设置
 */
export async function getRegion(): Promise<string> {
  if (!isWailsReady()) return 'cn'
  return window.go.app.App.GetRegion()
}

/**
 * 获取调试信息
 */
export async function getDebugInfo(): Promise<DebugInfo> {
  if (!isWailsReady()) {
    return {
      connected: false,
      skillCount: 0,
      parsedSkills: 0,
      parsedStrings: 0,
      raceCount: 0,
      conditionCount: 0,
      entityCount: 0,
      damageCount: 0,
      chartDataLen: 0,
      region: 'cn',
      resourceURL: ''
    }
  }
  return window.go.app.App.GetDebugInfo()
}

/**
 * 重新加载资源数据
 */
export async function reloadResourceData(): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.ReloadResourceData()
}

export async function getClientVersion(): Promise<string> {
  if (!isWailsReady()) return 'dev'
  return window.go.app.App.GetClientVersion()
}

/**
 * 获取按技能分组的伤害统计
 */
export async function getDamageBySkill(): Promise<AttackerStats[]> {
  if (!isWailsReady()) return previewAttackers
  return window.go.app.App.GetDamageBySkill()
}

/**
 * 本次运行是否有命中伤害因无法解密而改为按掉血量推算
 */
export async function isDamageFallbackActive(): Promise<boolean> {
  if (!isWailsReady()) return false
  return window.go.app.App.IsDamageFallbackActive()
}

/**
 * 获取按攻击者分组的伤害统计
 */
export async function getDamageByAttacker(): Promise<any[]> {
  if (!isWailsReady()) return previewAttackers
  return window.go.app.App.GetDamageByAttacker()
}

/**
 * 获取受到的伤害统计
 */
export async function getDamageTaken(): Promise<TakenStats[]> {
  if (!isWailsReady()) return previewTargets
  return window.go.app.App.GetDamageTaken()
}

export async function getDPSRefreshSettings(): Promise<DPSRefreshSettings> {
  if (!isWailsReady()) return { backendIntervalMs: 100, frontendIntervalMs: 200 }
  return window.go.app.App.GetDPSRefreshSettings()
}

export async function setDPSRefreshSettings(settings: DPSRefreshSettings): Promise<DPSRefreshSettings> {
  if (!isWailsReady()) return settings
  return window.go.app.App.SetDPSRefreshSettings(settings)
}

/**
 * 获取图表数据
 */
export async function getChartData(): Promise<ChartSeries[]> {
  if (!isWailsReady()) {
    return previewAttackers.map((item, index) => ({
      id: item.id,
      name: item.name,
      data: [
        { time: 0, damage: 0 },
        { time: 15, damage: item.totalDamage * (0.18 + index * 0.03) },
        { time: 30, damage: item.totalDamage * (0.52 + index * 0.02) },
        { time: 45, damage: item.totalDamage * 0.78 },
        { time: 60, damage: item.totalDamage }
      ]
    }))
  }
  return window.go.app.App.GetChartData()
}

/**
 * 获取针对特定目标的图表数据（用于怪物跟踪模式）
 */
export async function getChartDataForTarget(targetId: string): Promise<ChartSeries[]> {
  if (!isWailsReady()) return []
  return window.go.app.App.GetChartDataForTarget(targetId)
}

/**
 * 检查是否有活跃玩家（最近8秒内有攻击）
 */
export async function hasActivePlayer(): Promise<boolean> {
  if (!isWailsReady()) return false
  return window.go.app.App.HasActivePlayer()
}

/**
 * 获取事件日志
 */
export async function getEventLogs(limit = 100, filter = 'all'): Promise<EventLog[]> {
  if (!isWailsReady()) return []
  return window.go.app.App.GetEventLogs(limit, filter)
}

/**
 * 获取自己的装备栏耐久观察状态
 */
export async function getSelfEquipmentState(): Promise<SelfEquipmentState> {
  if (!isWailsReady()) {
    return { ready: false, slots: [] }
  }
  return window.go.app.App.GetSelfEquipmentState()
}

export async function getTowerState(): Promise<TowerState> {
  if (!isWailsReady()) {
    return { synced: false, updatedAt: 0, currentFloor: 1, highestCleared: 0, challenges: 0, remaining: -1, challengeLimit: 10, ownedSpecies: 0, ownedCopies: 0, hasTeam: false, team: [], cards: [] }
  }
  return await window.go.app.App.GetTowerState()
}

export async function getTowerRecommendation(floor = 0): Promise<TowerRecommendation> {
  if (!isWailsReady()) {
    return { floor: 1, boss: false, baseRate: 0, baseTimeSeconds: 0, bufPoint: 0, resist: '', resistLabel: '', penalty: 0, weak: '', weakLabel: '', weakBonus: 0, teams: [], current: null, ownedSpecies: 0 }
  }
  return await window.go.app.App.GetTowerRecommendation(floor)
}

export async function getInventoryState(): Promise<InventoryState> {
  if (!isWailsReady()) {
    return { databasePath: '', rows: [], holders: [] }
  }
  return await window.go.app.App.GetInventoryState() as InventoryState
}

export async function getCharacterBackpackCounts(holderID: string): Promise<Record<number, number>> {
  if (!holderID || !isWailsReady()) return {}
  return await (window.go.app.App as typeof window.go.app.App & Pick<GoApp, 'GetCharacterBackpackCounts'>).GetCharacterBackpackCounts(holderID)
}

export async function getItemDisplayNames(ids: number[]): Promise<Record<number, string>> {
  if (!isWailsReady()) return {}
  return await (window.go.app.App as typeof window.go.app.App & Pick<GoApp, 'GetItemDisplayNames'>).GetItemDisplayNames(ids)
}

/**
 * 获取所有 PC 实体
 */
export async function getAllPCEntities(): Promise<EntityInfo[]> {
  if (!isWailsReady()) return []
  return window.go.app.App.GetAllPCEntities()
}

/**
 * 获取所有生物
 */
export async function getAllCreatures(): Promise<CreatureInfo[]> {
  if (!isWailsReady()) return []
  return window.go.app.App.GetAllCreatures()
}

/**
 * 清空统计数据（不保存）
 */
export async function clear(): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.Clear()
}

/**
 * 保存并清空统计数据
 */
export async function clearAndSave(): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.ClearAndSave()
}

/**
 * 获取历史记录文件列表
 */
export async function getCleanedTargetsList(): Promise<string[]> {
  if (!isWailsReady()) return []
  return window.go.app.App.GetCleanedTargetsList()
}

/**
 * 读取历史记录文件
 */
export async function readCleanedTargetFileFull(fileName: string): Promise<HistoryFileData | HistoryTarget[] | { error: string }> {
  if (!isWailsReady()) return { error: '应用未就绪' }
  return window.go.app.App.ReadCleanedTargetFileFull(fileName)
}

/**
 * 获取战斗记录保存目录
 */
export async function getSaveDir(): Promise<string> {
  if (!isWailsReady()) return ''
  return window.go.app.App.GetSaveDir()
}

/**
 * 在系统文件管理器中打开战斗记录保存目录
 */
export async function openSaveDir(): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.OpenSaveDir()
}

/**
 * 退出应用
 */
export function quit(): void {
  if (!isWailsReady()) return
  window.runtime.Quit()
}

/**
 * 隐藏窗口（最小化到托盘）
 */
export async function hide(): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.Hide()
}

/**
 * 设置鼠标穿透状态
 */
export async function setClickThrough(enabled: boolean): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetClickThrough(enabled)
}

/**
 * 获取鼠标穿透状态
 */
export async function getClickThrough(): Promise<boolean> {
  if (!isWailsReady()) return false
  return window.go.app.App.GetClickThrough()
}

/**
 * 设置窗口透明度 (0-100)
 */
export async function setOpacity(opacity: number): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetOpacity(opacity)
}

/**
 * 获取窗口透明度
 */
export async function getOpacity(): Promise<number> {
  if (!isWailsReady()) return 100
  return window.go.app.App.GetOpacity()
}

/**
 * 设置 Buff 和农场提示音音量 (0-100)
 */
export async function setSoundVolume(volume: number): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetSoundVolume(volume)
}

/**
 * 获取 Buff 和农场提示音音量
 */
export async function getSoundVolume(): Promise<number> {
  if (!isWailsReady()) return 100
  return window.go.app.App.GetSoundVolume()
}

/**
 * 试听当前提示音音量
 */
export async function playSoundPreview(): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.PlaySoundPreview()
}

/**
 * 设置窗口固定在前
 */
export async function setAlwaysOnTop(enabled: boolean): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetAlwaysOnTop(enabled)
}

/**
 * 获取窗口固定在前状态
 */
export async function getAlwaysOnTop(): Promise<boolean> {
  if (!isWailsReady()) return false
  return window.go.app.App.GetAlwaysOnTop()
}

/**
 * 设置状态栏主显角色名是否脱敏
 */
export async function setMaskSelfName(enabled: boolean): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetMaskSelfName(enabled)
}

/**
 * 获取状态栏主显角色名脱敏设置
 */
export async function getMaskSelfName(): Promise<boolean> {
  if (!isWailsReady()) return false
  return window.go.app.App.GetMaskSelfName()
}

/**
 * 获取 OBS 技能队列页面设置
 */
export async function getOBSOverlaySettings(): Promise<OBSOverlaySettings> {
  if (!isWailsReady()) {
    return { enabled: false, maxVisible: 6, layout: 'vertical', alignX: 'right', alignY: 'bottom', lifetimeSec: 10, url: '', running: false, error: '' }
  }
  return window.go.app.App.GetOBSOverlaySettings()
}

/**
 * 保存 OBS 技能队列开关和最多显示条数
 */
export async function setOBSOverlaySettings(settings: OBSOverlaySettings): Promise<OBSOverlaySettings> {
  if (!isWailsReady()) {
    return { ...settings, url: '', running: false, error: '' }
  }
  return window.go.app.App.SetOBSOverlaySettings(settings)
}

/**
 * 设置窗口大小
 */
export async function setWindowSize(width: number, height: number): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetWindowSize(width, height)
}

/**
 * 获取窗口大小
 */
export async function getWindowSize(): Promise<{ width: number; height: number }> {
  if (!isWailsReady()) return { width: window.innerWidth, height: window.innerHeight }
  return window.go.app.App.GetWindowSize()
}

/**
 * 设置窗口最小尺寸
 */
export async function setWindowMinSize(width: number, height: number): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetWindowMinSize(width, height)
}

/**
 * 设置窗口最大尺寸
 */
export async function setWindowMaxSize(width: number, height: number): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetWindowMaxSize(width, height)
}

/**
 * 设置窗口是否可调整大小
 */
export async function setWindowResizable(resizable: boolean): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetWindowResizable(resizable)
}

/**
 * 注册事件监听
 * @param eventName 事件名称
 * @param callback 回调函数
 */
export function onEvent(eventName: string, callback: (...args: any[]) => void): void {
  if (!isWailsReady()) return
  const unsubscribe = window.runtime.EventsOn(eventName, callback)

  if (!eventUnsubscribers.has(eventName)) {
    eventUnsubscribers.set(eventName, new Map())
  }
  eventUnsubscribers.get(eventName)!.set(callback, unsubscribe)
}

/**
 * 取消事件监听
 * @param eventName 事件名称
 * @param callback 可选，仅移除指定回调；不传则移除该事件全部监听
 */
export function offEvent(eventName: string, callback?: (...args: any[]) => void): void {
  if (!isWailsReady()) return

  const callbacks = eventUnsubscribers.get(eventName)
  if (callback) {
    const unsubscribe = callbacks?.get(callback)
    if (unsubscribe) {
      unsubscribe()
      callbacks!.delete(callback)
      if (callbacks!.size === 0) {
        eventUnsubscribers.delete(eventName)
      }
    }
    return
  }

  callbacks?.forEach((unsubscribe) => unsubscribe())
  eventUnsubscribers.delete(eventName)
  window.runtime.EventsOff(eventName)
}

/**
 * 获取当前地图信息
 */
export async function getCurrentMap(): Promise<CurrentMapInfo | null> {
  if (!isWailsReady()) return { mapId: 35012, mapName: '格伦贝尔纳', localName: '地下城' }
  return window.go.app.App.GetCurrentMap()
}

/**
 * 获取当前地下城信息
 */
export async function getCurrentDungeon(): Promise<DungeonInfo | null> {
  if (!isWailsReady()) {
    return {
      instanceId: 1780501,
      dungeonName: 'Glenn Bearna Hard',
      dungeonId: 35012,
      seed: 904217,
      difficulty: 3,
      floorCount: 4,
      floorLayout: [1, 2, 3, 4],
      enteredAt: Math.floor(Date.now() / 1000) - 64,
      completedAt: 0,
      isCompleted: false
    }
  }
  return window.go.app.App.GetCurrentDungeon()
}

/**
 * 获取玩家自身信息
 */
export async function getSelfInfo(): Promise<SelfInfo | null> {
  if (!isWailsReady()) return { id: '100001', name: 'Mirai' }
  return window.go.app.App.GetSelfInfo()
}

/**
 * 获取玩家时间轴
 */
export async function getPlayerTimeline(playerId: string): Promise<PlayerTimeline> {
  if (!isWailsReady()) {
    return { playerId, playerName: '', startTime: 0, endTime: 0, events: [] }
  }
  return window.go.app.App.GetPlayerTimeline(playerId)
}

/**
 * 获取 Buff 展示列表（含声音开关与倒计时）
 */
export async function getBuffDisplayList(): Promise<BuffDisplayInfo[]> {
  if (!isWailsReady()) return []
  return window.go.app.App.GetBuffDisplayList()
}

/**
 * 设置单个 Buff 的声音开关
 */
export async function setBuffSoundEnabled(ccId: number, enabled: boolean): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetBuffSoundEnabled(ccId, enabled)
}

/**
 * 设置 Buff 显示顺序
 */
export async function setBuffOrder(order: number[]): Promise<void> {
  if (!isWailsReady()) return
  return window.go.app.App.SetBuffOrder(order)
}

export async function getFarmState(): Promise<FarmState> {
  if (!isWailsReady()) return previewFarmState()
  return normalizeFarmState(await window.go.app.App.GetFarmState())
}

export async function setFarmMonitorEnabled(enabled: boolean): Promise<FarmState> {
  if (!isWailsReady()) {
    previewFarmEnabled = enabled
    return previewFarmState()
  }
  return normalizeFarmState(await window.go.app.App.SetFarmMonitorEnabled(enabled))
}

export async function setFarmReadyNotificationEnabled(enabled: boolean): Promise<FarmState> {
  if (!isWailsReady()) {
    previewFarmReadyNotificationEnabled = enabled
    return previewFarmState()
  }
  return normalizeFarmState(await window.go.app.App.SetFarmReadyNotificationEnabled(enabled))
}

export async function setFarmSpecialNotificationEnabled(enabled: boolean): Promise<FarmState> {
  if (!isWailsReady()) {
    previewFarmSpecialNotificationEnabled = enabled
    return previewFarmState()
  }
  return normalizeFarmState(await window.go.app.App.SetFarmSpecialNotificationEnabled(enabled))
}

export async function getFarmRecommendationState(): Promise<FarmRecommendationState> {
  if (!isWailsReady()) return previewFarmRecommendationState()
  return normalizeFarmRecommendationState(await window.go.app.App.GetFarmRecommendationState())
}

export async function setFarmRecommendationGoal(goal: 'keys' | 'coins'): Promise<FarmRecommendationState> {
  if (!isWailsReady()) {
    previewFarmRecommendationGoal = goal
    return previewFarmRecommendationState()
  }
  return normalizeFarmRecommendationState(await window.go.app.App.SetFarmRecommendationGoal(goal))
}

export async function setFarmRecommendationMaterialQualities(normal: boolean, advanced: boolean, highest: boolean): Promise<FarmRecommendationState> {
  if (!isWailsReady()) {
    previewFarmMaterialQualities = { normal, advanced, highest }
    return previewFarmRecommendationState()
  }
  return normalizeFarmRecommendationState(await window.go.app.App.SetFarmRecommendationMaterialQualities(normal, advanced, highest))
}

export async function setFarmRecommendationNoMaterials(enabled: boolean): Promise<FarmRecommendationState> {
  if (!isWailsReady()) {
    previewFarmNoMaterials = enabled
    return previewFarmRecommendationState()
  }
  return normalizeFarmRecommendationState(await window.go.app.App.SetFarmRecommendationNoMaterials(enabled))
}

export async function setFarmRecommendationCaptureEnabled(enabled: boolean): Promise<FarmRecommendationState> {
  if (!isWailsReady()) {
    previewFarmRecommendationCaptureEnabled = enabled
    return previewFarmRecommendationState()
  }
  return normalizeFarmRecommendationState(await window.go.app.App.SetFarmRecommendationCaptureEnabled(enabled))
}
