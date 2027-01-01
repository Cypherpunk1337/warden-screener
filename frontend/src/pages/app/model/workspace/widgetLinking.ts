import type { WidgetInstance, WidgetType } from '../useWorkspaces'

const MASTER_TYPES = new Set<WidgetType>(['chart', 'twap_symbol', 'symbol_list', 'trades_tape', 'event_feed', 'order_book'])
const FOLLOWER_TYPES = new Set<WidgetType>(['chart', 'twap_symbol', 'trades_tape', 'event_feed', 'order_book'])

export const canBeMaster = (type: WidgetType): boolean => MASTER_TYPES.has(type)
export const canBeFollower = (type: WidgetType): boolean => FOLLOWER_TYPES.has(type)

export const getWidgetOutput = (w: WidgetInstance): string | null => {
  if (w.type === 'symbol_list') {
    const sel = w.config?.selectedBaseAsset
    return typeof sel === 'string' && sel.length > 0 ? sel : null
  }
  if (w.type === 'chart' || w.type === 'twap_symbol' || w.type === 'trades_tape' || w.type === 'event_feed' || w.type === 'order_book') {
    const ba = w.config?.baseAsset
    return typeof ba === 'string' && ba.length > 0 ? ba : null
  }
  return null
}

const followsTransitively = (
  byId: Map<string, WidgetInstance>,
  startId: string,
  targetId: string,
): boolean => {
  const seen = new Set<string>()
  let cur = byId.get(startId)
  while (cur && cur.linkedTo) {
    if (cur.linkedTo === targetId) return true
    if (seen.has(cur.id)) break
    seen.add(cur.id)
    cur = byId.get(cur.linkedTo)
  }
  return false
}

export const linkCandidateIds = (layout: WidgetInstance[], followerId: string): string[] => {
  const follower = layout.find((w) => w.id === followerId)
  if (!follower || !canBeFollower(follower.type)) return []
  const byId = new Map(layout.map((w) => [w.id, w]))
  return layout
    .filter(
      (w) =>
        w.id !== followerId
        && canBeMaster(w.type)
        && !followsTransitively(byId, w.id, followerId),
    )
    .map((w) => w.id)
}

export const propagateSymbol = (
  layout: WidgetInstance[],
  masterId: string,
  baseAsset: string,
): WidgetInstance[] => {
  const visited = new Set<string>([masterId])
  const toUpdate = new Set<string>()
  const queue: string[] = [masterId]
  while (queue.length > 0) {
    const current = queue.shift() as string
    for (const w of layout) {
      if (w.linkedTo !== current) continue
      if (!canBeFollower(w.type)) continue
      if (visited.has(w.id)) continue
      visited.add(w.id)
      toUpdate.add(w.id)
      queue.push(w.id)
    }
  }
  if (toUpdate.size === 0) return layout
  return layout.map((w) =>
    toUpdate.has(w.id) ? { ...w, config: { ...w.config, baseAsset } } : w,
  )
}

export const applyLink = (
  layout: WidgetInstance[],
  followerId: string,
  masterId: string,
): WidgetInstance[] => {
  const master = layout.find((w) => w.id === masterId)
  const masterOutput = master ? getWidgetOutput(master) : null
  const next = layout.map((w) => {
    if (w.id !== followerId) return w
    const linked: WidgetInstance = { ...w, linkedTo: masterId }
    if (masterOutput) linked.config = { ...w.config, baseAsset: masterOutput }
    return linked
  })
  return masterOutput ? propagateSymbol(next, followerId, masterOutput) : next
}

export const clearLink = (layout: WidgetInstance[], followerId: string): WidgetInstance[] =>
  layout.map((w) => (w.id === followerId ? { ...w, linkedTo: null } : w))
