import { computed, onBeforeUnmount, ref, shallowRef, watch, type Ref } from 'vue'
import { apiClient } from '@/shared/api'
import type { AlertPreferences, DensityEventItem, ImpulseResponse } from '@/shared/api/types'
import { buildDensityKey } from '@/shared/composables/useRealtimeDensities'
import { useAlertPreferences } from '@/shared/composables/useAlertPreferences'
import { useBigTradeNotificationSettings } from '@/shared/composables/useBigTradeNotificationSettings'
import { resolveMergeExchange, useEventMergeSettings, type EventMergeSettings } from '@/shared/composables/useEventMergeSettings'
import {
  formatDensityNotional,
  getDensityExchangeLogo,
  getDensityMarketTypeLabel,
} from '@/shared/density'
import {
  enteredSubscription,
  matchesSubscription,
  realtimeWsClient,
  type AggtadeImpulsePayload,
  type BigTradePayload,
  type KlineImpulsePayload,
  type RdsLevelBrokenPayload,
  type RdsLevelConfirmedPayload,
  type RdsLevelTouchPayload,
  type RealtimeIncomingMessage,
  type TwapEventPayload,
  UPTICK_EXCHANGE_FILTERS,
  type UptickEventPayload,
  type WsConnectionStatus,
} from '@/shared/ws'
import { passesDensityLifetime } from './density/settings'
import { isInDensityMode, withinDensityDistance, type DensityTierMatch, type DensityView } from './density/view'

export type FeedCategory = 'density' | 'impulse' | 'bigtrade' | 'level' | 'twap' | 'uptick'

export const FEED_CATEGORIES: FeedCategory[] = ['density', 'impulse', 'bigtrade', 'level', 'twap', 'uptick']

export const FEED_CATEGORY_LABELS: Record<FeedCategory, string> = {
  density: 'Плотности',
  impulse: 'Импульсы',
  bigtrade: 'Участники',
  level: 'Уровни',
  twap: 'TWAP',
  uptick: 'Аптики',
}

export type FeedAccent = 'up' | 'down' | 'neutral'

export interface FeedEvent {
  id: string
  category: FeedCategory
  baseAsset: string
  symbol: string
  marketType: string
  exchange: string
  exchangeLogo: string
  marketTypeLabel: string
  ts: number
  color: string
  typeLabel: string
  descriptor: string
  percent: string
  value: string
  accent: FeedAccent
  mergeKey?: string
  mergedExchanges?: string[]
  impulseVolume?: number
  impulsePercent?: number
  amount?: number
  movePercent?: number
  levels?: number
  subtype?: string
  impulseKind?: string
  durationMinutes?: number
}

const MAX_EVENTS = 200
const IMPULSE_BACKFILL_WINDOW_SEC = 3600
const DENSITY_BACKFILL_LIMIT = 60
const DENSITY_MATURE_CHECK_MS = 5000

const CATEGORY_CHANNELS: Record<FeedCategory, string[]> = {
  density: ['density'],
  impulse: ['impulse.aggtrade', 'impulse.kline'],
  bigtrade: ['bigtrade.detected'],
  level: ['level.confirmed', 'level.touch', 'level.broken'],
  twap: ['twap.started', 'twap.finished', 'twap.terminated'],
  uptick: ['uptick.pinned'],
}

const TYPE_LABELS: Record<FeedCategory, string> = {
  density: 'Плотность',
  impulse: 'Импульс',
  bigtrade: 'Участник',
  level: 'Уровень',
  twap: 'TWAP',
  uptick: 'Аптик',
}

const SIDE_LABELS: Record<'support' | 'resistance', string> = {
  support: 'поддержка',
  resistance: 'сопротивление',
}

const stripQuote = (symbol: string): string => {
  const s = symbol.toUpperCase()
  for (const q of ['USDT', 'USDC', 'USD']) {
    if (s.endsWith(q) && s.length > q.length) return s.slice(0, -q.length)
  }
  return s
}

const formatPct = (v: number): string => `${v > 0 ? '+' : ''}${v.toFixed(2)}%`

