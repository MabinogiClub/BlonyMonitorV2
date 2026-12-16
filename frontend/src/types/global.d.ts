/**
 * 全局类型声明
 * 定义 Wails 运行时和 Go 后端 API 类型
 */

/**
 * Wails 运行时类型声明
 */
interface WailsRuntime {
  EventsOn(eventName: string, callback: (...args: any[]) => void): () => void
  EventsOff(eventName: string, ...additionalEventNames: string[]): void
  Quit(): void
}

/**
 * Go 后端 API 类型声明
 */
interface GoApp {
  IsConnected(): Promise<boolean>
  GetChannelName(): Promise<string>
  GetAllChannels(): Promise<string[]>
  GetChannelConfig(): Promise<ChannelConfig>
  GetAutoDetect(): Promise<boolean>
  GetSelectedChannel(): Promise<number>
  SetAutoDetect(auto: boolean): Promise<void>
  SetChannel(channel: number): Promise<void>
  GetAcceleratorMode(): Promise<boolean>
  SetAcceleratorMode(enabled: boolean): Promise<void>
  GetAllSkillNames(): Promise<Record<number, string>>
  GetAllConditionNames(): Promise<Record<number, string>>
  GetAllConditionIcons(): Promise<Record<number, string>>
  GetAllSkillIcons(): Promise<Record<number, string>>
  GetResourceURL(): Promise<string>
  GetRegion(): Promise<string>
  GetDebugInfo(): Promise<DebugInfo>
  GetClientVersion(): Promise<string>
  GetSmugglerNotice(): Promise<import('../utils/smuggler').SmugglerNotice | null>
  GetDPSRefreshSettings(): Promise<DPSRefreshSettings>
  SetDPSRefreshSettings(settings: DPSRefreshSettings): Promise<DPSRefreshSettings>
  GetAnalysisLogEnabled(): Promise<boolean>
  GetAnalysisLogPath(): Promise<string>
  SetAnalysisLogEnabled(enabled: boolean): Promise<void>
  ReloadResourceData(): Promise<void>
  GetDamageBySkill(): Promise<AttackerStats[]>
  IsDamageFallbackActive(): Promise<boolean>
  GetDamageByAttacker(): Promise<any[]>
  GetDamageTaken(): Promise<TakenStats[]>
  GetCurrentBattleReport(): Promise<BattleReportPayload>
  GetChartData(): Promise<ChartSeries[]>
  GetChartDataForTarget(targetId: string): Promise<ChartSeries[]>
  GetEventLogs(limit: number, filter: string): Promise<EventLog[]>
  GetAllPCEntities(): Promise<EntityInfo[]>
  GetSelfEquipmentState(): Promise<SelfEquipmentState>
  GetInventoryState(): Promise<InventoryState>
  GetTowerState(): Promise<TowerState>
  GetTowerRecommendation(floor: number): Promise<TowerRecommendation>
  GetCharacterBackpackCounts(holderID: string): Promise<Record<number, number>>
  GetItemDisplayNames(ids: number[]): Promise<Record<number, string>>
  GetAllCreatures(): Promise<CreatureInfo[]>
  Clear(): Promise<void>
  ClearAndSave(): Promise<void>
  GetCleanedTargetsList(): Promise<string[]>
  ReadCleanedTargetFileFull(fileName: string): Promise<HistoryFileData | HistoryTarget[] | { error: string }>
  GetSaveDir(): Promise<string>
  OpenSaveDir(): Promise<void>
  SetClickThrough(enabled: boolean): Promise<void>
  GetClickThrough(): Promise<boolean>
  SetOpacity(opacity: number): Promise<void>
  GetOpacity(): Promise<number>
  SetSoundVolume(volume: number): Promise<void>
  GetSoundVolume(): Promise<number>
  PlaySoundPreview(): Promise<void>
  SetAlwaysOnTop(enabled: boolean): Promise<void>
  GetAlwaysOnTop(): Promise<boolean>
  SetMaskSelfName(enabled: boolean): Promise<void>
  GetMaskSelfName(): Promise<boolean>
  GetOBSOverlaySettings(): Promise<OBSOverlaySettings>
  SetOBSOverlaySettings(settings: OBSOverlaySettings): Promise<OBSOverlaySettings>
  // 窗口大小
  SetWindowSize(width: number, height: number): Promise<void>
  GetWindowSize(): Promise<{ width: number; height: number }>
  SetWindowMinSize(width: number, height: number): Promise<void>
  SetWindowMaxSize(width: number, height: number): Promise<void>
  SetWindowResizable(resizable: boolean): Promise<void>
  // 窗口隐藏
  Hide(): Promise<void>
  // 地图 API
  GetCurrentMap(): Promise<CurrentMapInfo | null>
  GetCurrentDungeon(): Promise<DungeonInfo | null>
  // 玩家自身 API
  GetSelfInfo(): Promise<SelfInfo | null>
  // 时间轴 API
  GetPlayerTimeline(playerId: string): Promise<PlayerTimeline>
  // Buff 定时器 API
  GetBuffDisplayList(): Promise<BuffDisplayInfo[]>
  GetActiveBuffTimers(): Promise<ActiveBuffTimerInfo[]>
  GetMonitoredBuffs(): Promise<BuffInfo[]>
  CancelBuffTimer(entityId: number, ccId: number): Promise<void>
  SetBuffSoundEnabled(ccId: number, enabled: boolean): Promise<void>
  SetBuffOrder(order: number[]): Promise<void>
  SetBuffNotifyThreshold(seconds: number): Promise<void>
  GetBuffNotifyThreshold(): Promise<number>
  GetFarmState(): Promise<FarmState>
  SetFarmMonitorEnabled(enabled: boolean): Promise<FarmState>
  SetFarmReadyNotificationEnabled(enabled: boolean): Promise<FarmState>
  SetFarmSpecialNotificationEnabled(enabled: boolean): Promise<FarmState>
  GetFarmRecommendationState(): Promise<FarmRecommendationState>
  SetFarmRecommendationGoal(goal: string): Promise<FarmRecommendationState>
  SetFarmRecommendationMaterialQualities(normal: boolean, advanced: boolean, highest: boolean): Promise<FarmRecommendationState>
  SetFarmRecommendationNoMaterials(enabled: boolean): Promise<FarmRecommendationState>
  SetFarmRecommendationCaptureEnabled(enabled: boolean): Promise<FarmRecommendationState>
  GetNpcapStatus(): Promise<NpcapStatus>
  OpenNpcapDownloadPage(): Promise<void>
  RecheckNpcap(): Promise<NpcapStatus>
  GetUploadSettings(): Promise<UploadSettings>
  SetUploadSettings(settings: UploadSettings): Promise<void>
  GetRankingParticipation(): Promise<RankingParticipation>
  SetRankingParticipation(mode: string): Promise<RankingParticipation>
  GetLatestAnnouncement(): Promise<ServerAnnouncement>
}

