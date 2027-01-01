import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import type { ComputedRef, InjectionKey, Ref } from 'vue'
import { apiClient } from '@/shared/api'
import type { Exchange, TwapItem, TwapSliceItem } from '@/shared/api/types'
import { useRealtimeTwaps, type TwapChannel } from '@/shared/composables/useRealtimeTwaps'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { realtimeWsClient } from '@/shared/ws'
import { toExchangeParams } from '@/shared/lib/exchange'
import type { TwapSliceMarkerPoint } from '@/shared/ui/candles-chart/model/twapSliceMarker'
import type { ScalpingTwapRow } from './mock'
import { useScalpingTwapSettings } from './useScalpingTwapSettings'

const SUBSCRIPTION_SCOPE = 'scalping-twap'
const HISTORY_LIMIT = 500
const HISTORY_MIN_INTERVAL_MS = 30_000
const SEED_GRACE_MS = 4_000
const MAX_ROWS = 200

const CHANNELS: readonly TwapChannel[] = [
  'twap.started',
  'twap.slice',
  'twap.milestone',
  'twap.finished',
  'twap.terminated',
  'twap.error',
]

const CHART_EXCHANGES: Exchange[] = ['binance_futures', 'bybit_futures', 'okx_swap', 'gate_futures', 'aster_futures', 'bitget_futures', 'kucoin_futures', 'hyperliquid_futures']

export interface ScalpingTwapAutoOpenPayload {
  exchange: string
  marketType: string
  symbol: string
}

export interface ScalpingTwapChartApi {
  rows: ComputedRef<ScalpingTwapRow[]>
  slicesFor: (twapId: number) => TwapSliceMarkerPoint[]
  ensureSlices: (twapId: number) => void
}

export const ScalpingTwapChartKey: InjectionKey<ScalpingTwapChartApi> = Symbol('scalping-twap-chart')

export interface ScalpingTwapsApi {
  rows: ComputedRef<ScalpingTwapRow[]>
  recentRows: ComputedRef<ScalpingTwapRow[]>
  isLive: Ref<boolean>
  slicesFor: (twapId: number) => TwapSliceMarkerPoint[]
  ensureSlices: (twapId: number) => void
}

