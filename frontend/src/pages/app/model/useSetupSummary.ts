import { onBeforeUnmount, onMounted, shallowRef, watch, type Ref } from 'vue'
import { apiClient, type Exchange, type LevelSummaryItem } from '@/shared/api'
import { realtimeWsClient } from '@/shared/ws'
import { EXCHANGE_FILTER_MAP } from '@/shared/lib/exchange'
import { SETUP_MIN_TOUCHES } from '@/shared/lib/setup'

const LEVEL_CHANNELS = ['level.confirmed', 'level.touch', 'level.broken']
const REFETCH_THROTTLE_MS = 5000

const generateSubscriptionId = (): string => {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `sub-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
}

export const useSetupSummary = (exchange: Ref<Exchange>) => {
  const subscriptionId = generateSubscriptionId()
  const summaryBySymbol = shallowRef<Record<string, LevelSummaryItem>>({})

  const reload = async (): Promise<void> => {
    const requestedExchange = exchange.value
    const { exchange: ex, market_type: mt } = EXCHANGE_FILTER_MAP[requestedExchange]
    try {
      const items = await apiClient.getLevelsSummary(ex, mt, { minTouches: SETUP_MIN_TOUCHES })
      if (exchange.value !== requestedExchange) return
      const next: Record<string, LevelSummaryItem> = {}
      for (const item of items ?? []) {
        next[item.symbol] = item
      }
      summaryBySymbol.value = next
    } catch {
      if (exchange.value === requestedExchange) summaryBySymbol.value = {}
    }
  }

  let refetchTimer: ReturnType<typeof setTimeout> | null = null
  const scheduleRefetch = (): void => {
    if (refetchTimer) return
    refetchTimer = setTimeout(() => {
      refetchTimer = null
      void reload()
    }, REFETCH_THROTTLE_MS)
  }

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (message.type !== 'level.confirmed' && message.type !== 'level.touch' && message.type !== 'level.broken') return
    const payload = (message as Record<string, unknown>).payload as { exchange?: string; market_type?: string } | undefined
    if (!payload || typeof payload !== 'object') return
    const filter = EXCHANGE_FILTER_MAP[exchange.value]
    if (payload.exchange !== filter.exchange || payload.market_type !== filter.market_type) return
    scheduleRefetch()
  })

  let sentExchange: Exchange | null = null

  const sendSubscribe = (): void => {
    const filter = EXCHANGE_FILTER_MAP[exchange.value]
    for (const channel of LEVEL_CHANNELS) {
      realtimeWsClient.send({ type: 'subscribe', channel, subscription_id: subscriptionId, filters: [filter] })
    }
    sentExchange = exchange.value
  }

  const offOpen = realtimeWsClient.onOpen(() => {
    sentExchange = null
    sendSubscribe()
  })

  watch(exchange, () => {
    if (realtimeWsClient.getStatus() === 'open' && sentExchange !== exchange.value) {
      sendSubscribe()
    }
    void reload()
  })

  onMounted(() => {
    if (realtimeWsClient.getStatus() === 'open') {
      sendSubscribe()
    } else {
      realtimeWsClient.connect()
    }
    void reload()
  })

  onBeforeUnmount(() => {
    offMessage()
    offOpen()
    if (refetchTimer) clearTimeout(refetchTimer)
  })

  return {
    summaryBySymbol,
  }
}