/**
 * 频道配置类型
 */
interface ChannelConfig {
  servers?: Server[]
  Servers?: Server[]
}

interface Server {
  name?: string
  Name?: string
  channels?: Channel[]
  Channels?: Channel[]
}

interface Channel {
  id?: number
  ID?: number
  name?: string
  Name?: string
}

/**
 * Npcap 状态类型
 */
interface NpcapStatus {
  installed: boolean
  message: string
}

/**
 * 调试信息类型
 */
interface UploadDebugInfo {
  status: string
  dungeon: string
  fileName: string
  httpStatus: number
  response: string
  message: string
  updatedAt: string
  lastSaveName?: string
  lastSaveFile?: string
  lastSaveAt?: string
  configEnabled?: boolean
  configSecretReady?: boolean
  configHasEndpoint?: boolean
  configKeyword?: string
}

interface DebugInfo {
  connected: boolean
  skillCount: number
  parsedSkills: number
  parsedStrings: number
  raceCount: number
  conditionCount: number
  entityCount: number
  damageCount: number
  chartDataLen: number
  region: string
  resourceURL: string
  sampleSkills?: string[]
  loadError?: string
  upload?: UploadDebugInfo
  announcement?: ServiceInteractionDebug
  ranking?: ServiceInteractionDebug
}

