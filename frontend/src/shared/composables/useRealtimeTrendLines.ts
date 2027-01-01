import { onBeforeUnmount, ref, shallowRef } from 'vue'
import type { ChartTrendLine } from '@/shared/api/types'
import type { ExchangeFilter } from '@/shared/lib/exchange'
import {
  realtimeWsClient,
  type RealtimeIncomingMessage,
  type WsConnectionStatus,
} from '@/shared/ws'

const TRENDLINE_CHANNEL = 'trendline'

const generateSubscriptionId = (): string => {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `sub-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
}

const isTrendlineMessage = (
  message: RealtimeIncomingMessage,
): message is RealtimeIncomingMessage & { type: 'trendline'; payload: Record<string, unknown> } =>
  message.type === 'trendline' && typeof (message as Record<string, unknown>).payload === 'object'

export interface TrendlineSubscribeOptions {
  symbol?: string
  filters?: ExchangeFilter[]
}

export const useRealtimeTrendLines = (options?: { autoConnect?: boolean }) => {
  const autoConnect = options?.autoConnect ?? true
  const subscriptionId = generateSubscriptionId()

  const status = ref<WsConnectionStatus>(realtimeWsClient.getStatus())
  const items = shallowRef<ChartTrendLine[]>([])
  const isSubscribed = ref(false)
  const currentOptions = ref<TrendlineSubscribeOptions | null>(null)

  const offStatus = realtimeWsClient.onStatus((nextStatus) => {
    status.value = nextStatus
  })

  const matchesFilters = (p: Record<string, unknown>): boolean => {
    const filters = currentOptions.value?.filters
    if (!filters || filters.length === 0) return true
    const exchange = String(p.exchange ?? '')
    const marketType = String(p.market_type ?? '')
    return filters.some((f) => f.exchange === exchange && f.market_type === marketType)
  }

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (!isTrendlineMessage(message)) return
    const p = message.payload as Record<string, unknown>
    const symbol = String(p.symbol ?? '')
    if (currentOptions.value?.symbol && symbol !== currentOptions.value.symbol) return
    if (!matchesFilters(p)) return
    items.value = Array.isArray(p.lines) ? (p.lines as ChartTrendLine[]) : []
  }, [TRENDLINE_CHANNEL])

  const offOpen = realtimeWsClient.onOpen(() => {
    if (!isSubscribed.value) return
    realtimeWsClient.send({
      type: 'subscribe',
      channel: TRENDLINE_CHANNEL,
      subscription_id: subscriptionId,
      symbol: currentOptions.value?.symbol,
      filters: currentOptions.value?.filters,
    })
  })

  if (autoConnect) {
    realtimeWsClient.connect()
  }

  onBeforeUnmount(() => {
    offStatus()
    offMessage()
    offOpen()
  })

  const replaceFromApi = (next: ChartTrendLine[]): void => {
    items.value = [...next]
  }

  const subscribe = (opts?: TrendlineSubscribeOptions): void => {
    const nextOpts = opts ?? null
    isSubscribed.value = true
    currentOptions.value = nextOpts
    if (status.value === 'open') {
      realtimeWsClient.send({
        type: 'subscribe',
        channel: TRENDLINE_CHANNEL,
        subscription_id: subscriptionId,
        symbol: nextOpts?.symbol,
        filters: nextOpts?.filters,
      })
      return
    }
    realtimeWsClient.connect()
  }

  const unsubscribe = (): void => {
    const wasSubscribed = isSubscribed.value
    isSubscribed.value = false
    currentOptions.value = null
    items.value = []
    if (wasSubscribed && (status.value === 'open' || status.value === 'connecting' || status.value === 'reconnecting')) {
      realtimeWsClient.send({ type: 'unsubscribe', channel: TRENDLINE_CHANNEL, subscription_id: subscriptionId })
    }
  }

  return {
    status,
    items,
    isSubscribed,
    replaceFromApi,
    subscribe,
    unsubscribe,
  }
}
