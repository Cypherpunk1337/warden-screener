import { ref } from 'vue'
import { apiClient } from '@/shared/api/client'
import { ApiClientError } from '@/shared/api/http-client'
import type { SettingsDrawingItem } from '@/shared/api/types'
import {
  claimLegacyImport,
  currentSettingsGeneration,
  currentSettingsUser,
  lastSettingsUser,
  onDrawingsChanged,
  onSettingsFlush,
  onSettingsHydrated,
  settingsClientId,
} from '@/shared/settings'
import { mergeMarketDrawings, stableStringify } from './drawingMerge'
import type { ChartDrawing } from './drawings'

const STORAGE_KEY = 'chart-drawings'
const OWNER_KEY = 'chart-drawings-owner'
const QUEUE_PREFIX = 'settings:v1:drawings-queue:'
const IMPORTED_KEY = 'settings:v1:drawings-imported'
const FINGERPRINT_KEY = 'settings:v1:drawings-fp'
const SYNC_DELAY_MS = 800
const RETRY_DELAY_MS = 5_000
const PATCH_CHUNK_SIZE = 200
const FINAL_ERROR_STATUSES = new Set([400, 403, 413, 422])

type DrawingPatch = Record<string, { market: string; data: ChartDrawing } | null>
type MarketBase = Map<string, string>
type Fingerprints = Record<string, Record<string, string>>

const revisions = ref<Record<string, number>>({})
let revisionCounter = 0

export const drawingsRevision = (key: string): number => revisions.value[key] ?? 0