interface ServiceInteractionDebug {
  status: string
  message: string
  updatedAt: string
}

/**
 * 攻击者统计类型
 */
interface AttackerStats {
  id: string
  name: string
  totalDamage: number
  dps: number
  percent: number
  skills: SkillStats[]
  status?: string  // 状态: active(战斗中), idle(空闲)
}

interface SkillStats {
  skillId: number
  skillName?: string
  totalDamage: number
  hitCount: number
  critCount: number
  avgDamage: number
  minDamage: number
  maxDamage: number
  critMinDamage?: number
  critMaxDamage?: number
  percent: number
}

/**
 * 受到伤害统计类型
 */
interface TakenStats {
  id: string
  name: string
  totalDamage: number
  dps: number        // 每秒受到伤害
  duration: number   // 存活时间（秒）
  attackers: AttackerDetail[]
  status?: string    // 状态: active(战斗中), idle(空闲), dead(死亡)
  appearedAt?: number
  endedAt?: number
  buffCoverage?: PlayerBuffCoverage[]
  targetBuffCoverage?: PlayerBuffCoverage
}

interface BuffDetailValue {
  type: string
  value: string
}

interface BuffCoverageSegment {
  startedAt: number
  endedAt: number
  startOffset: number
  endOffset: number
  activeSeconds: number
  strength?: number
  rawDetail?: string
  details?: Record<string, BuffDetailValue>
}

interface BuffCoverage {
  conditionId: number
  conditionName: string
  iconId?: number
  activeSeconds: number
  coveragePercent: number
  strengthField?: string
  averageStrength?: number
  minStrength?: number
  maxStrength?: number
  segments?: BuffCoverageSegment[]
}

interface PlayerBuffCoverage {
  playerId: string
  playerName: string
  isSelf: boolean
  battleSeconds?: number
  buffs: BuffCoverage[]
}

interface SkillHitRecord {
  seq?: number
  damage: number
  rawDamage?: number
  overflowDamage?: number
  adjusted?: boolean
  lockTriggered?: boolean
  lockThreshold?: number
  isCritical: boolean
  timestamp: number
}

interface HistorySkillDetail extends SkillStats {
  hitRecords?: SkillHitRecord[]
}

interface HistoryAttacker extends AttackerDetail {
  isPC?: boolean
  skillsDetail?: HistorySkillDetail[]
  appearedAt?: number
  lastHit?: number
}

interface BossHPHistoryItem {
  entityId: string
  history: BossHPRecord[]
}

interface HistoryTarget extends Omit<TakenStats, 'attackers'> {
  targetId?: string
  targetName?: string
  cleanedAt?: number
  appearedAt?: number
  deathTime?: number
  bossHP?: BossHPExport
  attackers: HistoryAttacker[]
}

interface HistoryFileData {
  targets: HistoryTarget[]
}

interface AttackerDetail {
  id: string
  name: string
  totalDamage: number
  dps: number        // 该攻击者对该目标的DPS
  percent: number
  skills?: SkillStats[]
  status?: string    // 状态: active(战斗中), idle(空闲)
}

/**
 * 图表数据类型
 */
interface ChartSeries {
  id: string
  name: string
  data: ChartPoint[]
}

interface ChartPoint {
  time: number
  damage: number
}

/**
 * 事件日志类型
 */
interface EventLog {
  type: string
  at: number
  entityId?: string
  entityName?: string
  targetId?: string
  targetName?: string
  targetRaceId?: number
  targetRaceName?: string
  targetIsPC?: boolean
  skillId?: number
  skillName?: string
  damage?: number
  isCritical?: boolean
  isPC?: boolean
  raceName?: string
  raceId?: number
  conditionName?: string
  conditionId?: number
  isEnable?: boolean
  attackerId?: string
  attackerName?: string
}

