import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import type { ComputedRef, InjectionKey, Ref } from 'vue'
import { apiClient } from '@/shared/api'
import type { DensityFilter, Direction, ImpulseResponse, KlineImpulseResponse } from '@/shared/api/types'
import {
  matchesSubscription,
  realtimeWsClient,
  type AggtadeImpulsePayload,
  type BigTradePayload,
  type KlineImpulsePayload,
  type RealtimeIncomingMessage,
} from '@/shared/ws'
import { toExchangeKey } from '@/shared/lib/exchange'
import { formatVolumeShort } from '../format'
import type { ScalpingEventRow } from './mock'
import { mergeScalpingImpulseRows } from './mergeScalpingImpulseRows'
import {
  useScalpingImpulseSettings,
  type ScalpingImpulseExchanges,
} from './useScalpingImpulseSettings'

const BACKFILL_WINDOW_SEC = 86400

const AGGTRADE_SUB_ID = 'scalping-impulse-aggtrade'
const KLINE_SUB_ID = 'scalping-impulse-kline'
const BIGTRADE_FUTURES_SUB_ID = 'scalping-impulse-bigtrade-futures'
const BIGTRADE_SPOT_SUB_ID = 'scalping-impulse-bigtrade-spot'
const MAX_BUFFER_ROWS = 5000
const HISTORY_MIN_INTERVAL_MS = 30_000
const MAX_ROWS = 200
const BIGTRADE_HISTORY_LIMIT = 500

const EXCHANGE_FILTERS: Record<keyof ScalpingImpulseExchanges, DensityFilter> = {
  binance_futures: { exchange: 'binance', market_type: 'futures' },
  bybit_linear: { exchange: 'bybit', market_type: 'linear' },
  okx_swap: { exchange: 'okx', market_type: 'swap' },
  binance_spot: { exchange: 'binance', market_type: 'spot' },
  bybit_spot: { exchange: 'bybit', market_type: 'spot' },
  okx_spot: { exchange: 'okx', market_type: 'spot' },
  gate_futures: { exchange: 'gate', market_type: 'futures' },
  gate_spot: { exchange: 'gate', market_type: 'spot' },
  aster_futures: { exchange: 'aster', market_type: 'futures' },
  aster_spot: { exchange: 'aster', market_type: 'spot' },
  bitget_futures: { exchange: 'bitget', market_type: 'futures' },
  bitget_spot: { exchange: 'bitget', market_type: 'spot' },
  kucoin_futures: { exchange: 'kucoin', market_type: 'futures' },
  kucoin_spot: { exchange: 'kucoin', market_type: 'spot' },
  hyperliquid_futures: { exchange: 'hyperliquid', market_type: 'futures' },
}

const isAggtradeImpulse = (
  message: RealtimeIncomingMessage,
): message is RealtimeIncomingMessage & { type: 'impulse.aggtrade'; payload: AggtadeImpulsePayload } =>
  message.type === 'impulse.aggtrade' && typeof (message as Record<string, unknown>).payload === 'object'

const isKlineImpulse = (
  message: RealtimeIncomingMessage,
): message is RealtimeIncomingMessage & { type: 'impulse.kline'; payload: KlineImpulsePayload } =>
  message.type === 'impulse.kline' && typeof (message as Record<string, unknown>).payload === 'object'

const isBigTrade = (
  message: RealtimeIncomingMessage,
): message is RealtimeIncomingMessage & { type: 'bigtrade.detected'; payload: BigTradePayload } =>
  message.type === 'bigtrade.detected' && typeof (message as Record<string, unknown>).payload === 'object'

const marketLetter = (marketType: string): string => (marketType === 'spot' ? 'S' : 'F')