export const useScalpingTwaps = (options?: {
  onAutoOpen?: (payload: ScalpingTwapAutoOpenPayload) => void
}): ScalpingTwapsApi => {
  const { settings } = useScalpingTwapSettings()
  const { findSymbolByBaseAsset } = useSymbolsData()
  const { activeTwaps, seedActiveTwaps, slices: wsSlices } = useRealtimeTwaps({
    subscriptionScope: SUBSCRIPTION_SCOPE,
    channels: CHANNELS,
    dropClosed: true,
  })

  const isLive = ref(realtimeWsClient.getStatus() === 'open')
  const seenAt = shallowRef<Map<string, number>>(new Map())
  const restSlices = shallowRef<Map<number, TwapSliceItem[]>>(new Map())
  const slicesInflight = new Set<number>()

  let ready = false
  let lastHistoryAt = 0
  let lastAutoOpenAt = 0

  const readySince = Date.now()

  const itemKey = (item: TwapItem): string => {
    if (item.hash !== '') return item.hash
    if (item.twap_id !== 0) return String(item.twap_id)
    return `${item.user}:${item.started_at}`
  }

  const chartCache = new Map<string, { exchange: Exchange; symbol: string }>()

  const resolveChart = (coin: string): { exchange: Exchange; symbol: string } | null => {
    const baseAsset = coin.toUpperCase()
    const cached = chartCache.get(baseAsset)
    if (cached) return cached
    for (const exchange of CHART_EXCHANGES) {
      const symbol = findSymbolByBaseAsset(exchange, baseAsset)
      if (symbol === null) continue
      const resolved = { exchange, symbol }
      chartCache.set(baseAsset, resolved)
      return resolved
    }
    return null
  }

  const toRow = (item: TwapItem): ScalpingTwapRow => {
    const key = itemKey(item)
    const chart = resolveChart(item.coin)
    return {
      id: key,
      twapId: item.twap_id,
      symbol: item.coin.toUpperCase(),
      side: item.side === 'sell' ? 'sell' : 'buy',
      notional: item.total_ntl_at_detect,
      executedNotional: item.executed_ntl,
      progressPercent: item.sz > 0
        ? Math.min(100, Math.max(0, (item.executed_sz / item.sz) * 100))
        : 0,
      minutes: item.minutes,
      startedAt: item.started_at,
      detectedAt: item.detected_at,
      avgPrice: item.executed_sz > 0 ? item.executed_ntl / item.executed_sz : null,
      randomize: item.randomize,
      reduceOnly: item.reduce_only,
      chartExchange: chart?.exchange,
      chartSymbol: chart?.symbol,
      receivedAt: seenAt.value.get(key),
    }
  }

  const passesFilters = (row: ScalpingTwapRow): boolean => {
    if (settings.ignored_assets.includes(row.symbol)) return false
    if (settings.min_notional_usd > 0 && row.notional < settings.min_notional_usd) return false
    if (settings.max_minutes > 0 && row.minutes > settings.max_minutes) return false
    return true
  }

  const maybeAutoOpen = (row: ScalpingTwapRow): void => {
    const onAutoOpen = options?.onAutoOpen
    if (onAutoOpen === undefined) return
    if (!settings.open_tigertrade && !settings.open_vataga) return
    if (!passesFilters(row)) return
    const chart = resolveChart(row.symbol)
    if (!chart) return
    const now = Date.now()
    if (now - lastAutoOpenAt < settings.open_cooldown_sec * 1000) return
    lastAutoOpenAt = now
    const [exchange, marketType] = toExchangeParams(chart.exchange)
    onAutoOpen({ exchange, marketType, symbol: chart.symbol })
  }

  const markSeen = (items: TwapItem[], at: number): void => {
    const next = new Map(seenAt.value)
    let changed = false
    for (const item of items) {
      const key = itemKey(item)
      if (next.has(key)) continue
      next.set(key, at)
      changed = true
    }
    if (changed) seenAt.value = next
  }

  const stopSeenWatch = watch(activeTwaps, (items) => {
    const now = Date.now()
    if (!ready && now - readySince > SEED_GRACE_MS) ready = true
    const fresh: ScalpingTwapRow[] = []
    let changed = false
    const next = new Map(seenAt.value)
    for (const item of items) {
      const key = itemKey(item)
      if (next.has(key)) continue
      next.set(key, ready ? now : 0)
      changed = true
      if (ready) fresh.push(toRow(item))
    }
    const alive = new Set(items.map(itemKey))
    for (const key of next.keys()) {
      if (alive.has(key)) continue
      next.delete(key)
      changed = true
    }
    if (changed) seenAt.value = next
    const aliveIds = new Set(items.map((item) => item.twap_id))
    if ([...restSlices.value.keys()].some((id) => !aliveIds.has(id))) {
      restSlices.value = new Map([...restSlices.value].filter(([id]) => aliveIds.has(id)))
    }
    for (const row of fresh) maybeAutoOpen(row)
  }, { immediate: true })

  const loadHistory = (force = false): void => {
    const now = Date.now()
    if (!force && now - lastHistoryAt < HISTORY_MIN_INTERVAL_MS) return
    lastHistoryAt = now
    void (async () => {
      try {
        const list = await apiClient.getTwaps({ status: 'active', limit: HISTORY_LIMIT })
        markSeen(list, 0)
        seedActiveTwaps(list)
      } catch {
        return
      } finally {
        ready = true
      }
    })()
  }

  const offStatus = realtimeWsClient.onStatus((status) => {
    isLive.value = status === 'open'
  })

  const offOpen = realtimeWsClient.onOpen(() => {
    loadHistory()
  })

  const onVisibilityChange = (): void => {
    if (document.hidden) return
    loadHistory()
  }

  document.addEventListener('visibilitychange', onVisibilityChange)

  loadHistory()

  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', onVisibilityChange)
    offStatus()
    offOpen()
    stopSeenWatch()
  })

  const sliceKey = (slice: TwapSliceItem): string => `${slice.time}:${slice.px}:${slice.sz}`

  const ensureSlices = (twapId: number): void => {
    if (twapId === 0) return
    if (restSlices.value.has(twapId) || slicesInflight.has(twapId)) return
    slicesInflight.add(twapId)
    void (async () => {
      try {
        const list = await apiClient.getTwapSlices(twapId)
        const next = new Map(restSlices.value)
        next.set(twapId, list)
        restSlices.value = next
      } catch {
        return
      } finally {
        slicesInflight.delete(twapId)
      }
    })()
  }

  const slicesFor = (twapId: number): TwapSliceMarkerPoint[] => {
    const rest = restSlices.value.get(twapId) ?? []
    const live = wsSlices.value.get(twapId) ?? []
    const seen = new Set(rest.map(sliceKey))
    const merged = [...rest]
    for (const slice of live) {
      const key = sliceKey(slice)
      if (seen.has(key)) continue
      seen.add(key)
      merged.push(slice)
    }
    return merged
      .map((slice) => ({ timeMs: slice.time, price: slice.px }))
      .sort((a, b) => a.timeMs - b.timeMs)
  }

  const filtered = computed<ScalpingTwapRow[]>(() => {
    const byId = new Map<string, ScalpingTwapRow>()
    for (const row of activeTwaps.value.map(toRow)) {
      if (!passesFilters(row)) continue
      const existing = byId.get(row.id)
      if (existing !== undefined && existing.twapId !== 0) continue
      byId.set(row.id, row)
    }
    const list = Array.from(byId.values())
    return list.length > MAX_ROWS ? list.slice(0, MAX_ROWS) : list
  })

  const recentRows = computed<ScalpingTwapRow[]>(() =>
    filtered.value.slice().sort((a, b) => b.detectedAt - a.detectedAt))

  const rows = computed<ScalpingTwapRow[]>(() => settings.sort === 'volume'
    ? filtered.value.slice().sort((a, b) => b.notional - a.notional)
    : recentRows.value)

  return { rows, recentRows, isLive, slicesFor, ensureSlices }
}