/**
 * 实体信息类型
 */
interface EntityInfo {
  id: string
  name: string
  raceId: number
  isSelf?: boolean          // 是否为玩家自身
  conditions?: number[]
  conditionNames?: string[]
  skinColor?: number        // 肤色
  eyeType?: number          // 眼睛类型
  leftEyeColor?: number     // 左眼颜色
  rightEyeColor?: number    // 右眼颜色
  mouthType?: number        // 嘴巴类型
  height?: number           // 身高
  weight?: number           // 体重
  upper?: number            // 上身体型
  lower?: number            // 下身体型
  combatPower?: number      // 战斗力
  titleId?: number          // 主称号ID
  subTitleId?: number       // 副称号ID
  styleTitleId?: number     // 风格主称号ID
  styleSubTitleId?: number  // 风格副称号ID
  guildName?: string        // 公会名称
  ownerId?: number          // 主人ID（宠物/傀儡）
  hp?: number
  maxHp?: number
  mp?: number
  maxMp?: number
  stamina?: number
  maxStamina?: number
  equipments?: EquipmentInfo[]
  lastSeenAt?: number
}

interface SelfEquipmentSlot {
  pocketType: number
  slotLabel: string
  itemId?: number
  instanceId?: number
  name?: string
  durabilityValue?: number
  durabilityMax?: number
  durabilityRaw?: number
  previousValue?: number
  durabilityDelta?: number
  updatedAt?: number
  durabilityHistory?: Array<{ at: number; value: number; raw: number }>
}

interface SelfEquipmentState {
  ready: boolean
  character?: string
  capturedAt?: number
  slots: SelfEquipmentSlot[]
}

interface EquipmentInfo {
  pocketType: number
  itemId: number
  instanceId?: number
  name?: string
  description?: string
  icon?: string
  color1?: number
  color2?: number
  color3?: number
  color4?: number
  color5?: number
  color6?: number
  color7?: number
  amount?: number
  detailAvailable?: boolean
  durabilityValue?: number
  durabilityMax?: number
  durabilityRaw?: number
  previousDurability?: number
  durabilityDelta?: number
  durabilityHistory?: Array<{ at: number; value: number; raw: number }>
  detailCapturedAt?: number
  quality?: number
  repairCount?: number
  repairBaseValue?: number
  maxWear?: number
  makerName?: string
  defense?: number
  protection?: number
  magicDefense?: number
  magicProtection?: number
  attackMin?: number
  upgradeEntries?: string[]
  specialEntries?: string[]
  statEntries?: string[]
  enchantEntries?: string[]
  reforgeEntries?: string[]
  egoEntries?: string[]
  rawAttributes?: string
}

/**
 * 玩家自身信息类型
 */
interface SelfInfo {
  id: string
  name: string
}

/**
 * 生物信息类型
 */
interface CreatureInfo {
  id: string
  name: string
  raceId: number
  raceName?: string
  isPC: boolean
  isAlive: boolean
}

/**
 * 当前地下城信息类型
 */
interface DungeonInfo {
  instanceId: number
  dungeonName: string
  dungeonId: number
  seed: number
  difficulty: number
  floorCount: number
  floorLayout: number[]
  enteredAt: number
  completedAt: number
  isCompleted: boolean
}

/**
 * 当前地图信息类型
 */
interface CurrentMapInfo {
  mapId: number
  mapName: string    // 区
  localName: string  // 城
}

/**
 * 玩家自身信息类型
 */
interface SelfInfo {
  id: string
  name: string
}

/**
 * 背包信息类型
 */
interface InventoryRow {
  itemId: number
  name: string
  enchantName?: string
  amount: number
  pocketType: number
  holderId: string
  holderType: 'character' | 'pet' | 'account'
  holderName: string
  ownerCharacterId?: string
  ownerCharacterName?: string
  scannedById?: string
  scannedByName?: string
  container: 'backpack' | 'bank' | 'gacha' | 'dressing' | 'cash' | 'currency' | 'moonlight' | 'farm'
  subLocation?: string
  updatedAt: number
}