const formatPrice = (v: number): string => {
  if (!Number.isFinite(v)) return '—'
  const abs = Math.abs(v)
  if (abs >= 1000) return v.toFixed(2)
  if (abs >= 1) return v.toFixed(4)
  return v.toPrecision(6)
}

const normalizeTwapSide = (raw: string): 'buy' | 'sell' =>
  raw === 'sell' || raw === 'A' ? 'sell' : 'buy'

const passesAggtradeThresholds = (
  s: AlertPreferences,
  netVolume: number,
  distance: number,
): boolean =>
  netVolume >= s.aggtrade_min_volume_usd && Math.abs(distance) >= s.aggtrade_min_percent

const determineDensityTier = (item: DensityEventItem, view: DensityView): DensityTierMatch | null => {
  if (!withinDensityDistance(item.distance_percent, view)) return null
  return view.classify({
    exchange: item.exchange,
    marketType: item.market_type,
    baseAsset: item.base_asset,
    volumeUsdt: item.volume_usdt,
    baseSize: item.base_size,
    sizeClass: item.size_class,
    isCluster: item.kind === 'cluster',
  })
}

const formatDensityMultiplier = (tier: DensityTierMatch, item: DensityEventItem, view: DensityView): string => {
  const value = tier.multiplier ?? item.ratio
  if (typeof value !== 'number' || !Number.isFinite(value) || value <= 0) return ''
  const text = value < 10 ? value.toFixed(1) : String(Math.round(value))
  return ` · ×${text} ${view.mode === 'legacy' ? 'к базовой плотности' : 'к средней заявке'}`
}

const buildDensityEvent = (item: DensityEventItem, view: DensityView): FeedEvent | null => {
  const tier = determineDensityTier(item, view)
  if (!tier) return null
  const ts = item.crossed_1x_at && Number.isFinite(item.crossed_1x_at) ? Math.round(item.crossed_1x_at * 1000) : Date.now()
  return {
    id: `density:${item.exchange}:${item.market_type}:${item.symbol}:${item.side}:${item.price}:${ts}`,
    category: 'density',
    baseAsset: item.base_asset,
    symbol: item.symbol,
    marketType: item.market_type,
    exchange: item.exchange,
    exchangeLogo: getDensityExchangeLogo(item.exchange),
    marketTypeLabel: getDensityMarketTypeLabel(item.market_type),
    ts,
    color: tier.color,
    typeLabel: TYPE_LABELS.density,
    descriptor: `${item.kind === 'cluster' ? 'завал · ' : ''}${tier.label.toLowerCase()}${formatDensityMultiplier(tier, item, view)} · ${item.side === 'bid' ? 'bid' : 'ask'}`,
    percent: formatPct(item.distance_percent),
    value: formatDensityNotional(item.volume_usdt),
    accent: item.side === 'bid' ? 'up' : 'down',
    amount: item.volume_usdt,
    movePercent: item.distance_percent,
  }
}

const buildDensitySignalEvent = (
  item: DensityEventItem,
  view: DensityView,
  kind: 'approach' | 'erosion',
): FeedEvent | null => {
  const tier = determineDensityTier(item, view)
  if (!tier) return null
  const ts = Date.now()
  const sideLabel = item.side === 'bid' ? 'bid' : 'ask'
  return {
    id: `density:${kind}:${item.exchange}:${item.market_type}:${item.symbol}:${item.side}:${item.price}:${ts}`,
    category: 'density',
    baseAsset: item.base_asset,
    symbol: item.symbol,
    marketType: item.market_type,
    exchange: item.exchange,
    exchangeLogo: getDensityExchangeLogo(item.exchange),
    marketTypeLabel: getDensityMarketTypeLabel(item.market_type),
    ts,
    color: tier.color,
    typeLabel: TYPE_LABELS.density,
    descriptor: `${kind === 'approach' ? `подход${item.kind === 'cluster' ? ' к завалу' : ''}` : 'разъедание'} · ${tier.label.toLowerCase()}${formatDensityMultiplier(tier, item, view)} · ${sideLabel}`,
    percent: kind === 'approach' ? formatPct(item.distance_percent) : '',
    value: formatDensityNotional(item.volume_usdt),
    accent: item.side === 'bid' ? 'up' : 'down',
    amount: item.volume_usdt,
    movePercent: item.distance_percent,
  }
}