const formatEventTime = (timestamp: number): string => {
  const date = new Date(timestamp)
  if (Number.isNaN(date.getTime())) return '—'
  const pad = (value: number): string => value.toString().padStart(2, '0')
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

const formatPercent = (value: number): string =>
  `${value > 0 ? '+' : ''}${value.toFixed(2)}%`

interface AggtradeSource {
  exchange: string
  market_type: string
  symbol: string
  base_asset: string
  direction: Direction
  distance: number
  net_volume: number
  trades_count: number
  timestamp: number
  base_price?: number
  price?: number
  total_buy_volume?: number
  total_sell_volume?: number
}

const formatPrice = (value: number): string => String(Number(value.toPrecision(6)))

const buildAggtradeHint = (source: AggtradeSource): string => {
  const lines: string[] = []
  if (source.base_price !== undefined && source.price !== undefined) {
    lines.push(`Цена: ${formatPrice(source.base_price)} → ${formatPrice(source.price)}`)
  }
  if (source.total_buy_volume !== undefined) lines.push(`Покупки: $${formatVolumeShort(source.total_buy_volume)}`)
  if (source.total_sell_volume !== undefined) lines.push(`Продажи: $${formatVolumeShort(source.total_sell_volume)}`)
  lines.push(`Чистый по направлению: $${formatVolumeShort(source.net_volume)}`)
  lines.push(`Сделок: ${source.trades_count}`)
  return lines.join('\n')
}

const buildAggtradeRow = (source: AggtradeSource): ScalpingEventRow => ({
  id: `${source.exchange}:${source.market_type}:${source.symbol}:sec1:${source.timestamp}`,
  exchange: source.exchange,
  market: marketLetter(source.market_type),
  time: formatEventTime(source.timestamp),
  symbol: source.base_asset,
  type: '1сек',
  descriptor: '',
  hint: buildAggtradeHint(source),
  value: formatPercent(source.distance),
  accent: source.direction === 'short' ? 'down' : 'up',
  chartExchange: toExchangeKey(source.exchange, source.market_type) ?? undefined,
  ts: source.timestamp,
  percentValue: source.distance,
  kind: 'sec1',
  basePrice: source.base_price,
  impulsePrice: source.price,
  netVolume: source.net_volume,
  buyVolume: source.total_buy_volume,
  sellVolume: source.total_sell_volume,
  tradesCount: source.trades_count,
  direction: source.direction === 'short' ? 'short' : 'long',
})

const buildBigTradeRow = (source: BigTradePayload): ScalpingEventRow => ({
  id: `${source.exchange}:${source.market_type}:${source.symbol}:bigtrade:${source.timestamp}:${source.first_price}`,
  exchange: source.exchange,
  market: marketLetter(source.market_type),
  time: formatEventTime(source.timestamp),
  symbol: source.base_asset,
  type: 'КС',
  descriptor: `$${formatVolumeShort(source.notional)}`,
  value: formatPercent(source.move_pct),
  accent: source.side === 'sell' ? 'down' : 'up',
  chartExchange: toExchangeKey(source.exchange, source.market_type) ?? undefined,
  ts: source.timestamp,
  percentValue: source.move_pct,
  kind: 'bigtrade',
  basePrice: source.first_price,
  impulsePrice: source.last_price,
  netVolume: source.notional,
  direction: source.side === 'sell' ? 'short' : 'long',
})

export const ScalpingImpulseRowsKey: InjectionKey<ComputedRef<ScalpingEventRow[]>> = Symbol('scalping-impulse-rows')

export const ScalpingImpulseRawRowsKey: InjectionKey<ComputedRef<ScalpingEventRow[]>> = Symbol('scalping-impulse-raw-rows')

export interface ScalpingImpulseAutoOpenPayload {
  exchange: string
  marketType: string
  symbol: string
}

export interface ScalpingImpulsesApi {
  rows: ComputedRef<ScalpingEventRow[]>
  rawRows: ComputedRef<ScalpingEventRow[]>
  isLive: Ref<boolean>
}

export const useScalpingImpulses = (options?: {
  onAutoOpen?: (payload: ScalpingImpulseAutoOpenPayload) => void
}): ScalpingImpulsesApi => {
  const { settings } = useScalpingImpulseSettings()

  const received = shallowRef<ScalpingEventRow[]>([])
  const isLive = ref(realtimeWsClient.getStatus() === 'open')

  let aggtradeKey = ''
  let klineKey = ''
  let bigtradeKey = ''
  let lastAutoOpenAt = 0

  const buildFilters = (): DensityFilter[] => {
    const filters: DensityFilter[] = []
    for (const key of Object.keys(settings.exchanges) as (keyof ScalpingImpulseExchanges)[]) {
      if (settings.exchanges[key]) filters.push(EXCHANGE_FILTERS[key])
    }
    return filters
  }

  const filtersKey = (filters: DensityFilter[]): string =>
    filters.map((filter) => `${filter.exchange}:${filter.market_type}`).sort().join(',')

  const unsubscribeBigTrade = (): void => {
    realtimeWsClient.send({ type: 'unsubscribe', channel: 'bigtrade.detected', subscription_id: BIGTRADE_FUTURES_SUB_ID })
    realtimeWsClient.send({ type: 'unsubscribe', channel: 'bigtrade.detected', subscription_id: BIGTRADE_SPOT_SUB_ID })
  }

  const push = (row: ScalpingEventRow): void => {
    if (received.value.some((existing) => existing.id === row.id)) return
    const next = [row, ...received.value]
    if (next.length > MAX_BUFFER_ROWS) next.length = MAX_BUFFER_ROWS
    received.value = next
  }

  const mergeHistory = (history: ScalpingEventRow[]): void => {
    const byId = new Map<string, ScalpingEventRow>()
    for (const row of received.value) byId.set(row.id, row)
    for (const row of history) {
      if (!byId.has(row.id)) byId.set(row.id, row)
    }
    const merged = [...byId.values()].sort((a, b) => (b.ts ?? 0) - (a.ts ?? 0))
    if (merged.length > MAX_BUFFER_ROWS) merged.length = MAX_BUFFER_ROWS
    received.value = merged
  }

  const rowExchangeKey = (exchange: string, market: string): keyof ScalpingImpulseExchanges | null => {
    for (const key of Object.keys(EXCHANGE_FILTERS) as (keyof ScalpingImpulseExchanges)[]) {
      if (EXCHANGE_FILTERS[key].exchange === exchange && marketLetter(EXCHANGE_FILTERS[key].market_type) === market) return key
    }
    return null
  }

  const isExchangeEnabled = (exchange: string, marketType: string): boolean => {
    for (const key of Object.keys(settings.exchanges) as (keyof ScalpingImpulseExchanges)[]) {
      if (!settings.exchanges[key]) continue
      const filter = EXCHANGE_FILTERS[key]
      if (filter.exchange === exchange && filter.market_type === marketType) return true
    }
    return false
  }

  const passesThresholds = (row: ScalpingEventRow): boolean => {
    const percent = Math.abs(row.percentValue ?? 0)
    if (row.kind === 'min1') return settings.min1_enabled && percent >= settings.min1_min_percent
    if (row.kind === 'min5') return settings.min5_enabled && percent >= settings.min5_min_percent
    if (row.kind === 'bigtrade') {
      if (!settings.bigtrade_enabled) return false
      if (percent < settings.bigtrade_min_percent) return false
      const minVolume = row.market === 'S' ? settings.bigtrade_min_volume_usd_spot : settings.bigtrade_min_volume_usd_futures
      return (row.netVolume ?? 0) >= minVolume
    }
    if (!settings.sec1_enabled) return false
    if (percent < settings.sec1_min_percent) return false
    if ((row.netVolume ?? 0) < settings.sec1_min_volume_usd) return false
    if ((row.buyVolume ?? 0) < settings.sec1_min_buy_volume_usd) return false
    if ((row.sellVolume ?? 0) < settings.sec1_min_sell_volume_usd) return false
    return (row.tradesCount ?? 0) >= settings.sec1_min_trades
  }

  const passesFilters = (row: ScalpingEventRow): boolean => {
    const asset = row.symbol.toUpperCase()
    if (settings.only_assets.length > 0 && !settings.only_assets.includes(asset)) return false
    if (settings.ignored_assets.includes(asset)) return false
    const exchangeKey = rowExchangeKey(row.exchange, row.market)
    if (exchangeKey !== null && !settings.exchanges[exchangeKey]) return false
    return passesThresholds(row)
  }

  const maybeAutoOpen = (row: ScalpingEventRow, marketType: string, symbol: string): void => {
    const onAutoOpen = options?.onAutoOpen
    if (onAutoOpen === undefined) return
    if (!settings.open_tigertrade && !settings.open_vataga) return
    if (row.kind === undefined || !settings.auto_open[row.kind]) return
    if (!passesFilters(row)) return
    const now = Date.now()
    if (now - lastAutoOpenAt < settings.open_cooldown_sec * 1000) return
    lastAutoOpenAt = now
    onAutoOpen({ exchange: row.exchange, marketType, symbol })
  }

  const offStatus = realtimeWsClient.onStatus((status) => {
    isLive.value = status === 'open'
  })

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (isAggtradeImpulse(message)) {
      if (!matchesSubscription(message, AGGTRADE_SUB_ID)) return
      const row: ScalpingEventRow = { ...buildAggtradeRow(message.payload), receivedAt: Date.now() }
      push(row)
      maybeAutoOpen(row, message.payload.market_type, message.payload.symbol)
      return
    }

    if (isBigTrade(message)) {
      if (!matchesSubscription(message, BIGTRADE_FUTURES_SUB_ID) && !matchesSubscription(message, BIGTRADE_SPOT_SUB_ID)) return
      const row: ScalpingEventRow = { ...buildBigTradeRow(message.payload), receivedAt: Date.now() }
      if (!passesFilters(row)) return
      push(row)
      maybeAutoOpen(row, message.payload.market_type, message.payload.symbol)
      return
    }

    if (isKlineImpulse(message)) {
      if (!matchesSubscription(message, KLINE_SUB_ID)) return
      const payload = message.payload
      const isMin1 = payload.interval === '1m'
      const row: ScalpingEventRow = {
        id: `${payload.exchange}:${payload.market_type}:${payload.symbol}:${payload.interval}:${payload.timestamp}`,
        exchange: payload.exchange,
        market: marketLetter(payload.market_type),
        time: formatEventTime(payload.timestamp),
        symbol: payload.base_asset,
        type: isMin1 ? '1м' : '5м',
        descriptor: '',
        value: formatPercent(payload.percent),
        percentValue: payload.percent,
        kind: isMin1 ? 'min1' : 'min5',
        accent: payload.direction === 'short' ? 'down' : 'up',
        chartExchange: toExchangeKey(payload.exchange, payload.market_type) ?? undefined,
        ts: payload.timestamp,
        receivedAt: Date.now(),
      }
      push(row)
      maybeAutoOpen(row, payload.market_type, payload.symbol)
    }
  })

  let lastHistoryAt = 0

  const backfill = async (): Promise<void> => {
    if (!settings.sec1_enabled) return
    try {
      const since = Math.floor(Date.now() / 1000) - BACKFILL_WINDOW_SEC
      const items: ImpulseResponse[] = await apiClient.getImpulses({ since })
      const history = items
        .filter((item) => isExchangeEnabled(item.exchange, item.market_type))
        .map(buildAggtradeRow)
      if (history.length === 0) return
      mergeHistory(history)
    } catch {
      lastHistoryAt = 0
    }
  }

  const backfillKline = async (): Promise<void> => {
    if (!settings.min1_enabled && !settings.min5_enabled) return
    try {
      const since = Math.floor(Date.now() / 1000) - BACKFILL_WINDOW_SEC
      const items: KlineImpulseResponse[] = await apiClient.getKlineImpulses({ since })
      const history = items
        .filter((item) => isExchangeEnabled(item.exchange, item.market_type))
        .map((item) => {
          const isMin1 = item.interval === '1m'
          return {
            id: `${item.exchange}:${item.market_type}:${item.symbol}:${item.interval}:${item.timestamp}`,
            exchange: item.exchange,
            market: marketLetter(item.market_type),
            time: formatEventTime(item.timestamp),
            symbol: item.base_asset,
            type: isMin1 ? '1м' : '5м',
            descriptor: '',
            value: formatPercent(item.percent),
            percentValue: item.percent,
            kind: isMin1 ? 'min1' : 'min5',
            accent: item.direction === 'short' ? 'down' : 'up',
            chartExchange: toExchangeKey(item.exchange, item.market_type) ?? undefined,
            ts: item.timestamp,
          } satisfies ScalpingEventRow
        })
      if (history.length === 0) return
      mergeHistory(history)
    } catch {
      lastHistoryAt = 0
    }
  }

  const backfillBigTrades = async (): Promise<void> => {
    if (!settings.bigtrade_enabled) return
    try {
      const since = Math.floor(Date.now() / 1000) - BACKFILL_WINDOW_SEC
      const items = await apiClient.getBigTrades({
        since,
        min_notional: Math.min(settings.bigtrade_min_volume_usd_futures, settings.bigtrade_min_volume_usd_spot),
        min_move_pct: settings.bigtrade_min_percent,
        limit: BIGTRADE_HISTORY_LIMIT,
      })
      const history = items
        .filter((item) => isExchangeEnabled(item.exchange, item.market_type))
        .map(buildBigTradeRow)
        .filter(passesFilters)
      if (history.length === 0) return
      mergeHistory(history)
    } catch {
      lastHistoryAt = 0
    }
  }

  const loadHistory = (force = false): void => {
    const now = Date.now()
    if (!force && now - lastHistoryAt < HISTORY_MIN_INTERVAL_MS) return
    lastHistoryAt = now
    void backfill()
    void backfillKline()
    void backfillBigTrades()
  }

  const syncSubscriptions = (): void => {
    if (!isLive.value) return

    const filters = buildFilters()
    const wantAggtrade = settings.sec1_enabled && filters.length > 0
    const wantKline = (settings.min1_enabled || settings.min5_enabled) && filters.length > 0
    const baseAssets = settings.only_assets.length > 0 ? [...settings.only_assets] : undefined
    const nextKey = `${filtersKey(filters)}|${settings.only_assets.join(',')}`

    if (wantAggtrade) {
      if (aggtradeKey !== nextKey) {
        realtimeWsClient.send({
          type: 'subscribe',
          channel: 'impulse.aggtrade',
          subscription_id: AGGTRADE_SUB_ID,
          filters,
          base_assets: baseAssets,
        })
        aggtradeKey = nextKey
      }
    } else if (aggtradeKey !== '') {
      realtimeWsClient.send({ type: 'unsubscribe', channel: 'impulse.aggtrade', subscription_id: AGGTRADE_SUB_ID })
      aggtradeKey = ''
    }

    const wantBigTrade = settings.bigtrade_enabled && filters.length > 0
    const bigTradeNextKey = `${nextKey}|${settings.bigtrade_min_volume_usd_futures}|${settings.bigtrade_min_volume_usd_spot}|${settings.bigtrade_min_percent}`

    if (wantBigTrade) {
      if (bigtradeKey !== bigTradeNextKey) {
        unsubscribeBigTrade()
        const futuresFilters = filters.filter((filter) => filter.market_type !== 'spot')
        const spotFilters = filters.filter((filter) => filter.market_type === 'spot')
        if (futuresFilters.length > 0) {
          realtimeWsClient.send({
            type: 'subscribe',
            channel: 'bigtrade.detected',
            subscription_id: BIGTRADE_FUTURES_SUB_ID,
            filters: futuresFilters,
            base_assets: baseAssets,
            min_amount: settings.bigtrade_min_volume_usd_futures,
            min_move: settings.bigtrade_min_percent > 0 ? settings.bigtrade_min_percent : undefined,
          })
        }
        if (spotFilters.length > 0) {
          realtimeWsClient.send({
            type: 'subscribe',
            channel: 'bigtrade.detected',
            subscription_id: BIGTRADE_SPOT_SUB_ID,
            filters: spotFilters,
            base_assets: baseAssets,
            min_amount: settings.bigtrade_min_volume_usd_spot,
            min_move: settings.bigtrade_min_percent > 0 ? settings.bigtrade_min_percent : undefined,
          })
        }
        bigtradeKey = bigTradeNextKey
      }
    } else if (bigtradeKey !== '') {
      unsubscribeBigTrade()
      bigtradeKey = ''
    }

    if (wantKline) {
      if (klineKey !== nextKey) {
        realtimeWsClient.send({
          type: 'subscribe',
          channel: 'impulse.kline',
          subscription_id: KLINE_SUB_ID,
          filters,
          base_assets: baseAssets,
        })
        klineKey = nextKey
      }
    } else if (klineKey !== '') {
      realtimeWsClient.send({ type: 'unsubscribe', channel: 'impulse.kline', subscription_id: KLINE_SUB_ID })
      klineKey = ''
    }
  }

  const offOpen = realtimeWsClient.onOpen(() => {
    aggtradeKey = ''
    klineKey = ''
    bigtradeKey = ''
    syncSubscriptions()
    loadHistory()
  })

  const onVisibilityChange = (): void => {
    if (document.hidden) return
    loadHistory()
  }

  document.addEventListener('visibilitychange', onVisibilityChange)

  const stopWatch = watch(settings, syncSubscriptions, { deep: true })

  realtimeWsClient.connect()

  syncSubscriptions()
  loadHistory()

  const historyKey = computed(() => [
    settings.sec1_enabled,
    settings.min1_enabled,
    settings.min5_enabled,
    settings.bigtrade_enabled,
    settings.bigtrade_min_percent,
    settings.bigtrade_min_volume_usd_futures,
    settings.bigtrade_min_volume_usd_spot,
    settings.exchanges.binance_futures,
    settings.exchanges.bybit_linear,
    settings.exchanges.okx_swap,
    settings.exchanges.binance_spot,
    settings.exchanges.bybit_spot,
    settings.exchanges.okx_spot,
    settings.exchanges.gate_futures,
    settings.exchanges.gate_spot,
    settings.exchanges.aster_futures,
    settings.exchanges.aster_spot,
    settings.exchanges.bitget_futures,
    settings.exchanges.bitget_spot,
    settings.exchanges.kucoin_futures,
    settings.exchanges.kucoin_spot,
    settings.exchanges.hyperliquid_futures,
  ].map(Number).join(','))

  const stopHistoryWatch = watch(historyKey, () => {
    loadHistory(true)
  })

  onBeforeUnmount(() => {
    if (aggtradeKey !== '') {
      realtimeWsClient.send({ type: 'unsubscribe', channel: 'impulse.aggtrade', subscription_id: AGGTRADE_SUB_ID })
    }
    if (klineKey !== '') {
      realtimeWsClient.send({ type: 'unsubscribe', channel: 'impulse.kline', subscription_id: KLINE_SUB_ID })
    }
    if (bigtradeKey !== '') unsubscribeBigTrade()
    document.removeEventListener('visibilitychange', onVisibilityChange)
    offStatus()
    offMessage()
    offOpen()
    stopWatch()
    stopHistoryWatch()
  })

  const rawRows = computed<ScalpingEventRow[]>(() => received.value.filter(passesFilters))

  const rows = computed<ScalpingEventRow[]>(() => {
    const merged = mergeScalpingImpulseRows(rawRows.value, settings.merge)
    return merged.length > MAX_ROWS ? merged.slice(0, MAX_ROWS) : merged
  })

  return { rows, rawRows, isLive }
}
