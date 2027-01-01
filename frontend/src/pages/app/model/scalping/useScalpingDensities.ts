import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import type { ComputedRef, Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import type { DensityEventItem, DensitySizeClass } from '@/shared/api/types'
import { buildDensityKey } from '@/shared/composables/useRealtimeDensities'
import { enteredSubscription, matchesSubscription, realtimeWsClient, type RdsDensityMessage, type RealtimeIncomingMessage } from '@/shared/ws'
import { toExchangeKey, toExchangeParams } from '@/shared/lib/exchange'
import { formatVolumeShort } from '../format'
import { densityAgeSec } from '../density/settings'
import type { ScalpingEventRow } from './mock'
import {
  SCALPING_DENSITY_EXCHANGES,
  SCALPING_DENSITY_SUBSCRIPTION_MIN_DISTANCE,
  useScalpingDensitySettings,
  type ScalpingDensityRule,
  type ScalpingDensityRuleKey,
} from './useScalpingDensitySettings'

const CHANNEL = 'density'
const SUBSCRIPTION_ID = 'scalping-density'
const MAX_ROWS = 200
const MAX_ALIVE = 20_000
const MATURE_TICK_MS = 1000

export const SCALPING_DENSITY_EVENT_LABELS: Record<ScalpingDensityRuleKey, string> = {
  appeared: 'Плотность',
  cluster: 'Завал',
  approach: 'Подход',
  erosion: 'Разъед.',
}

const CLASS_SHORT_LABELS: Record<DensitySizeClass, string> = {
  small: 'мал.',
  medium: 'сред.',
  large: 'крупн.',
}

export interface ScalpingDensityEvent {
  id: string
  rule: ScalpingDensityRuleKey
  item: DensityEventItem
  receivedAt: number
}

export interface ScalpingDensitiesApi {
  rows: ComputedRef<ScalpingEventRow[]>
  events: ComputedRef<ScalpingDensityEvent[]>
  isLive: Ref<boolean>
}

const isDensityMessage = (message: RealtimeIncomingMessage): message is RdsDensityMessage =>
  message.type === CHANNEL && typeof (message as Record<string, unknown>).payload === 'object'

const marketLetter = (marketType: string): string => (marketType === 'spot' ? 'S' : 'F')

const formatEventTime = (timestamp: number): string => {
  const date = new Date(timestamp)
  if (Number.isNaN(date.getTime())) return '—'
  const pad = (value: number): string => value.toString().padStart(2, '0')
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

const sizeClassOf = (item: DensityEventItem): DensitySizeClass => item.size_class ?? 'small'

const coveredByCluster = (item: DensityEventItem, cluster: DensityEventItem): boolean =>
  cluster.exchange === item.exchange
  && cluster.market_type === item.market_type
  && cluster.symbol === item.symbol
  && cluster.side === item.side
  && typeof cluster.price_from === 'number'
  && typeof cluster.price_to === 'number'
  && item.price >= cluster.price_from
  && item.price <= cluster.price_to

export const useScalpingDensities = (): ScalpingDensitiesApi => {
  const { settings } = useScalpingDensitySettings()

  const isLive = ref(realtimeWsClient.getStatus() === 'open')
  const log = shallowRef<ScalpingDensityEvent[]>([])

  const alive = new Map<string, DensityEventItem>()
  const clusters = new Map<string, DensityEventItem>()
  const pending = new Set<string>()

  let subscribed = false
  let lastFilterKey = ''
  let seq = 0

  const passesRule = (rule: ScalpingDensityRule, item: DensityEventItem, nowSec: number): boolean => {
    if (!rule.enabled || !rule.classes[sizeClassOf(item)]) return false
    if (item.volume_usdt < settings.min_volume_usd) return false
    const age = densityAgeSec(item.crossed_1x_at, nowSec)
    return rule.min_lifetime_sec <= 0 || (age !== null && age >= rule.min_lifetime_sec)
  }

  const push = (rule: ScalpingDensityRuleKey, item: DensityEventItem): void => {
    seq += 1
    const now = Date.now()
    const next = [{ id: `${rule}:${buildDensityKey(item)}:${now}:${seq}`, rule, item, receivedAt: now }, ...log.value]
    log.value = next.length > MAX_ROWS * 2 ? next.slice(0, MAX_ROWS * 2) : next
  }

  const insideAliveCluster = (item: DensityEventItem): boolean => {
    for (const cluster of clusters.values()) {
      if (coveredByCluster(item, cluster)) return true
    }
    return false
  }

  const tryMature = (key: string, nowSec: number): void => {
    const item = alive.get(key)
    if (item === undefined) {
      pending.delete(key)
      return
    }
    const ruleKey: ScalpingDensityRuleKey = item.kind === 'cluster' ? 'cluster' : 'appeared'
    const rule = settings.rules[ruleKey]
    if (!passesRule(rule, item, nowSec)) return
    if (Math.abs(item.distance_percent) > rule.max_distance_percent) return
    if (ruleKey === 'appeared' && insideAliveCluster(item)) return
    pending.delete(key)
    push(ruleKey, item)
  }

  const remember = (key: string, item: DensityEventItem): void => {
    if (item.kind === 'cluster') clusters.set(key, item)
    alive.set(key, item)
    if (alive.size > MAX_ALIVE) {
      const oldest = alive.keys().next().value
      if (oldest !== undefined) {
        alive.delete(oldest)
        clusters.delete(oldest)
        pending.delete(oldest)
      }
    }
  }

  const onDensity = (item: DensityEventItem, entered: boolean): void => {
    const key = buildDensityKey(item)
    const nowSec = Date.now() / 1000
    if (item.event_type !== 'disappeared' && !item.size_class) {
      alive.delete(key)
      clusters.delete(key)
      pending.delete(key)
      return
    }
    switch (item.event_type) {
      case 'disappeared':
        alive.delete(key)
        clusters.delete(key)
        pending.delete(key)
        return
      case 'approach':
        if (passesRule(settings.rules.approach, item, nowSec)) push('approach', item)
        return
      case 'erosion':
        if (passesRule(settings.rules.erosion, item, nowSec)) push('erosion', item)
        return
      default: {
        const known = alive.has(key)
        remember(key, item)
        if (!known) {
          const ruleKey: ScalpingDensityRuleKey = item.kind === 'cluster' ? 'cluster' : 'appeared'
          const age = densityAgeSec(item.crossed_1x_at, nowSec)
          const mature = age !== null && age >= settings.rules[ruleKey].min_lifetime_sec
          if (item.event_type === 'appeared' || entered || !mature) pending.add(key)
        }
        if (pending.has(key)) tryMature(key, nowSec)
      }
    }
  }

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (!isDensityMessage(message)) return
    if (!matchesSubscription(message, SUBSCRIPTION_ID)) return
    onDensity(message.payload, enteredSubscription(message, SUBSCRIPTION_ID))
  }, [CHANNEL])

  const matureTimer = setInterval(() => {
    if (pending.size === 0) return
    const nowSec = Date.now() / 1000
    for (const key of Array.from(pending)) tryMature(key, nowSec)
  }, MATURE_TICK_MS)

  const selectedExchanges = (): Exchange[] =>
    settings.exchanges.length > 0
      ? SCALPING_DENSITY_EXCHANGES.filter((key) => settings.exchanges.includes(key))
      : [...SCALPING_DENSITY_EXCHANGES]

  const subscriptionDistance = (): number => Math.max(
    SCALPING_DENSITY_SUBSCRIPTION_MIN_DISTANCE,
    settings.rules.appeared.max_distance_percent,
    settings.rules.cluster.max_distance_percent,
  )

  const filtersKey = (): string => `${selectedExchanges().join(',')}|${subscriptionDistance()}|${settings.only_assets.join(',')}`

  const unsubscribe = (): void => {
    if (!subscribed) return
    realtimeWsClient.send({ type: 'unsubscribe', channel: CHANNEL, subscription_id: SUBSCRIPTION_ID })
    subscribed = false
  }

  const syncSubscription = (): void => {
    if (realtimeWsClient.getStatus() !== 'open') return
    const key = filtersKey()
    if (subscribed && key === lastFilterKey) return
    unsubscribe()
    const filters = selectedExchanges().map((exchangeKey) => {
      const [exchange, marketType] = toExchangeParams(exchangeKey)
      return { exchange, market_type: marketType }
    })
    if (filters.length === 0) return
    realtimeWsClient.send({
      type: 'subscribe',
      channel: CHANNEL,
      subscription_id: SUBSCRIPTION_ID,
      filters,
      max_distance: subscriptionDistance(),
      base_assets: settings.only_assets.length > 0 ? [...settings.only_assets] : undefined,
      mode: 'v2',
    })
    subscribed = true
    lastFilterKey = key
  }

  const offStatus = realtimeWsClient.onStatus((status) => {
    isLive.value = status === 'open'
  })

  const offOpen = realtimeWsClient.onOpen(() => {
    subscribed = false
    lastFilterKey = ''
    syncSubscription()
  })

  syncSubscription()

  const stopFiltersWatch = watch(() => filtersKey(), syncSubscription)

  onBeforeUnmount(() => {
    clearInterval(matureTimer)
    unsubscribe()
    offMessage()
    offStatus()
    offOpen()
    stopFiltersWatch()
  })

  const passesDisplay = (event: ScalpingDensityEvent): boolean => {
    const rule = settings.rules[event.rule]
    if (!rule.enabled || !rule.classes[sizeClassOf(event.item)]) return false
    if (event.item.volume_usdt < settings.min_volume_usd) return false
    const asset = event.item.base_asset.toUpperCase()
    if (settings.only_assets.length > 0 && !settings.only_assets.includes(asset)) return false
    if (settings.ignored_assets.includes(asset)) return false
    const exchangeKey = toExchangeKey(event.item.exchange, event.item.market_type)
    if (exchangeKey === null) return false
    return settings.exchanges.length === 0 || settings.exchanges.includes(exchangeKey)
  }

  const events = computed<ScalpingDensityEvent[]>(() =>
    log.value.filter(passesDisplay).slice(0, MAX_ROWS))

  const rows = computed<ScalpingEventRow[]>(() => events.value.map((event) => {
    const item = event.item
    const isBid = item.side === 'bid'
    const distance = Math.abs(item.distance_percent)
    return {
      id: event.id,
      exchange: item.exchange,
      market: marketLetter(item.market_type),
      time: formatEventTime(event.receivedAt),
      symbol: item.base_asset.toUpperCase(),
      type: SCALPING_DENSITY_EVENT_LABELS[event.rule],
      descriptor: `${distance.toFixed(2)}% · ${CLASS_SHORT_LABELS[sizeClassOf(item)]}`,
      value: `$${formatVolumeShort(item.volume_usdt)}`,
      accent: isBid ? 'up' : 'down',
      chartExchange: toExchangeKey(item.exchange, item.market_type) ?? undefined,
      ts: event.receivedAt,
      direction: isBid ? 'long' : 'short',
      percentValue: distance,
      receivedAt: event.receivedAt,
    }
  }))

  return { rows, events, isLive }
}