const isValidDrawing = (item: unknown): item is ChartDrawing => {
  if (!item || typeof item !== 'object') return false
  const d = item as Record<string, unknown>
  if (typeof d.id !== 'string' || !d.id) return false
  if (d.type === 'horizontal_level') {
    return typeof d.startTime === 'number' && typeof d.price === 'number'
  }
  if (d.type === 'trend_line') {
    return typeof d.startTime === 'number' && typeof d.endTime === 'number'
      && typeof d.startPrice === 'number' && typeof d.endPrice === 'number'
  }
  return false
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const readKey = (key: string): string | null => {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

const writeKey = (key: string, value: string): boolean => {
  try {
    localStorage.setItem(key, value)
    return true
  } catch {
    return false
  }
}

const removeKey = (key: string): void => {
  try {
    localStorage.removeItem(key)
  } catch {
    return
  }
}

const parseJson = (raw: string | null): unknown => {
  if (raw === null) return undefined
  try {
    return JSON.parse(raw) as unknown
  } catch {
    return undefined
  }
}

const validList = (items: unknown): ChartDrawing[] => (Array.isArray(items) ? items.filter(isValidDrawing) : [])

const readLegacyAll = (): Record<string, ChartDrawing[]> => {
  const parsed = parseJson(readKey(STORAGE_KEY))
  const result: Record<string, ChartDrawing[]> = {}
  if (!isRecord(parsed)) return result
  for (const [key, items] of Object.entries(parsed)) {
    const valid = validList(items)
    if (valid.length > 0) result[key] = valid
  }
  return result
}

const hashText = (text: string): string => {
  let h = 5381
  for (let i = 0; i < text.length; i += 1) h = ((h * 33) ^ text.charCodeAt(i)) >>> 0
  return h.toString(36)
}

const idHashes = (list: ChartDrawing[]): Record<string, string> => {
  const out: Record<string, string> = {}
  for (const drawing of list) out[drawing.id] = hashText(stableStringify(drawing))
  return out
}

const readFingerprints = (): Fingerprints | null => {
  const parsed = parseJson(readKey(FINGERPRINT_KEY))
  if (!isRecord(parsed)) return null
  const out: Fingerprints = {}
  for (const [market, value] of Object.entries(parsed)) {
    if (!isRecord(value)) continue
    const hashes: Record<string, string> = {}
    for (const [id, hash] of Object.entries(value)) {
      if (typeof hash === 'string') hashes[id] = hash
    }
    out[market] = hashes
  }
  return out
}

const legacyBelongsTo = (uid: string | null): boolean => {
  const owner = readKey(OWNER_KEY)
  return owner === null || owner === uid
}

const baseOfList = (list: readonly ChartDrawing[] | undefined): MarketBase =>
  new Map((list ?? []).map((drawing) => [drawing.id, stableStringify(drawing)]))

const listJson = (list: readonly ChartDrawing[] | undefined): string => stableStringify(list ?? [])

const queuePrefix = (uid: string): string => `${QUEUE_PREFIX}${uid}:`

const queueKey = (uid: string, market: string): string => `${queuePrefix(uid)}${settingsClientId}:${market}`

interface QueueEntry {
  key: string
  raw: string
  tab: string
  market: string
  local: ChartDrawing[]
  base: MarketBase
}

const readQueues = (uid: string): QueueEntry[] => {
  const prefix = queuePrefix(uid)
  const keys: string[] = []
  try {
    for (let i = 0; i < localStorage.length; i += 1) {
      const key = localStorage.key(i)
      if (key?.startsWith(prefix)) keys.push(key)
    }
  } catch {
    return []
  }
  const out: QueueEntry[] = []
  for (const key of keys) {
    const rest = key.slice(prefix.length)
    const split = rest.indexOf(':')
    const raw = readKey(key)
    const parsed = parseJson(raw)
    if (split <= 0 || raw === null || !isRecord(parsed) || !isRecord(parsed.base)) continue
    const base: MarketBase = new Map()
    for (const [id, json] of Object.entries(parsed.base)) {
      if (typeof json === 'string') base.set(id, json)
    }
    out.push({ key, raw, tab: rest.slice(0, split), market: rest.slice(split + 1), local: validList(parsed.local), base })
  }
  return out
}

const legacyOwner = readKey(OWNER_KEY)
const initialUser = lastSettingsUser()

let dataOwner: string | null = legacyBelongsTo(initialUser) ? (legacyOwner ?? initialUser) : null
let all: Record<string, ChartDrawing[]> = dataOwner !== null || legacyOwner === null ? readLegacyAll() : {}
const known = new Map<string, { market: string; json: string }>()
const pending = new Map<string, MarketBase>()
const ackedAt = new Map<string, number>()
let ackSeq = 0
let mirrorAllowed = false
let serverReady = false
let reconciled = false
let remoteDuringHydration = false
let syncTimer: ReturnType<typeof setTimeout> | null = null
let syncInflight: Promise<void> | null = null
let syncSeq = 0

const setMarket = (market: string, list: ChartDrawing[]): void => {
  if (list.length > 0) all[market] = list
  else delete all[market]
}

const bump = (keys: Iterable<string>): void => {
  const next = { ...revisions.value }
  for (const key of keys) {
    revisionCounter += 1
    next[key] = revisionCounter
  }
  revisions.value = next
}

const persistPending = (uid: string, market: string): void => {
  const base = pending.get(market)
  if (!base) return
  writeKey(queueKey(uid, market), JSON.stringify({ local: all[market] ?? [], base: Object.fromEntries(base) }))
}

const dropPending = (uid: string, market: string): void => {
  pending.delete(market)
  removeKey(queueKey(uid, market))
}

const mirror = (markets: Iterable<string> | null): void => {
  const uid = currentSettingsUser()
  if (!uid || !reconciled || !mirrorAllowed) return
  const previous = readFingerprints()
  const partial = markets !== null && previous !== null && readKey(OWNER_KEY) === uid
  const blob = partial ? readLegacyAll() : {}
  const fingerprints = partial ? previous : {}
  for (const market of partial ? markets : Object.keys(all)) {
    const list = all[market]
    if (list && list.length > 0) {
      blob[market] = list
      fingerprints[market] = idHashes(list)
    } else {
      delete blob[market]
      delete fingerprints[market]
    }
  }
  if (!writeKey(STORAGE_KEY, JSON.stringify(blob))) {
    removeKey(FINGERPRINT_KEY)
    return
  }
  writeKey(OWNER_KEY, uid)
  if (!writeKey(FINGERPRINT_KEY, JSON.stringify(fingerprints))) removeKey(FINGERPRINT_KEY)
}

const rollbackItems = (uid: string): DrawingPatch => {
  const items: DrawingPatch = {}
  const fingerprints = readFingerprints()
  if (fingerprints === null || readKey(OWNER_KEY) !== uid) return items
  const legacy = readLegacyAll()
  const legacyIds = new Set<string>()
  for (const list of Object.values(legacy)) {
    for (const drawing of list) legacyIds.add(drawing.id)
  }
  for (const market of new Set([...Object.keys(legacy), ...Object.keys(fingerprints)])) {
    const before = fingerprints[market] ?? {}
    for (const drawing of legacy[market] ?? []) {
      if (before[drawing.id] !== hashText(stableStringify(drawing))) items[drawing.id] = { market, data: drawing }
    }
    for (const id of Object.keys(before)) {
      if (!legacyIds.has(id)) items[id] = null
    }
  }
  return items
}

export const readDrawings = (key: string): ChartDrawing[] => all[key] ?? []

const scheduleSync = (delay = SYNC_DELAY_MS): void => {
  if (syncTimer !== null) return
  syncTimer = setTimeout(() => {
    syncTimer = null
    void syncDrawings()
  }, delay)
}

const applyLocal = (changes: Record<string, ChartDrawing[]>): void => {
  const uid = currentSettingsUser()
  if (uid !== null && !serverReady && dataOwner === null) dataOwner = uid
  const tracked = uid !== null && (serverReady || dataOwner === uid)
  const markets = Object.keys(changes)
  for (const market of markets) {
    if (tracked && !pending.has(market)) pending.set(market, baseOfList(all[market]))
    setMarket(market, changes[market] ?? [])
    if (tracked) persistPending(uid, market)
  }
  mirror(markets)
  bump(markets)
  if (tracked && serverReady) scheduleSync()
}

export const writeDrawings = (key: string, drawings: ChartDrawing[]): void => {
  applyLocal({ [key]: drawings })
}

export const clearAllDrawings = (): void => {
  const markets = new Set([...Object.keys(all), ...[...known.values()].map((k) => k.market)])
  applyLocal(Object.fromEntries([...markets].map((market) => [market, []])))
}

const buildPatch = (markets: string[]): DrawingPatch => {
  const items: DrawingPatch = {}
  for (const market of markets) {
    const local = all[market] ?? []
    const localIds = new Set<string>()
    for (const drawing of local) {
      localIds.add(drawing.id)
      const json = stableStringify(drawing)
      const prev = known.get(drawing.id)
      if (!prev || prev.json !== json || prev.market !== market) items[drawing.id] = { market, data: drawing }
    }
    for (const [id, k] of known) {
      if (k.market === market && !localIds.has(id)) items[id] = null
    }
  }
  return items
}

const applyAccepted = (items: DrawingPatch): void => {
  for (const [id, item] of Object.entries(items)) {
    if (item === null) known.delete(id)
    else known.set(id, { market: item.market, json: stableStringify(item.data) })
  }
}

const sendPatch = async (items: DrawingPatch, gen: number, keepalive = false): Promise<boolean> => {
  const entries = Object.entries(items)
  for (let i = 0; i < entries.length; i += PATCH_CHUNK_SIZE) {
    const chunk = Object.fromEntries(entries.slice(i, i + PATCH_CHUNK_SIZE))
    await apiClient.patchSettingsDrawings(chunk, settingsClientId, keepalive)
    if (gen !== currentSettingsGeneration()) return false
    ackSeq += 1
    for (const [id, item] of Object.entries(chunk)) {
      const market = item?.market ?? known.get(id)?.market
      if (market) ackedAt.set(market, ackSeq)
    }
    applyAccepted(chunk)
  }
  return true
}

const groupByMarket = (items: SettingsDrawingItem[]): Record<string, ChartDrawing[]> => {
  const out: Record<string, ChartDrawing[]> = {}
  for (const item of items) {
    if (!isValidDrawing(item.data)) continue
    const list = out[item.market] ?? []
    list.push(item.data)
    out[item.market] = list
  }
  return out
}

const knownBase = (market: string): MarketBase => {
  const base: MarketBase = new Map()
  for (const [id, k] of known) {
    if (k.market === market) base.set(id, k.json)
  }
  return base
}

const adoptServerItems = (items: SettingsDrawingItem[], markets: string[] | null, foreign: QueueEntry[] = []): void => {
  const grouped = groupByMarket(items)
  const scope = markets ?? [...new Set([
    ...Object.keys(all),
    ...Object.keys(grouped),
    ...[...known.values()].map((k) => k.market),
    ...pending.keys(),
    ...foreign.map((entry) => entry.market),
  ])]
  const inScope = new Set(scope)
  for (const [id, k] of known) {
    if (inScope.has(k.market)) known.delete(id)
  }
  for (const item of items) {
    if (isValidDrawing(item.data)) known.set(item.data.id, { market: item.market, json: stableStringify(item.data) })
  }
  const uid = currentSettingsUser()
  for (const market of scope) {
    const server = grouped[market] ?? []
    let next = server
    for (const entry of foreign) {
      if (entry.market === market) next = mergeMarketDrawings(entry.base, entry.local, next, true)
    }
    const base = pending.get(market)
    if (base) next = mergeMarketDrawings(base, all[market] ?? [], next)
    setMarket(market, next)
    if (!uid) continue
    if (listJson(next) === listJson(server)) {
      if (base) dropPending(uid, market)
      continue
    }
    pending.set(market, baseOfList(server))
    persistPending(uid, market)
  }
  for (const entry of foreign) {
    if (readKey(entry.key) === entry.raw) removeKey(entry.key)
  }
  mirror(markets)
  bump(scope)
}

const settle = (uid: string, sent: Map<string, string>): void => {
  for (const [market, json] of sent) {
    if (!pending.has(market)) continue
    if (listJson(all[market]) === json) {
      dropPending(uid, market)
    } else {
      pending.set(market, knownBase(market))
      persistPending(uid, market)
    }
  }
}

export const syncDrawings = async (keepalive = false): Promise<void> => {
  const uid = currentSettingsUser()
  if (!serverReady || !uid || pending.size === 0) return
  if (syncInflight) {
    await syncInflight
    if (pending.size > 0) scheduleSync()
    return
  }
  const gen = currentSettingsGeneration()
  const markets = [...pending.keys()]
  const sent = new Map(markets.map((market) => [market, listJson(all[market])]))
  syncSeq += 1
  const seq = syncSeq
  syncInflight = (async () => {
    try {
      if (await sendPatch(buildPatch(markets), gen, keepalive)) settle(uid, sent)
    } catch (err) {
      if (gen !== currentSettingsGeneration()) return
      if (err instanceof ApiClientError && FINAL_ERROR_STATUSES.has(err.status)) {
        for (const market of markets) dropPending(uid, market)
        await refetchMarkets(markets)
        return
      }
      scheduleSync(RETRY_DELAY_MS)
    } finally {
      if (seq === syncSeq) syncInflight = null
    }
  })()
  await syncInflight
}

const refetchMarkets = async (markets: string[]): Promise<void> => {
  const gen = currentSettingsGeneration()
  if (!currentSettingsUser()) return
  const seq = ackSeq
  try {
    const res = await apiClient.getSettingsDrawings(markets)
    if (gen !== currentSettingsGeneration()) return
    const scope = markets.length > 0 ? markets : [...ackedAt.keys()]
    if (scope.some((market) => (ackedAt.get(market) ?? 0) > seq)) {
      void refetchMarkets(markets)
      return
    }
    adoptServerItems(res.items, markets.length > 0 ? markets : null)
    if (pending.size > 0) scheduleSync()
  } catch {
    return
  }
}

const importMissing = (uid: string, serverIds: Set<string>): DrawingPatch => {
  const items: DrawingPatch = {}
  if (!legacyBelongsTo(uid) || !claimLegacyImport(uid)) return items
  for (const [market, list] of Object.entries(readLegacyAll())) {
    for (const drawing of list) {
      if (!serverIds.has(drawing.id)) items[drawing.id] = { market, data: drawing }
    }
  }
  return items
}

const hydrateDrawings = async (): Promise<void> => {
  const uid = currentSettingsUser()
  const gen = currentSettingsGeneration()
  if (!uid) return
  try {
    let res = await apiClient.getSettingsDrawings()
    if (gen !== currentSettingsGeneration()) return
    let refetch = false
    mirrorAllowed = readKey(IMPORTED_KEY) !== null || (legacyBelongsTo(uid) && claimLegacyImport(uid))
    if (readKey(IMPORTED_KEY) === null && mirrorAllowed) {
      const items = importMissing(uid, new Set(res.items.map((item) => item.id)))
      if (Object.keys(items).length > 0) {
        if (!(await sendPatch(items, gen))) return
        refetch = true
      }
      writeKey(IMPORTED_KEY, new Date().toISOString())
    }
    if (dataOwner !== uid) {
      all = {}
      pending.clear()
      dataOwner = uid
    }
    if (!reconciled && mirrorAllowed) {
      const items = rollbackItems(uid)
      if (Object.keys(items).length > 0) {
        if (!(await sendPatch(items, gen))) return
        refetch = true
      }
    }
    if (refetch) {
      res = await apiClient.getSettingsDrawings()
      if (gen !== currentSettingsGeneration()) return
    }
    reconciled = true
    adoptServerItems(res.items, null, readQueues(uid).filter((entry) => entry.tab !== settingsClientId))
    serverReady = true
    if (remoteDuringHydration) {
      remoteDuringHydration = false
      void refetchMarkets([])
    }
    if (pending.size > 0) scheduleSync()
  } catch {
    setTimeout(() => {
      if (currentSettingsGeneration() === gen && !serverReady) void hydrateDrawings()
    }, RETRY_DELAY_MS)
  }
}

onSettingsHydrated(() => {
  void hydrateDrawings()
})

onDrawingsChanged((markets) => {
  if (!serverReady) {
    remoteDuringHydration = true
    return
  }
  void refetchMarkets(markets)
})

onSettingsFlush(async (keepalive) => {
  if (syncTimer !== null) {
    clearTimeout(syncTimer)
    syncTimer = null
  }
  await syncDrawings(keepalive)
})