const buildAggtradeEvent = (p: AggtadeImpulsePayload): FeedEvent => {
  const accent: FeedAccent = p.direction === 'long' ? 'up' : p.direction === 'short' ? 'down' : 'neutral'
  return {
    id: `impulse:aggtrade:${p.exchange}:${p.market_type}:${p.symbol}:${p.timestamp}`,
    category: 'impulse',
    baseAsset: p.base_asset,
    symbol: p.symbol,
    marketType: p.market_type,
    exchange: p.exchange,
    exchangeLogo: getDensityExchangeLogo(p.exchange),
    marketTypeLabel: getDensityMarketTypeLabel(p.market_type),
    ts: p.timestamp,
    color: accent === 'up' ? 'var(--app-success)' : accent === 'down' ? 'var(--app-danger)' : 'var(--app-muted)',
    typeLabel: TYPE_LABELS.impulse,
    descriptor: '',
    percent: formatPct(p.distance),
    value: formatDensityNotional(p.net_volume),
    accent,
    mergeKey: `aggtrade:${p.base_asset}:${p.direction}`,
    impulseVolume: p.net_volume,
    impulsePercent: p.distance,
    amount: p.net_volume,
    movePercent: p.distance,
    impulseKind: '1s',
  }
}

const buildKlineEvent = (p: KlineImpulsePayload): FeedEvent => {
  const accent: FeedAccent = p.direction === 'long' ? 'up' : p.direction === 'short' ? 'down' : 'neutral'
  return {
    id: `impulse:kline:${p.interval}:${p.exchange}:${p.market_type}:${p.symbol}:${p.timestamp}`,
    category: 'impulse',
    baseAsset: p.base_asset,
    symbol: p.symbol,
    marketType: p.market_type,
    exchange: p.exchange,
    exchangeLogo: getDensityExchangeLogo(p.exchange),
    marketTypeLabel: getDensityMarketTypeLabel(p.market_type),
    ts: p.timestamp,
    color: accent === 'up' ? 'var(--app-success)' : accent === 'down' ? 'var(--app-danger)' : 'var(--app-muted)',
    typeLabel: TYPE_LABELS.impulse,
    descriptor: `свеча ${p.interval}`,
    percent: formatPct(p.percent),
    value: '',
    movePercent: p.percent,
    impulseKind: p.interval,
    accent,
    mergeKey: `kline:${p.interval}:${p.base_asset}:${p.direction}`,
  }
}

const buildBigTradeEvent = (p: BigTradePayload): FeedEvent => {
  const accent: FeedAccent = p.side === 'buy' ? 'up' : 'down'
  return {
    id: `bigtrade:${p.exchange}:${p.market_type}:${p.symbol}:${p.timestamp}:${p.first_price}`,
    category: 'bigtrade',
    baseAsset: p.base_asset || stripQuote(p.symbol),
    symbol: p.symbol,
    marketType: p.market_type,
    exchange: p.exchange,
    exchangeLogo: getDensityExchangeLogo(p.exchange),
    marketTypeLabel: getDensityMarketTypeLabel(p.market_type),
    ts: p.timestamp,
    color: accent === 'up' ? 'var(--app-success)' : 'var(--app-danger)',
    typeLabel: TYPE_LABELS.bigtrade,
    descriptor: `${p.side === 'buy' ? 'покупка' : 'продажа'} · ${p.levels} ур.`,
    percent: formatPct(p.move_pct),
    value: formatDensityNotional(p.notional),
    amount: p.notional,
    movePercent: p.move_pct,
    levels: p.levels,
    accent,
  }
}

