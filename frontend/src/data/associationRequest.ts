import { addBarterMaterialBagContents } from './barter'

export type AssociationNpc = 'tyrone' | 'folla'
export type AssociationGrade = 'A' | 'B' | 'C'

export interface AssociationRequest {
  id: string
  npc: AssociationNpc
  grade: AssociationGrade
  name: string
  itemIds: number[]
  amount: number
  /** 硬币相同时，优先建议成本更低的委托。 */
  cost: number
  crafted?: boolean
}

export const ASSOCIATION_NPCS: Record<AssociationNpc, string> = {
  tyrone: '泰伦',
  folla: '波拉',
}

export const ASSOCIATION_WEEKLY_LIMIT = 20

/** 卢娜萨第1赛季，国服实测。客户端拆包没有委托脚本。 */
export const ASSOCIATION_GRADE_REWARD: Record<AssociationGrade, { coins: number; exp: number }> = {
  A: { coins: 1300, exp: 150 },
  B: { coins: 900, exp: 100 },
  C: { coins: 600, exp: 50 },
}

export const ASSOCIATION_REQUESTS: AssociationRequest[] = [
  { id: 'tyrone-a-iron-ore', npc: 'tyrone', grade: 'A', name: '铁矿石', itemIds: [64002, 64020], amount: 60, cost: 19800 },
  { id: 'tyrone-a-copper-ore', npc: 'tyrone', grade: 'A', name: '铜矿石', itemIds: [64004, 64021], amount: 20, cost: 17400 },
  { id: 'tyrone-a-sulfur', npc: 'tyrone', grade: 'A', name: '硫磺', itemIds: [64053], amount: 60, cost: 3000 },
  { id: 'tyrone-a-flint', npc: 'tyrone', grade: 'A', name: '火石', itemIds: [64052], amount: 40, cost: 48000 },
  { id: 'tyrone-a-shyllien', npc: 'tyrone', grade: 'A', name: '希里安结晶', itemIds: [67200], amount: 100, cost: 55000 },
  { id: 'tyrone-a-hillwen', npc: 'tyrone', grade: 'A', name: '希尔文矿石碎片', itemIds: [67100], amount: 100, cost: 51800 },
  { id: 'tyrone-a-brifne', npc: 'tyrone', grade: 'A', name: '泊利内鲤鱼', itemIds: [50159], amount: 10, cost: 26990 },
  { id: 'tyrone-a-mushroom', npc: 'tyrone', grade: 'A', name: '蜜环菌蘑', itemIds: [50276], amount: 50, cost: 33950 },
  { id: 'folla-a-iron', npc: 'folla', grade: 'A', name: '铁块', itemIds: [64001], amount: 50, cost: 25000 },
  { id: 'folla-a-copper', npc: 'folla', grade: 'A', name: '铜块', itemIds: [64003], amount: 50, cost: 67500 },
  { id: 'folla-a-hoe', npc: 'folla', grade: 'A', name: '除草锄', itemIds: [40027], amount: 1, cost: 18000, crafted: true },
  { id: 'folla-a-bow', npc: 'folla', grade: 'A', name: '短弓', itemIds: [40003], amount: 1, cost: 900, crafted: true },
  { id: 'folla-a-mutant', npc: 'folla', grade: 'A', name: '突变体', itemIds: [67213], amount: 10, cost: 1088770, crafted: true },
  { id: 'folla-a-gear', npc: 'folla', grade: 'A', name: '自旋齿轮', itemIds: [67111], amount: 10, cost: 149000, crafted: true },
  { id: 'folla-a-hadar', npc: 'folla', grade: 'A', name: '半人马座贝塔结晶', itemIds: [5100254], amount: 5, cost: 90000, crafted: true },
  { id: 'folla-a-polaris', npc: 'folla', grade: 'A', name: '小熊座阿尔法结晶', itemIds: [5100252], amount: 5, cost: 24000, crafted: true },

  { id: 'tyrone-b-wool', npc: 'tyrone', grade: 'B', name: '羊毛', itemIds: [60009], amount: 100, cost: 8000 },
  { id: 'tyrone-b-milk', npc: 'tyrone', grade: 'B', name: '牛奶', itemIds: [50021], amount: 10, cost: 6500 },
  { id: 'tyrone-b-water', npc: 'tyrone', grade: 'B', name: '装有水的瓶子', itemIds: [50118], amount: 15, cost: 11655 },
  { id: 'tyrone-b-iron-frag', npc: 'tyrone', grade: 'B', name: '铁矿石碎片', itemIds: [64036], amount: 80, cost: 22400 },
  { id: 'tyrone-b-copper-frag', npc: 'tyrone', grade: 'B', name: '铜矿石碎片', itemIds: [64037], amount: 35, cost: 13650 },
  { id: 'tyrone-b-stained', npc: 'tyrone', grade: 'B', name: '斑驳的希里安结晶', itemIds: [95309], amount: 40, cost: 16800 },
  { id: 'tyrone-b-soft', npc: 'tyrone', grade: 'B', name: '软化的希尔文矿石碎片', itemIds: [95310], amount: 40, cost: 19560 },
  { id: 'tyrone-b-carp', npc: 'tyrone', grade: 'B', name: '雪银鱼', itemIds: [50158], amount: 40, cost: 51960 },
  { id: 'folla-b-gloves', npc: 'folla', grade: 'B', name: '科尔医生手套', itemIds: [16011], amount: 1, cost: 20000000, crafted: true },
  { id: 'folla-b-average-wood', npc: 'folla', grade: 'B', name: '中级木柴', itemIds: [63219], amount: 30, cost: 12000, crafted: true },
  { id: 'folla-b-fine-wood', npc: 'folla', grade: 'B', name: '高级木柴', itemIds: [63220], amount: 20, cost: 30000, crafted: true },
  { id: 'folla-b-powder', npc: 'folla', grade: 'B', name: '神秘的药草粉尘', itemIds: [67207], amount: 20, cost: 19980, crafted: true },
  { id: 'folla-b-spanner', npc: 'folla', grade: 'B', name: '扳手', itemIds: [67106], amount: 1, cost: 3000, crafted: true },
  { id: 'folla-b-hp', npc: 'folla', grade: 'B', name: '生命药水 300 点', itemIds: [51005], amount: 30, cost: 40000, crafted: true },
  { id: 'folla-b-mp', npc: 'folla', grade: 'B', name: '魔法药水 300 点', itemIds: [51010], amount: 30, cost: 40000, crafted: true },
  { id: 'folla-b-sp', npc: 'folla', grade: 'B', name: '体力药水 300 点', itemIds: [51015], amount: 30, cost: 40000, crafted: true },

  { id: 'tyrone-c-base', npc: 'tyrone', grade: 'C', name: '基础药草', itemIds: [51104], amount: 30, cost: 2940 },
  { id: 'tyrone-c-bloody', npc: 'tyrone', grade: 'C', name: '血红药草', itemIds: [51101], amount: 30, cost: 10500 },
  { id: 'tyrone-c-mana', npc: 'tyrone', grade: 'C', name: '魔法药草', itemIds: [51102], amount: 30, cost: 7440 },
  { id: 'tyrone-c-wood', npc: 'tyrone', grade: 'C', name: '木柴', itemIds: [63002], amount: 30, cost: 5040 },
  { id: 'tyrone-c-barley', npc: 'tyrone', grade: 'C', name: '大麦', itemIds: [52028], amount: 30, cost: 2970 },
  { id: 'tyrone-c-wheat', npc: 'tyrone', grade: 'C', name: '小麦', itemIds: [52027], amount: 30, cost: 900 },
  { id: 'tyrone-c-corn', npc: 'tyrone', grade: 'C', name: '玉米', itemIds: [52029], amount: 25, cost: 19975 },
  { id: 'tyrone-c-potato', npc: 'tyrone', grade: 'C', name: '土豆', itemIds: [50010], amount: 25, cost: 6250 },
  { id: 'folla-c-cheap-strap', npc: 'folla', grade: 'C', name: '廉价皮带', itemIds: [60027], amount: 50, cost: 1500, crafted: true },
  { id: 'folla-c-common-strap', npc: 'folla', grade: 'C', name: '普通皮带', itemIds: [60028], amount: 50, cost: 2500, crafted: true },
  { id: 'folla-c-cheap-silk', npc: 'folla', grade: 'C', name: '廉价丝绸', itemIds: [60011], amount: 50, cost: 399800, crafted: true },
  { id: 'folla-c-common-silk', npc: 'folla', grade: 'C', name: '普通丝绸', itemIds: [60012], amount: 50, cost: 275000, crafted: true },
  { id: 'folla-c-cheap-cloth', npc: 'folla', grade: 'C', name: '廉价布料', itemIds: [60019], amount: 50, cost: 49500, crafted: true },
  { id: 'folla-c-common-cloth', npc: 'folla', grade: 'C', name: '普通布料', itemIds: [60020], amount: 50, cost: 150000, crafted: true },
  { id: 'folla-c-shyllien', npc: 'folla', grade: 'C', name: '希里安', itemIds: [67201], amount: 50, cost: 93900, crafted: true },
  { id: 'folla-c-hillwen', npc: 'folla', grade: 'C', name: '希尔文', itemIds: [67101], amount: 50, cost: 70000, crafted: true },
]

