import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import type { ComputedRef, InjectionKey, Ref } from 'vue'
import { apiClient } from '@/shared/api'
import type { AlgoSeriesResponse, Exchange } from '@/shared/api/types'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { realtimeWsClient, matchesSubscription, type RdsAlgoSeriesMessage, type RealtimeIncomingMessage } from '@/shared/ws'
import { EXCHANGE_FILTER_MAP, toExchangeKey, toExchangeParams } from '@/shared/lib/exchange'
import { formatVolumeShort } from '../format'
import type { ScalpingEventRow } from './mock'
import { useScalpingAlgoSettings } from './useScalpingAlgoSettings'

const CHANNEL = 'algo'
const FUTURES_SUBSCRIPTION_ID = 'scalping-algo-futures'
const SPOT_SUBSCRIPTION_ID = 'scalping-algo-spot'
const HISTORY_LIMIT = 300
const HISTORY_MIN_INTERVAL_MS = 30_000
const HISTORY_WINDOW_MS = 24 * 60 * 60 * 1000
const MAX_ROWS = 200
const MAX_CHART_SERIES = 20
const LIVE_EVENT_MAX_AGE_MS = 10_000

export interface ScalpingAlgoPrint {
  notional: number
  price: number
  movePct: number
  timeMs: number
}

export interface ScalpingAlgoSeries {
  id: string
  pattern: string
  symbol: string
  baseAsset: string
  exchange: string
  marketType: string
  side: 'buy' | 'sell'
  intervalSec: number
  avgNotional: number
  totalNotional: number
  printsCount: number
  movePct: number
  startedAt: number
  detectedAt: number
  lastPrintAt: number
  active: boolean
  prints: ScalpingAlgoPrint[]
  receivedAt?: number
}

export interface ScalpingAlgoAutoOpenPayload {
  exchange: string
  marketType: string
  symbol: string
}

export interface ScalpingAlgoApi {
  rows: ComputedRef<ScalpingEventRow[]>
  series: ComputedRef<ScalpingAlgoSeries[]>
  isLive: Ref<boolean>
  printsFor: (seriesId: string) => ScalpingAlgoPrint[]
  sideFor: (seriesId: string) => 'buy' | 'sell' | null
  seriesFor: (exchangeKey: Exchange, baseAsset: string) => ScalpingAlgoSeries[]
}

export interface ScalpingAlgoChartApi {
  printsFor: (seriesId: string) => ScalpingAlgoPrint[]
  sideFor: (seriesId: string) => 'buy' | 'sell' | null
  seriesFor: (exchangeKey: Exchange, baseAsset: string) => ScalpingAlgoSeries[]
}

export const ScalpingAlgoChartKey: InjectionKey<ScalpingAlgoChartApi> = Symbol('scalping-algo-chart')

const isAlgoMessage = (message: RealtimeIncomingMessage): message is RdsAlgoSeriesMessage =>
  message.type === CHANNEL && typeof (message as Record<string, unknown>).payload === 'object'

const ALGO_PATTERN_LABELS: Record<string, string> = {
  p: 'ровный',
  g: 'рваный',
}

export const algoTypeLabel = (side: 'buy' | 'sell', pattern: string): string => {
  const base = side === 'sell' ? 'Продаваш' : 'Покупаш'
  const rhythm = ALGO_PATTERN_LABELS[pattern]
  return rhythm === undefined ? base : `${base} ${rhythm}`
}

const DUPLICATE_NOTIONAL_TOLERANCE = 0.1

const isCrossPatternDuplicate = (left: ScalpingAlgoSeries, right: ScalpingAlgoSeries): boolean => {
  if (left.pattern === right.pattern) return false
  if (left.exchange !== right.exchange || left.marketType !== right.marketType) return false
  if (left.symbol !== right.symbol || left.side !== right.side) return false
  const larger = Math.max(left.avgNotional, right.avgNotional)
  if (larger <= 0 || Math.abs(left.avgNotional - right.avgNotional) / larger > DUPLICATE_NOTIONAL_TOLERANCE) return false
  return left.startedAt <= right.lastPrintAt && right.startedAt <= left.lastPrintAt
}

const marketLetter = (marketType: string): string => (marketType === 'spot' ? 'S' : 'F')