const buildLevelConfirmedEvent = (p: RdsLevelConfirmedPayload): FeedEvent => {
  const accent: FeedAccent = p.side === 'support' ? 'up' : 'down'
  return {
    id: `level:confirmed:${p.exchange}:${p.market_type}:${p.symbol}:${p.side}:${p.price}:${p.level_timestamp}`,
    category: 'level',
    baseAsset: stripQuote(p.symbol),
    symbol: p.symbol,
    marketType: p.market_type,
    exchange: p.exchange,
    exchangeLogo: getDensityExchangeLogo(p.exchange),
    marketTypeLabel: getDensityMarketTypeLabel(p.market_type),
    ts: p.level_timestamp,
    color: accent === 'up' ? 'var(--app-success)' : 'var(--app-danger)',
    typeLabel: TYPE_LABELS.level,
    descriptor: `подтверждён · ${SIDE_LABELS[p.side]}`,
    percent: '',
    value: formatPrice(p.price),
    subtype: 'confirmed',
    accent,
  }
}

const buildLevelTouchEvent = (p: RdsLevelTouchPayload): FeedEvent => ({
  id: `level:touch:${p.exchange}:${p.market_type}:${p.symbol}:${p.side}:${p.level_price}:${p.candle_open_time}`,
  category: 'level',
  baseAsset: stripQuote(p.symbol),
  symbol: p.symbol,
  marketType: p.market_type,
  exchange: p.exchange,
  exchangeLogo: getDensityExchangeLogo(p.exchange),
  marketTypeLabel: getDensityMarketTypeLabel(p.market_type),
  ts: p.candle_open_time,
  color: 'var(--app-accent)',
  typeLabel: TYPE_LABELS.level,
  descriptor: `касание · ${SIDE_LABELS[p.side]}`,
  percent: formatPct(p.deviation_percent),
  value: formatPrice(p.level_price),
  subtype: 'touch',
  accent: 'neutral',
})

const buildLevelBrokenEvent = (p: RdsLevelBrokenPayload): FeedEvent => {
  const accent: FeedAccent = p.side === 'support' ? 'down' : 'up'
  return {
    id: `level:broken:${p.exchange}:${p.market_type}:${p.symbol}:${p.side}:${p.price}:${p.breakout_timestamp}`,
    category: 'level',
    baseAsset: stripQuote(p.symbol),
    symbol: p.symbol,
    marketType: p.market_type,
    exchange: p.exchange,
    exchangeLogo: getDensityExchangeLogo(p.exchange),
    marketTypeLabel: getDensityMarketTypeLabel(p.market_type),
    ts: p.breakout_timestamp,
    color: accent === 'up' ? 'var(--app-success)' : 'var(--app-danger)',
    typeLabel: TYPE_LABELS.level,
    descriptor: `пробой · ${SIDE_LABELS[p.side]}`,
    percent: '',
    value: formatPrice(p.price),
    subtype: 'broken',
    accent,
  }
}

const buildTwapEvent = (kind: 'started' | 'finished' | 'terminated', p: TwapEventPayload): FeedEvent => {
  const side = normalizeTwapSide(p.side)
  const kindLabel = kind === 'started' ? 'старт' : kind === 'finished' ? 'финиш' : 'прерван'
  return {
    id: `twap:${kind}:${p.twap_id}:${p.ts}`,
    category: 'twap',
    baseAsset: p.coin,
    symbol: '',
    marketType: '',
    exchange: p.exchange,
    exchangeLogo: '',
    marketTypeLabel: 'HL',
    ts: p.ts,
    color: side === 'buy' ? 'var(--app-success)' : 'var(--app-danger)',
    typeLabel: TYPE_LABELS.twap,
    descriptor: `${kindLabel} · ${side === 'buy' ? 'BUY' : 'SELL'}`,
    percent: '',
    value: formatDensityNotional(p.total_ntl),
    amount: p.total_ntl,
    durationMinutes: p.minutes,
    accent: side === 'buy' ? 'up' : 'down',
  }
}