export interface AssociationRequestRow extends AssociationRequest {
  have: number
  ready: boolean
  coins: number
  exp: number
}

export interface AssociationPlan {
  rows: AssociationRequestRow[]
  chosen: AssociationRequestRow[]
  readyCount: number
  readyCoins: number
  readyExp: number
  planCoins: number
  planExp: number
}

// R148 羊毛 60009 的 sac_item。包裹堆叠数就是袋里的羊毛数。
// 2028 羊毛包，90200 巨大的羊毛包裹，2110 羊驼羊毛包裹，5110010 结实的羊毛袋，5110027 羊驼羊毛结实袋。
const WOOL_BAGS = [2028, 90200, 2110, 5110010, 5110027] as const

function withMaterialBags(counts: Map<number, number>): Map<number, number> {
  const result = addBarterMaterialBagContents(counts)
  const baggedWool = WOOL_BAGS.reduce((sum, bagId) => sum + (counts.get(bagId) || 0), 0)
  if (baggedWool > 0) result.set(60009, (result.get(60009) || 0) + baggedWool)
  return result
}

function ownedCount(itemIds: number[], counts: Map<number, number>): number {
  return itemIds.reduce((sum, itemId) => sum + (counts.get(itemId) || 0), 0)
}

function rank(row: AssociationRequestRow): number {
  return row.ready ? 0 : 1
}