const formatEventTime = (timestamp: number): string => {
  const date = new Date(timestamp)
  if (Number.isNaN(date.getTime())) return '—'
  const pad = (value: number): string => value.toString().padStart(2, '0')
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

const formatInterval = (seconds: number): string =>
  seconds >= 10 ? `${seconds.toFixed(0)}сек` : `${seconds.toFixed(1)}сек`

const toPrint = (raw: { notional: number; price: number; move_pct: number; timestamp: string }): ScalpingAlgoPrint => ({
  notional: raw.notional,
  price: raw.price,
  movePct: raw.move_pct,
  timeMs: Date.parse(raw.timestamp),
})

const fromPayload = (payload: RdsAlgoSeriesMessage['payload'], receivedAt?: number): ScalpingAlgoSeries => ({
  id: payload.id,
  pattern: payload.pattern,
  symbol: payload.symbol,
  baseAsset: payload.base_asset,
  exchange: payload.exchange,
  marketType: payload.market_type,
  side: payload.side === 'sell' ? 'sell' : 'buy',
  intervalSec: payload.interval_sec,
  avgNotional: payload.avg_notional,
  totalNotional: payload.total_notional,
  printsCount: payload.prints_count,
  movePct: payload.move_pct,
  startedAt: payload.started_at,
  detectedAt: payload.detected_at ?? payload.started_at,
  lastPrintAt: payload.last_print_at,
  active: payload.active,
  prints: (payload.prints ?? []).map(toPrint),
  receivedAt,
})

const fromResponse = (item: AlgoSeriesResponse): ScalpingAlgoSeries => ({
  id: item.id,
  pattern: item.pattern,
  symbol: item.symbol,
  baseAsset: item.base_asset,
  exchange: item.exchange,
  marketType: item.market_type,
  side: item.side === 'sell' ? 'sell' : 'buy',
  intervalSec: item.interval_sec,
  avgNotional: item.avg_notional,
  totalNotional: item.total_notional,
  printsCount: item.prints_count,
  movePct: item.move_pct,
  startedAt: item.started_at,
  detectedAt: item.detected_at ?? item.started_at,
  lastPrintAt: item.last_print_at,
  active: item.active,
  prints: (item.prints ?? []).map(toPrint),
})

export const useScalpingAlgo = (options?: {
  onDetected?: (series: ScalpingAlgoSeries) => void
  onAutoOpen?: (payload: ScalpingAlgoAutoOpenPayload) => void
}): ScalpingAlgoApi => {
  const { settings } = useScalpingAlgoSettings()
  const { findSymbolByBaseAsset } = useSymbolsData()

  const isLive = ref(realtimeWsClient.getStatus() === 'open')
  const items = shallowRef<Map<string, ScalpingAlgoSeries>>(new Map())

  let lastHistoryAt = 0
  let lastAutoOpenAt = 0
  let subscribed = false
  let lastFilterKey = ''

  const upsert = (series: ScalpingAlgoSeries, newPrint?: ScalpingAlgoPrint): void => {
    const next = new Map(items.value)
    const existing = next.get(series.id)
    if (existing) {
      const prints = series.prints.length > 0 ? series.prints : existing.prints
      const merged = newPrint !== undefined && !prints.some((print) => print.timeMs === newPrint.timeMs)
        ? [...prints, newPrint]
        : prints
      next.set(series.id, { ...series, prints: merged, receivedAt: existing.receivedAt ?? series.receivedAt })
    } else {
      next.set(series.id, series)
    }
    if (next.size > MAX_ROWS * 2) {
      const sorted = Array.from(next.values()).sort((a, b) => b.lastPrintAt - a.lastPrintAt)
      next.clear()
      for (const item of sorted.slice(0, MAX_ROWS)) next.set(item.id, item)
    }
    items.value = next
  }

  const passesFilters = (series: ScalpingAlgoSeries): boolean => {
    if (series.pattern === 'p' && !settings.pattern_p_enabled) return false
    if (series.pattern === 'g' && !settings.pattern_g_enabled) return false
    if (series.pattern === 's' && !settings.pattern_s_enabled) return false
    const asset = series.baseAsset.toUpperCase()
    if (settings.only_assets.length > 0 && !settings.only_assets.includes(asset)) return false
    if (settings.ignored_assets.includes(asset)) return false
    const minNotional = series.marketType === 'spot' ? settings.min_notional_usd_spot : settings.min_notional_usd_futures
    if (minNotional > 0 && series.avgNotional < minNotional) return false
    if (settings.min_prints > 0 && series.printsCount < settings.min_prints) return false
    if (settings.min_interval_sec > 0 && series.intervalSec < settings.min_interval_sec) return false
    if (settings.max_interval_sec > 0 && series.intervalSec > settings.max_interval_sec) return false
    if (settings.sides !== 'all' && series.side !== settings.sides) return false
    if (settings.exchanges.length > 0) {
      const key = toExchangeKey(series.exchange, series.marketType)
      if (key === null || !settings.exchanges.includes(key)) return false
    }
    return true
  }

  const hasEarlierDuplicate = (series: ScalpingAlgoSeries): boolean => {
    for (const item of items.value.values()) {
      if (item.id === series.id || item.detectedAt > series.detectedAt) continue
      if (isCrossPatternDuplicate(item, series) && passesFilters(item)) return true
    }
    return false
  }

  const maybeAutoOpen = (series: ScalpingAlgoSeries): void => {
    const onAutoOpen = options?.onAutoOpen
    if (onAutoOpen === undefined) return
    if (!settings.open_tigertrade && !settings.open_vataga) return
    const exchangeKey = toExchangeKey(series.exchange, series.marketType)
    if (exchangeKey === null) return
    const symbol = findSymbolByBaseAsset(exchangeKey, series.baseAsset)
    if (symbol === null) return
    const now = Date.now()
    if (now - lastAutoOpenAt < settings.open_cooldown_sec * 1000) return
    lastAutoOpenAt = now
    const [exchange, marketType] = toExchangeParams(exchangeKey)
    onAutoOpen({ exchange, marketType, symbol })
  }

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (!isAlgoMessage(message)) return
    if (!matchesSubscription(message, FUTURES_SUBSCRIPTION_ID) && !matchesSubscription(message, SPOT_SUBSCRIPTION_ID)) return

    const payload = message.payload
    const now = Date.now()
    const series = fromPayload(payload, payload.event === 'detected' ? now : undefined)
    upsert(series, payload.last_print ? toPrint(payload.last_print) : undefined)

    if (payload.event !== 'detected') return
    if (!passesFilters(series)) return
    if (hasEarlierDuplicate(series)) return
    if (now - series.lastPrintAt > LIVE_EVENT_MAX_AGE_MS) return
    options?.onDetected?.(series)
    maybeAutoOpen(series)
  })

  const selectedExchangeParams = (): { exchanges?: string; marketTypes?: string } => {
    const keys = settings.exchanges.filter((key): key is Exchange => key in EXCHANGE_FILTER_MAP)
    if (keys.length === 0) return {}
    const exchanges = new Set<string>()
    const marketTypes = new Set<string>()
    for (const key of keys) {
      const [exchange, marketType] = toExchangeParams(key)
      exchanges.add(exchange)
      marketTypes.add(marketType)
    }
    return {
      exchanges: Array.from(exchanges).join(','),
      marketTypes: Array.from(marketTypes).join(','),
    }
  }

  const filtersKey = (): string =>
    `${settings.exchanges.slice().sort().join(',')}|${settings.min_notional_usd_futures}|${settings.min_notional_usd_spot}|${settings.only_assets.join(',')}`

  const onlyAssets = (): string[] | undefined =>
    settings.only_assets.length > 0 ? [...settings.only_assets] : undefined

  const syncSubscription = (): void => {
    if (realtimeWsClient.getStatus() !== 'open') return

    const key = filtersKey()
    if (subscribed && key === lastFilterKey) return

    if (subscribed) {
      realtimeWsClient.send({ type: 'unsubscribe', channel: CHANNEL, subscription_id: FUTURES_SUBSCRIPTION_ID })
      realtimeWsClient.send({ type: 'unsubscribe', channel: CHANNEL, subscription_id: SPOT_SUBSCRIPTION_ID })
    }

    const selected = settings.exchanges.length > 0
      ? settings.exchanges.filter((exchangeKey): exchangeKey is Exchange => exchangeKey in EXCHANGE_FILTER_MAP)
      : (Object.keys(EXCHANGE_FILTER_MAP) as Exchange[])
    const futuresFilters: { exchange: string; market_type: string }[] = []
    const spotFilters: { exchange: string; market_type: string }[] = []
    for (const exchangeKey of selected) {
      const [exchange, marketType] = toExchangeParams(exchangeKey)
      if (marketType === 'spot') spotFilters.push({ exchange, market_type: marketType })
      else futuresFilters.push({ exchange, market_type: marketType })
    }

    if (futuresFilters.length > 0) {
      realtimeWsClient.send({
        type: 'subscribe',
        channel: CHANNEL,
        subscription_id: FUTURES_SUBSCRIPTION_ID,
        min_amount: settings.min_notional_usd_futures > 0 ? settings.min_notional_usd_futures : undefined,
        base_assets: onlyAssets(),
        filters: futuresFilters,
      })
    }
    if (spotFilters.length > 0) {
      realtimeWsClient.send({
        type: 'subscribe',
        channel: CHANNEL,
        subscription_id: SPOT_SUBSCRIPTION_ID,
        min_amount: settings.min_notional_usd_spot > 0 ? settings.min_notional_usd_spot : undefined,
        base_assets: onlyAssets(),
        filters: spotFilters,
      })
    }

    subscribed = true
    lastFilterKey = key
  }

  const loadHistory = (force = false): void => {
    const now = Date.now()
    if (!force && now - lastHistoryAt < HISTORY_MIN_INTERVAL_MS) return
    lastHistoryAt = now
    void (async () => {
      try {
        const selected = selectedExchangeParams()
        const list = await apiClient.getAlgoSeries({
          since: now - HISTORY_WINDOW_MS,
          limit: HISTORY_LIMIT,
          exchanges: selected.exchanges,
          market_types: selected.marketTypes,
          base_assets: onlyAssets()?.join(','),
        })
        const next = new Map(items.value)
        for (const item of list) {
          const series = fromResponse(item)
          if (next.has(series.id)) continue
          next.set(series.id, series)
        }
        items.value = next
      } catch {
        lastHistoryAt = 0
      }
    })()
  }

  const offStatus = realtimeWsClient.onStatus((status) => {
    isLive.value = status === 'open'
  })

  const offOpen = realtimeWsClient.onOpen(() => {
    subscribed = false
    lastFilterKey = ''
    syncSubscription()
    loadHistory()
  })

  const onVisibilityChange = (): void => {
    if (document.hidden) return
    loadHistory()
  }

  document.addEventListener('visibilitychange', onVisibilityChange)

  syncSubscription()
  loadHistory()

  const stopFiltersWatch = watch(
    () => filtersKey(),
    () => {
      syncSubscription()
      loadHistory(true)
    },
  )

  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', onVisibilityChange)
    if (subscribed) {
      realtimeWsClient.send({ type: 'unsubscribe', channel: CHANNEL, subscription_id: FUTURES_SUBSCRIPTION_ID })
      realtimeWsClient.send({ type: 'unsubscribe', channel: CHANNEL, subscription_id: SPOT_SUBSCRIPTION_ID })
      subscribed = false
    }
    offMessage()
    offStatus()
    offOpen()
    stopFiltersWatch()
  })

  const series = computed<ScalpingAlgoSeries[]>(() => {
    const kept: ScalpingAlgoSeries[] = []
    const ordered = Array.from(items.value.values())
      .filter(passesFilters)
      .sort((a, b) => a.detectedAt - b.detectedAt)
    for (const item of ordered) {
      if (kept.some((other) => isCrossPatternDuplicate(other, item))) continue
      kept.push(item)
    }
    return kept.reverse().slice(0, MAX_ROWS)
  })

  const rows = computed<ScalpingEventRow[]>(() => series.value.map((item) => ({
    id: item.id,
    exchange: item.exchange,
    market: marketLetter(item.marketType),
    time: formatEventTime(item.detectedAt),
    symbol: item.baseAsset,
    type: algoTypeLabel(item.side, item.pattern),
    descriptor: `${item.printsCount} сд. · ${formatInterval(item.intervalSec)}`,
    value: `$${formatVolumeShort(item.avgNotional)}`,
    accent: item.side === 'sell' ? 'down' : 'up',
    chartExchange: toExchangeKey(item.exchange, item.marketType) ?? undefined,
    ts: item.lastPrintAt,
    netVolume: item.totalNotional,
    direction: item.side === 'sell' ? 'short' : 'long',
    percentValue: item.movePct,
    receivedAt: item.receivedAt,
  })))

  const printsFor = (seriesId: string): ScalpingAlgoPrint[] =>
    items.value.get(seriesId)?.prints ?? []

  const seriesFor = (exchangeKey: Exchange, baseAsset: string): ScalpingAlgoSeries[] => {
    const asset = baseAsset.toUpperCase()
    return series.value
      .filter((item) => item.baseAsset.toUpperCase() === asset
        && toExchangeKey(item.exchange, item.marketType) === exchangeKey)
      .slice(0, MAX_CHART_SERIES)
  }

  const sideFor = (seriesId: string): 'buy' | 'sell' | null =>
    items.value.get(seriesId)?.side ?? null

  return { rows, series, isLive, printsFor, sideFor, seriesFor }
}
