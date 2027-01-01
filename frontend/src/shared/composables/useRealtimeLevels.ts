import { onBeforeUnmount, ref, shallowRef } from 'vue'
import type { ChartLevel } from '@/shared/api/types'
import type { ExchangeFilter } from '@/shared/lib/exchange'
import {
  realtimeWsClient,
  type RealtimeIncomingMessage,
  type WsConnectionStatus,
} from '@/shared/ws'

const LEVEL_CHANNELS = ['level.confirmed', 'level.touch', 'level.broken', 'level.removed']

const LEVEL_TOUCHES_LIMIT = 50

const LEVELS_LIMIT = 1_000

const capLevels = (list: ChartLevel[]): ChartLevel[] => {
  if (list.length <= LEVELS_LIMIT) return list
  const active = list.filter((item) => !item.breakout)
  if (active.length >= LEVELS_LIMIT) {
    return active.slice(-LEVELS_LIMIT)
  }
  const broken = list.filter((item) => item.breakout)
  return [...active, ...broken.slice(-(LEVELS_LIMIT - active.length))]
}

const generateSubscriptionId = (): string => {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `sub-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
}

const isLevelConfirmedMessage = (
  message: RealtimeIncomingMessage,
): message is RealtimeIncomingMessage & { type: 'level.confirmed'; payload: Record<string, unknown> } =>
  message.type === 'level.confirmed' && typeof (message as Record<string, unknown>).payload === 'object'

const isLevelTouchMessage = (
  message: RealtimeIncomingMessage,
): message is RealtimeIncomingMessage & { type: 'level.touch'; payload: Record<string, unknown> } =>
  message.type === 'level.touch' && typeof (message as Record<string, unknown>).payload === 'object'

const isLevelRemovedMessage = (
  message: RealtimeIncomingMessage,
): message is RealtimeIncomingMessage & { type: 'level.removed'; payload: Record<string, unknown> } =>
  message.type === 'level.removed' && typeof (message as Record<string, unknown>).payload === 'object'

const isLevelBrokenMessage = (
  message: RealtimeIncomingMessage,
): message is RealtimeIncomingMessage & { type: 'level.broken'; payload: Record<string, unknown> } =>
  message.type === 'level.broken' && typeof (message as Record<string, unknown>).payload === 'object'

export interface LevelSubscribeOptions {
  symbol?: string
  filters?: ExchangeFilter[]
  timeframes?: string[]
}

export const useRealtimeLevels = (options?: { autoConnect?: boolean; onResync?: () => void }) => {
  const autoConnect = options?.autoConnect ?? true
  const subscriptionId = generateSubscriptionId()

  const status = ref<WsConnectionStatus>(realtimeWsClient.getStatus())
  const levels = shallowRef<ChartLevel[]>([])
  const isSubscribed = ref(false)
  const currentOptions = ref<LevelSubscribeOptions | null>(null)

  const offStatus = realtimeWsClient.onStatus((nextStatus) => {
    status.value = nextStatus
  })

  const matchesTimeframe = (p: Record<string, unknown>): boolean => {
    const timeframes = currentOptions.value?.timeframes
    if (!timeframes || timeframes.length === 0) return true
    return timeframes.includes(String(p.timeframe ?? ''))
  }

  const matchesFilters = (p: Record<string, unknown>): boolean => {
    const filters = currentOptions.value?.filters
    if (!filters || filters.length === 0) return true
    const exchange = String(p.exchange ?? '')
    const marketType = String(p.market_type ?? '')
    return filters.some((f) => f.exchange === exchange && f.market_type === marketType)
  }

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (isLevelConfirmedMessage(message)) {
      const p = message.payload as Record<string, unknown>
      const symbol = String(p.symbol ?? '')
      if (currentOptions.value?.symbol && symbol !== currentOptions.value.symbol) return
      if (!matchesFilters(p)) return
      if (!matchesTimeframe(p)) return

      const ts = new Date(Number(p.level_timestamp)).toISOString()
      const newLevel: ChartLevel = {
        id: 0,
        exchange: String(p.exchange ?? ''),
        market_type: String(p.market_type ?? ''),
        symbol,
        timeframe: String(p.timeframe ?? ''),
        tolerance_pct: Number(p.tolerance_pct ?? 0),
        side: (p.side as 'support' | 'resistance') ?? 'support',
        breakout: false,
        price: Number(p.price),
        level_timestamp: ts,
        breakout_timestamp: null,
        touch_count: Number(p.touch_count),
        touches: [],
      }
      levels.value = capLevels([...levels.value, newLevel])
      return
    }

    if (isLevelTouchMessage(message)) {
      const p = message.payload as Record<string, unknown>
      const symbol = String(p.symbol ?? '')
      if (currentOptions.value?.symbol && symbol !== currentOptions.value.symbol) return
      if (!matchesFilters(p)) return

      if (!matchesTimeframe(p)) return

      const levelPrice = Number(p.level_price)
      const side = String(p.side ?? '')
      const timeframe = String(p.timeframe ?? '')
      const next = levels.value.map((l) => {
        if (l.symbol === symbol && l.timeframe === timeframe && l.side === side && l.price === levelPrice && !l.breakout) {
          const nextTouches = [
            ...l.touches,
            {
              candle_open_time: new Date(Number(p.candle_open_time)).toISOString(),
              event_type: 'touch',
              deviation_percent: Number(p.deviation_percent),
            },
          ]
          return {
            ...l,
            touch_count: Number(p.touch_count),
            touches: nextTouches.length > LEVEL_TOUCHES_LIMIT
              ? nextTouches.slice(-LEVEL_TOUCHES_LIMIT)
              : nextTouches,
          }
        }
        return l
      })
      levels.value = next
      return
    }

    if (isLevelRemovedMessage(message)) {
      const p = message.payload as Record<string, unknown>
      const symbol = String(p.symbol ?? '')
      if (currentOptions.value?.symbol && symbol !== currentOptions.value.symbol) return
      if (!matchesFilters(p)) return
      if (!matchesTimeframe(p)) return

      const price = Number(p.price)
      const side = String(p.side ?? '')
      const timeframe = String(p.timeframe ?? '')
      levels.value = levels.value.filter(
        (l) => !(l.symbol === symbol && l.timeframe === timeframe && l.side === side && l.price === price),
      )
      return
    }

    if (isLevelBrokenMessage(message)) {
      const p = message.payload as Record<string, unknown>
      const symbol = String(p.symbol ?? '')
      if (currentOptions.value?.symbol && symbol !== currentOptions.value.symbol) return
      if (!matchesFilters(p)) return

      if (!matchesTimeframe(p)) return

      const price = Number(p.price)
      const side = String(p.side ?? '')
      const timeframe = String(p.timeframe ?? '')
      const breakoutTs = new Date(Number(p.breakout_timestamp)).toISOString()
      const next = levels.value.map((l) => {
        if (l.symbol === symbol && l.timeframe === timeframe && l.side === side && l.price === price && !l.breakout) {
          return {
            ...l,
            breakout: true,
            breakout_timestamp: breakoutTs,
            touch_count: 0,
            touches: [],
          }
        }
        return l
      })
      levels.value = next
      return
    }
  }, LEVEL_CHANNELS)

  const offOpen = realtimeWsClient.onOpen(() => {
    if (!isSubscribed.value) return
    options?.onResync?.()
    for (const channel of LEVEL_CHANNELS) {
      realtimeWsClient.send({
        type: 'subscribe',
        channel,
        subscription_id: subscriptionId,
        symbol: currentOptions.value?.symbol,
        filters: currentOptions.value?.filters,
        timeframes: currentOptions.value?.timeframes,
      })
    }
  })

  if (autoConnect) {
    realtimeWsClient.connect()
  }

  onBeforeUnmount(() => {
    offStatus()
    offMessage()
    offOpen()
  })

  const replaceFromApi = (items: ChartLevel[]): void => {
    levels.value = capLevels([...items])
  }

  const subscribe = (opts?: LevelSubscribeOptions): void => {
    const nextOpts = opts ?? null
    isSubscribed.value = true
    currentOptions.value = nextOpts
    if (status.value === 'open') {
      for (const channel of LEVEL_CHANNELS) {
        realtimeWsClient.send({
          type: 'subscribe',
          channel,
          subscription_id: subscriptionId,
          symbol: nextOpts?.symbol,
          filters: nextOpts?.filters,
          timeframes: nextOpts?.timeframes,
        })
      }
      return
    }
    realtimeWsClient.connect()
  }

  const unsubscribe = (): void => {
    const wasSubscribed = isSubscribed.value
    isSubscribed.value = false
    currentOptions.value = null
    levels.value = []
    if (wasSubscribed && (status.value === 'open' || status.value === 'connecting' || status.value === 'reconnecting')) {
      for (const channel of LEVEL_CHANNELS) {
        realtimeWsClient.send({ type: 'unsubscribe', channel, subscription_id: subscriptionId })
      }
    }
  }

  return {
    status,
    levels,
    isSubscribed,
    replaceFromApi,
    subscribe,
    unsubscribe,
  }
}