interface TowerCard {
  id: number
  name: string
  grade: string
  gradeLabel: string
  group: string
  job: string
  jobLabel: string
  attr: string
  attrLabel: string
  slot: string
  slotLabel: string
  bonus: number
  effective: number
  timeReduceSeconds: number
  count: number
  tiredness: number
  shields: number
  owned: boolean
}

interface TowerState {
  synced: boolean
  updatedAt: number
  currentFloor: number
  highestCleared: number
  challenges: number
  remaining: number
  challengeLimit: number
  ownedSpecies: number
  ownedCopies: number
  hasTeam: boolean
  team: number[]
  cards: TowerCard[]
}

interface TowerTeamCard {
  id: number
  name: string
  grade: string
  gradeLabel: string
  slot: string
  slotLabel: string
  jobLabel: string
  attr: string
  attrLabel: string
  group: string
  tiredness: number
  shields: number
  bonus: number
  effective: number
  timeReduceSeconds: number
  count: number
}

interface TowerTeam {
  winRate: number
  timeReduceSeconds: number
  cards: TowerTeamCard[]
  base: number
  cardsBonus: number
  group: number
  job: number
  weak: number
  resist: number
  position: number
  positionFull: number
}

interface TowerRecommendation {
  floor: number
  boss: boolean
  baseRate: number
  baseTimeSeconds: number
  bufPoint: number
  resist: string
  resistLabel: string
  penalty: number
  weak: string
  weakLabel: string
  weakBonus: number
  teams: TowerTeam[]
  current?: TowerTeam | null
  ownedSpecies: number
}

interface InventoryHolder {
  id: string
  type: 'character' | 'pet' | 'account'
  name: string
  ownerCharacterId?: string
  ownerCharacterName?: string
  updatedAt: number
}

interface InventoryState {
  databasePath: string
  rows: InventoryRow[]
  holders: InventoryHolder[]
}

/**
 * 玩家时间轴类型
 */
interface PlayerTimeline {
  playerId: string
  playerName: string
  startTime: number
  endTime: number
  events: EventLog[]
}

interface BuffInfo {
  ccId: number
  buffName: string
}

interface BuffDisplayInfo {
  ccId: number
  buffName: string
  soundEnabled: boolean
  isActive: boolean
  entityId: number
  entityName: string
  remainingTime: number
  totalTime: number
  notifyThreshold: number
  willNotify: boolean
}

interface ActiveBuffTimerInfo {
  ccId: number
  buffName: string
  entityId: number
  entityName: string
  remainingTime: number
  totalTime: number
  notifyAt: number
  willNotify: boolean
}

interface FarmPlotState {
  index: number
  kind: string
  label: string
  unlocked: boolean
  entityId?: string
  planted: boolean
  itemId?: number
  cropName?: string
  phase?: string
  support: number
  quality: string
  special: boolean
  fertility: boolean
  startedAt?: number
  readyAt?: number
  totalSeconds?: number
  remainingSeconds?: number
  progress: number
  ready: boolean
}

interface FarmState {
  enabled: boolean
  readyNotificationEnabled: boolean
  specialNotificationEnabled: boolean
  fertility: number
  fertilityMax: number
  fertilityKnown: boolean
  energy: number
  energyMax: number
  energyKnown: boolean
  synced: boolean
  updatedAt: number
  accountId: string
  coinsSpent: number
  energySpent: number
  todayCoinsSpent: number
  todayEnergySpent: number
  todayLifeCoinsAdded: number
  todayLifeCoinsSpent: number
  lifeCoinsAdded: number
  lifeCoinsSpent: number
  lifeCoinsBalance: number
  lifeCoinsKnown: boolean
  cropCounts: Record<string, number>
  todayCropCounts: Record<string, number>
  yesterdayCropCounts: Record<string, number>
  dailyTrend: FarmDailyUsage[]
  plots: FarmPlotState[]
}