const buildUptickEvent = (p: UptickEventPayload): FeedEvent => {
  const accent: FeedAccent = p.direction === 'up' ? 'up' : 'down'
  const dirLabel = p.direction === 'up' ? 'вверх' : 'вниз'
  return {
    id: `uptick:${p.exchange}:${p.market_type}:${p.symbol}:${p.timestamp}`,
    category: 'uptick',
    baseAsset: p.base_asset,
    symbol: p.symbol,
    marketType: p.market_type,
    exchange: p.exchange,
    exchangeLogo: getDensityExchangeLogo(p.exchange),
    marketTypeLabel: getDensityMarketTypeLabel(p.market_type),
    ts: p.timestamp,
    color: accent === 'up' ? 'var(--app-success)' : 'var(--app-danger)',
    typeLabel: TYPE_LABELS.uptick,
    descriptor: `${dirLabel} · стена ${formatDensityNotional(p.wall_usd)} · имб x${Math.round(p.imb)}`,
    percent: '',
    value: formatPrice(p.price),
    amount: p.wall_usd,
    accent,
  }
}

interface UseEventFeedOptions {
  enabledCategories: Ref<FeedCategory[]>
  densityView: Ref<DensityView>
  mergeOverride?: Ref<EventMergeSettings>
}

export const useEventFeed = ({ enabledCategories, densityView, mergeOverride }: UseEventFeedOptions) => {
  const { settings: alertPreferences } = useAlertPreferences()
  const { settings: bigTradeSettings } = useBigTradeNotificationSettings()
  const { settings: globalMergeSettings } = useEventMergeSettings()
  const mergeSettings = computed<EventMergeSettings>(() => mergeOverride?.value ?? globalMergeSettings)
  const status = ref<WsConnectionStatus>(realtimeWsClient.getStatus())
  const events = shallowRef<FeedEvent[]>([])

  const baseId = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? `event-feed-${crypto.randomUUID()}`
    : `event-feed-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
  const subscribedChannels = new Set<string>()
  const ids = new Set<string>()

  let pending: FeedEvent[] = []
  let rafId = 0
  const maturingDensities = new Map<string, DensityEventItem>()
  const announcedDensities = new Set<string>()

  const densityItemKey = buildDensityKey

  const isDensityMature = (item: DensityEventItem): boolean =>
    passesDensityLifetime(item.crossed_1x_at, densityView.value.minLifetimeSec, Date.now() / 1000)

  const isEnabled = (category: FeedCategory): boolean => enabledCategories.value.includes(category)

  const flushPending = (): void => {
    rafId = 0
    if (pending.length === 0) return
    const incoming = pending
    pending = []
    const unseen: FeedEvent[] = []
    for (let i = incoming.length - 1; i >= 0; i -= 1) {
      const event = incoming[i]
      if (ids.has(event.id)) continue
      ids.add(event.id)
      unseen.push(event)
    }
    if (unseen.length === 0) return
    const fresh = applyExchangeMerge(unseen)
    if (fresh.length === 0) return
    const next = [...fresh, ...events.value]
    if (next.length > MAX_EVENTS) {
      for (const dropped of next.splice(MAX_EVENTS)) ids.delete(dropped.id)
    }
    events.value = next
  }

  const scheduleFlush = (): void => {
    if (rafId !== 0) return
    if (typeof requestAnimationFrame === 'undefined') {
      flushPending()
      return
    }
    rafId = requestAnimationFrame(flushPending)
  }

  const pushEvent = (event: FeedEvent): void => {
    pending.push(event)
    if (pending.length > MAX_EVENTS) {
      pending.splice(0, pending.length - MAX_EVENTS)
    }
    scheduleFlush()
  }

  const applyExchangeMerge = (incoming: FeedEvent[]): FeedEvent[] => {
    if (!mergeSettings.value.enabled) return incoming
    const windowMs = mergeSettings.value.window_sec * 1000
    const kept: FeedEvent[] = []

    for (const event of incoming) {
      if (!event.mergeKey) {
        kept.push(event)
        continue
      }
      const twin = [...events.value, ...kept].find((existing) => {
        if (existing.mergeKey !== event.mergeKey) return false
        if ((existing.marketType === 'spot') !== (event.marketType === 'spot')) return false
        if (Math.abs(existing.ts - event.ts) > windowMs) return false
        const represented = existing.mergedExchanges ?? [existing.exchange]
        return !represented.includes(event.exchange)
      })
      if (!twin) {
        kept.push({ ...event, mergedExchanges: [event.exchange] })
        continue
      }
      const exchanges = twin.mergedExchanges ?? [twin.exchange]
      if (!exchanges.includes(event.exchange)) {
        twin.mergedExchanges = [...exchanges, event.exchange]
      }
      const primary = resolveMergeExchange(event.exchange, event.marketType)
      const twinPrimary = resolveMergeExchange(twin.exchange, twin.marketType)
      if (primary === mergeSettings.value.primary_exchange && twinPrimary !== mergeSettings.value.primary_exchange) {
        twin.exchange = event.exchange
        twin.exchangeLogo = event.exchangeLogo
        twin.marketType = event.marketType
        twin.marketTypeLabel = event.marketTypeLabel
        twin.symbol = event.symbol
        twin.value = event.value
        twin.descriptor = event.descriptor
      }
    }

    events.value = [...events.value]
    return kept
  }

  const mergeBatch = (batch: FeedEvent[]): void => {
    const unseen = batch.filter((e) => !ids.has(e.id))
    if (unseen.length === 0) return
    for (const e of unseen) ids.add(e.id)
    const fresh = applyExchangeMerge(unseen)
    if (fresh.length === 0) return
    const next = [...events.value, ...fresh].sort((a, b) => b.ts - a.ts)
    if (next.length > MAX_EVENTS) {
      for (const dropped of next.splice(MAX_EVENTS)) ids.delete(dropped.id)
    }
    events.value = next
  }

  const dropCategory = (category: FeedCategory): void => {
    pending = pending.filter((e) => e.category !== category)
    const next = events.value.filter((e) => {
      if (e.category !== category) return true
      ids.delete(e.id)
      return false
    })
    events.value = next
  }

  const offMessage = realtimeWsClient.onMessage((message: RealtimeIncomingMessage) => {
    const type = message.type
    if (type === 'density' && isEnabled('density')) {
      if (!matchesSubscription(message, `${baseId}:density`)) return
      const payload = (message as Record<string, unknown>).payload as DensityEventItem | undefined
      if (!payload || typeof payload !== 'object') return
      const et = payload.event_type
      if (et === 'approach' || et === 'erosion') {
        if (!isDensityMature(payload)) return
        const signalEvent = buildDensitySignalEvent(payload, densityView.value, et)
        if (signalEvent) pushEvent(signalEvent)
        return
      }
      const key = densityItemKey(payload)
      if (et === 'disappeared') {
        maturingDensities.delete(key)
        announcedDensities.delete(key)
        return
      }
      if (!isInDensityMode(payload, densityView.value.mode) || announcedDensities.has(key)) return
      if (et && et !== 'appeared' && !(et === 'updated' && enteredSubscription(message, `${baseId}:density`))) return
      announcedDensities.add(key)
      if (!isDensityMature(payload)) {
        maturingDensities.set(key, payload)
        return
      }
      const event = buildDensityEvent(payload, densityView.value)
      if (event) pushEvent(event)
      return
    }
    if (type === 'impulse.aggtrade' && isEnabled('impulse')) {
      const payload = (message as Record<string, unknown>).payload as AggtadeImpulsePayload | undefined
      if (
        payload
        && typeof payload === 'object'
        && passesAggtradeThresholds(alertPreferences, payload.net_volume, payload.distance)
      ) {
        pushEvent(buildAggtradeEvent(payload))
      }
      return
    }
    if (type === 'impulse.kline' && isEnabled('impulse')) {
      const payload = (message as Record<string, unknown>).payload as KlineImpulsePayload | undefined
      if (payload && typeof payload === 'object') pushEvent(buildKlineEvent(payload))
      return
    }
    if (type === 'bigtrade.detected' && isEnabled('bigtrade')) {
      const payload = (message as Record<string, unknown>).payload as BigTradePayload | undefined
      if (
        payload
        && typeof payload === 'object'
        && payload.notional >= bigTradeSettings.min_notional_usd
        && Math.abs(payload.move_pct) >= bigTradeSettings.min_move_percent
        && !bigTradeSettings.ignored_assets.includes((payload.base_asset || '').toUpperCase())
      ) {
        pushEvent(buildBigTradeEvent(payload))
      }
      return
    }
    if (type === 'level.confirmed' && isEnabled('level')) {
      const payload = (message as Record<string, unknown>).payload as RdsLevelConfirmedPayload | undefined
      if (payload && typeof payload === 'object') pushEvent(buildLevelConfirmedEvent(payload))
      return
    }
    if (type === 'level.touch' && isEnabled('level')) {
      const payload = (message as Record<string, unknown>).payload as RdsLevelTouchPayload | undefined
      if (payload && typeof payload === 'object') pushEvent(buildLevelTouchEvent(payload))
      return
    }
    if (type === 'level.broken' && isEnabled('level')) {
      const payload = (message as Record<string, unknown>).payload as RdsLevelBrokenPayload | undefined
      if (payload && typeof payload === 'object') pushEvent(buildLevelBrokenEvent(payload))
      return
    }
    if ((type === 'twap.started' || type === 'twap.finished' || type === 'twap.terminated') && isEnabled('twap')) {
      const payload = (message as Record<string, unknown>).payload as TwapEventPayload | undefined
      if (payload && typeof payload === 'object') {
        const kind = type === 'twap.started' ? 'started' : type === 'twap.finished' ? 'finished' : 'terminated'
        pushEvent(buildTwapEvent(kind, payload))
      }
      return
    }
    if (type === 'uptick.pinned' && isEnabled('uptick')) {
      const payload = (message as Record<string, unknown>).payload as UptickEventPayload | undefined
      if (payload && typeof payload === 'object') pushEvent(buildUptickEvent(payload))
    }
  })

  const subscribeChannel = (channel: string): void => {
    realtimeWsClient.send({
      type: 'subscribe',
      channel,
      subscription_id: `${baseId}:${channel}`,
      ...(channel === 'density'
        ? { event_types: ['appeared', 'disappeared', 'approach', 'erosion'], mode: densityView.value.mode, density_filter: densityView.value.serverFilter }
        : {}),
      ...(channel === 'uptick.pinned' ? { filters: UPTICK_EXCHANGE_FILTERS } : {}),
      ...(channel === 'bigtrade.detected' ? { min_amount: bigTradeSettings.min_notional_usd } : {}),
    })
  }

  const unsubscribeChannel = (channel: string): void => {
    realtimeWsClient.send({ type: 'unsubscribe', channel, subscription_id: `${baseId}:${channel}` })
  }

  const syncSubscriptions = (): void => {
    if (status.value !== 'open') return
    const desired = new Set<string>()
    for (const category of enabledCategories.value) {
      for (const channel of CATEGORY_CHANNELS[category]) desired.add(channel)
    }
    for (const channel of subscribedChannels) {
      if (!desired.has(channel)) {
        unsubscribeChannel(channel)
        subscribedChannels.delete(channel)
      }
    }
    for (const channel of desired) {
      if (!subscribedChannels.has(channel)) {
        subscribeChannel(channel)
        subscribedChannels.add(channel)
      }
    }
  }

  const backfillDensities = async (): Promise<void> => {
    try {
      const view = densityView.value
      const items = await apiClient.getActiveDensities(view.mode)
      const batch: FeedEvent[] = []
      items.sort((a, b) => (b.crossed_1x_at ?? 0) - (a.crossed_1x_at ?? 0))
      for (const item of items) {
        const key = densityItemKey(item)
        announcedDensities.add(key)
        if (!isDensityMature(item)) {
          maturingDensities.set(key, item)
          continue
        }
        if (batch.length >= DENSITY_BACKFILL_LIMIT) continue
        const event = buildDensityEvent(item, view)
        if (event) batch.push(event)
      }
      if (isEnabled('density')) mergeBatch(batch)
    } catch {
      /* live stream still fills the feed */
    }
  }

  const backfillImpulses = async (): Promise<void> => {
    try {
      const since = Math.floor(Date.now() / 1000) - IMPULSE_BACKFILL_WINDOW_SEC
      const items: ImpulseResponse[] = await apiClient.getImpulses({ since })
      const batch = items
        .filter((item) => passesAggtradeThresholds(alertPreferences, item.net_volume, item.distance))
        .map((item) =>
          buildAggtradeEvent({
            symbol: item.symbol,
            base_asset: item.base_asset,
            exchange: item.exchange,
            market_type: item.market_type,
            direction: item.direction,
            base_price: item.base_price,
            price: item.price,
            distance: item.distance,
            timestamp: item.timestamp,
            total_buy_volume: item.total_buy_volume,
            total_sell_volume: item.total_sell_volume,
            net_volume: item.net_volume,
            trades_count: item.trades_count,
          }),
        )
      if (isEnabled('impulse')) mergeBatch(batch)
    } catch {
      /* live stream still fills the feed */
    }
  }

  const backfill = (): void => {
    if (isEnabled('density')) void backfillDensities()
    if (isEnabled('impulse')) void backfillImpulses()
  }

  const offStatus = realtimeWsClient.onStatus((s) => {
    status.value = s
  })

  const offOpen = realtimeWsClient.onOpen(() => {
    maturingDensities.clear()
    subscribedChannels.clear()
    syncSubscriptions()
  })

  const stopWatch = watch(
    enabledCategories,
    (next, prev) => {
      if (prev) {
        for (const category of prev) {
          if (!next.includes(category)) dropCategory(category)
        }
      }
      syncSubscriptions()
      const added = prev ? next.filter((c) => !prev.includes(c)) : next
      if (added.includes('density')) void backfillDensities()
      if (added.includes('impulse')) void backfillImpulses()
    },
    { deep: true },
  )

  const releaseMaturedDensities = (): void => {
    if (maturingDensities.size === 0 || !isEnabled('density')) return
    for (const [key, item] of maturingDensities) {
      if (!isDensityMature(item)) continue
      maturingDensities.delete(key)
      const event = buildDensityEvent(item, densityView.value)
      if (event) pushEvent(event)
    }
  }

  const stopFilterWatch = watch(
    () => JSON.stringify(densityView.value.serverFilter),
    () => {
      if (subscribedChannels.has('density')) subscribeChannel('density')
    },
  )

  const stopModeWatch = watch(
    () => densityView.value.mode,
    () => {
      maturingDensities.clear()
      announcedDensities.clear()
      dropCategory('density')
      if (subscribedChannels.has('density')) subscribeChannel('density')
      if (isEnabled('density')) void backfillDensities()
    },
  )

  const maturingTimer = setInterval(releaseMaturedDensities, DENSITY_MATURE_CHECK_MS)

  realtimeWsClient.connect()
  syncSubscriptions()
  backfill()

  onBeforeUnmount(() => {
    clearInterval(maturingTimer)
    maturingDensities.clear()
    if (rafId !== 0) {
      if (typeof cancelAnimationFrame !== 'undefined') cancelAnimationFrame(rafId)
      rafId = 0
    }
    for (const channel of subscribedChannels) unsubscribeChannel(channel)
    subscribedChannels.clear()
    offMessage()
    offStatus()
    offOpen()
    stopWatch()
    stopModeWatch()
    stopFilterWatch()
  })

  const clear = (): void => {
    pending = []
    if (rafId !== 0) {
      if (typeof cancelAnimationFrame !== 'undefined') cancelAnimationFrame(rafId)
      rafId = 0
    }
    ids.clear()
    events.value = []
  }

  return { events, status, clear }
}