/** 先交背包里已经够的，再按硬币从高到低，凑满每周 20 个。 */
export function planAssociationRequests(counts: Map<number, number>): AssociationPlan {
  const available = withMaterialBags(counts)
  const rows = ASSOCIATION_REQUESTS.map(request => {
    const have = ownedCount(request.itemIds, available)
    const reward = ASSOCIATION_GRADE_REWARD[request.grade]
    return { ...request, have, ready: have >= request.amount, coins: reward.coins, exp: reward.exp }
  })
  const ranked = [...rows].sort((a, b) => {
    const readyOrder = rank(a) - rank(b)
    if (readyOrder !== 0) return readyOrder
    if (a.coins !== b.coins) return b.coins - a.coins
    const ratioA = a.have / a.amount
    const ratioB = b.have / b.amount
    if (ratioA !== ratioB) return ratioB - ratioA
    if (a.cost !== b.cost) return a.cost - b.cost
    return a.id < b.id ? -1 : 1
  })
  const chosenIds = new Set(ranked.slice(0, ASSOCIATION_WEEKLY_LIMIT).map(row => row.id))
  const chosen = rows
    .filter(row => chosenIds.has(row.id))
    .sort((a, b) => {
      if (a.grade !== b.grade) return a.grade < b.grade ? -1 : 1
      if (a.ready !== b.ready) return a.ready ? -1 : 1
      return a.cost - b.cost
    })
  const ready = chosen.filter(row => row.ready)
  return {
    rows,
    chosen,
    readyCount: ready.length,
    readyCoins: ready.reduce((sum, row) => sum + row.coins, 0),
    readyExp: ready.reduce((sum, row) => sum + row.exp, 0),
    planCoins: chosen.reduce((sum, row) => sum + row.coins, 0),
    planExp: chosen.reduce((sum, row) => sum + row.exp, 0),
  }
}