interface FarmDailyUsage {
  date: string
  coinsSpent: number
  energySpent: number
  cropCounts: Record<string, number>
  lifeCoinsAdded: number
  lifeCoinsSpent: number
  lifeCoinsBalance: number
}

interface FarmRecommendationAmount {
  itemId: number
  name: string
  count: number
  plotKind?: 'field' | 'redPear' | 'rubber' | 'spider' | 'quartz'
  factory?: 'abundant' | 'gentle' | 'delicate' | 'shining'
}

interface FarmStorageItem {
  itemId: number
  name: string
  count: number
  quality: 'normal' | 'advanced' | 'highest' | 'none'
  category: 'crop' | 'product' | 'upgrade'
  icon: string
}

interface FarmOrderRecommendation {
  rank: number
  dbKey: number
  name: string
  remainingDeliveries: number
  maximumDeliveries: number
  coinReward: number
  coinRewardMin: number
  coinRewardMax: number
  keyReward: number
  keyRewardMin: number
  keyRewardMax: number
  materialRewards?: Record<string, number>
  materialRewardMin: number
  materialRewardMax: number
  refreshRecommended: boolean
  materialSufficient: boolean
  requiresCrafting: boolean
  requiresPlanting: boolean
  deliveryStatus?: 'delivering' | 'completed'
  deliveryRemainingSeconds?: number
  estimatedSeconds: number
  deliverySeconds: number
  targetPerHour: number
  eligible: boolean
  warnings?: string[]
  missingRecipes?: string[]
  suggestedCrops?: FarmRecommendationAmount[]
  suggestedProductions?: FarmRecommendationAmount[]
}

interface FarmRecommendationState {
  goal: 'keys' | 'coins'
  useNormalMaterials: boolean
  useAdvancedMaterials: boolean
  useHighestMaterials: boolean
  useNoMaterials: boolean
  dataReady: boolean
  ordersSynced: boolean
  inventorySynced: boolean
  recipesSynced: boolean
  syncedAt?: number
  storageLevel: number
  storageUsed: number
  storageCapacity: number
  storageItems: FarmStorageItem[]
  captureEnabled: boolean
  captureFile?: string
  statusMessage: string
  plantingSuggestions: FarmRecommendationAmount[]
  plantingProductions: FarmRecommendationAmount[]
  plantingReferenceCount: number
  recommendations: FarmOrderRecommendation[]
}

interface BossHPRecord {
  entityId: string
  raceId: number
  currentHp: number
  maxHp: number
  percent: number
  hptimestamp: number
  damageSeq?: number
  threshold?: number
  locked?: boolean
}

interface BossHPExport {
  entityId: string
  raceId: number
  maxHp: number
  history: BossHPRecord[]
}

interface TargetBattleReport extends TakenStats {
  rawDamage: number
  overflowDamage: number
  bossHp?: BossHPExport
  lockEvents: EventLog[]
}

interface BattleUploadSummary {
  targetName: string
  participantCount: number
  effectiveDamage: number
  rawDamage: number
  overflowDamage: number
}

interface UploadSettings {
  enabled: boolean
  endpoint: string
  endpointReady: boolean
  dungeonKeyword: string
  secretReady: boolean
}

interface DPSRefreshSettings {
  backendIntervalMs: number
  frontendIntervalMs: number
}

interface OBSOverlaySettings {
  enabled: boolean
  maxVisible: number
  layout: string
  alignX: string
  alignY: string
  lifetimeSec: number
  url: string
  running: boolean
  error: string
}

interface RankingParticipation {
  available: boolean
  playerReady: boolean
  playerName: string
  serverId: string
  mode: RankingMode
  participating: boolean
  updatedAt: string
}

type RankingMode = 'none' | 'anonymous' | 'public'

interface ServerAnnouncement {
  available: boolean
  found: boolean
  timestamp: number
  title: string
  html: string
}

interface BattleReportPayload {
  generatedAt: number
  target?: TargetBattleReport
  otherTargets: TakenStats[]
  currentMap?: CurrentMapInfo | null
  currentDungeon?: DungeonInfo | null
  uploadSummary: BattleUploadSummary
}
