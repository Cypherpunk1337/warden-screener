import { EXCHANGE_FILTER_MAP } from '@/shared/lib/exchange'
import { computed, onBeforeUnmount, onMounted, shallowRef, watch, type ComputedRef, type Ref } from 'vue'
import { apiClient, type BigTradeResponse, type Exchange } from '@/shared/api'
import { matchesSubscription, realtimeWsClient, type BigTradePayload, type RealtimeIncomingMessage } from '@/shared/ws'
import { useBigTradeNotificationSettings } from '@/shared/composables/useBigTradeNotificationSettings'
import type { CandlesChartImpulseBoxInput } from '@/shared/lib/charts/controller'

const IMPULSE_BOXES_LIMIT = 600

let chartImpulseSeq = 0

const exchangeFilter = (exchange: Exchange) => EXCHANGE_FILTER_MAP[exchange]

const impulseBoxKey = (item: CandlesChartImpulseBoxInput): string =>
  `${item.time}:${item.direction}:${item.basePrice.toFixed(8)}:${item.impulsePrice.toFixed(8)}:${item.percent.toFixed(4)}:${item.netVolume ?? 'null'}`

const normalizeImpulseBoxes = (items: CandlesChartImpulseBoxInput[]): CandlesChartImpulseBoxInput[] => {
  const map = new Map<string, CandlesChartImpulseBoxInput>()
  for (const item of items) {
    if (
      !Number.isFinite(item.time)
      || !Number.isFinite(item.basePrice)
      || !Number.isFinite(item.impulsePrice)
      || !Number.isFinite(item.percent)
      || item.basePrice <= 0
      || item.impulsePrice <= 0
    ) continue
    map.set(impulseBoxKey(item), item)
  }
  return Array.from(map.values()).sort((a, b) => a.time - b.time)
}

const toBoxFromBigTrade = (item: {
  side: 'buy' | 'sell'
  first_price: number
  last_price: number
  move_pct: number
  notional: number
  timestamp: number
}): CandlesChartImpulseBoxInput | null => {
  if (item.first_price <= 0 || item.last_price <= 0) return null
  return {
    time: Math.floor(item.timestamp / 1000),
    direction: item.side === 'buy' ? 'long' : 'short',
    basePrice: item.first_price,
    impulsePrice: item.last_price,
    percent: item.move_pct,
    netVolume: item.notional,
  }
}

const isBigTradeMessage = (message: RealtimeIncomingMessage): message is RealtimeIncomingMessage & { type: 'bigtrade.detected'; payload: BigTradePayload } =>
  message.type === 'bigtrade.detected' && typeof (message as Record<string, unknown>).payload === 'object'

interface UseChartImpulsesOptions {
  exchange: Ref<Exchange> | ComputedRef<Exchange>
  symbol: Ref<string> | ComputedRef<string>
  showImpulseBoxes: Ref<boolean> | ComputedRef<boolean>
}

export const useChartImpulses = ({
  exchange,
  symbol,
  showImpulseBoxes,
}: UseChartImpulsesOptions) => {
  const impulseBoxes = shallowRef<CandlesChartImpulseBoxInput[]>([])
  const subscriptionId = `chart-bigtrade-${++chartImpulseSeq}`
  const { settings: bigTradeSettings } = useBigTradeNotificationSettings()
  let offImpulseMessage: (() => void) | null = null
  let offImpulseOpen: (() => void) | null = null
  let subscribed = false

  const minVolume = computed(() => {
    const v = Number(bigTradeSettings.chart_min_notional_usd)
    return Number.isFinite(v) && v >= 0 ? v : 0
  })

  const minMovePercent = computed(() => {
    const v = Number(bigTradeSettings.chart_min_move_percent)
    return Number.isFinite(v) && v >= 0 ? v : 0
  })

  const chartEnabled = computed(() => showImpulseBoxes.value)

  const buildSnapshot = (items: BigTradeResponse[]): CandlesChartImpulseBoxInput[] => {
    const normalizedSymbol = symbol.value.toUpperCase()
    return normalizeImpulseBoxes(
      items
        .filter((item) =>
          String(item.symbol || '').toUpperCase() === normalizedSymbol
          && item.notional >= minVolume.value
          && Math.abs(item.move_pct) >= minMovePercent.value,
        )
        .map(toBoxFromBigTrade)
        .filter((item): item is CandlesChartImpulseBoxInput => item !== null),
    )
  }

  const appendBoxes = (items: CandlesChartImpulseBoxInput[]): void => {
    if (items.length === 0) return
    const next = normalizeImpulseBoxes([...impulseBoxes.value, ...items])
    if (next.length > IMPULSE_BOXES_LIMIT) {
      next.splice(0, next.length - IMPULSE_BOXES_LIMIT)
    }
    impulseBoxes.value = next
  }

  const handleRealtimeImpulse = (message: RealtimeIncomingMessage): void => {
    if (!chartEnabled.value) return
    if (!isBigTradeMessage(message)) return
    if (!matchesSubscription(message, subscriptionId)) return
    const p = message.payload
    if (String(p.symbol || '').toUpperCase() !== symbol.value.toUpperCase()) return
    const f = exchangeFilter(exchange.value)
    if (p.exchange !== f.exchange || p.market_type !== f.market_type) return
    if (p.notional < minVolume.value) return
    if (Math.abs(p.move_pct) < minMovePercent.value) return
    const item = toBoxFromBigTrade(p)
    if (!item) return
    appendBoxes([item])
  }

  const syncListener = (): void => {
    if (chartEnabled.value) {
      if (!offImpulseMessage) {
        offImpulseMessage = realtimeWsClient.onMessage(handleRealtimeImpulse, ['bigtrade.detected'])
      }
    } else if (offImpulseMessage) {
      offImpulseMessage()
      offImpulseMessage = null
    }
  }

  const sendSubscribe = (): void => {
    realtimeWsClient.send({
      type: 'subscribe',
      channel: 'bigtrade.detected',
      subscription_id: subscriptionId,
      symbol: symbol.value,
      filters: [exchangeFilter(exchange.value)],
      min_amount: minVolume.value,
    })
  }

  const sendUnsubscribe = (): void => {
    realtimeWsClient.send({
      type: 'unsubscribe',
      channel: 'bigtrade.detected',
      subscription_id: subscriptionId,
    })
  }

  const syncSubscription = (): void => {
    if (chartEnabled.value) {
      sendSubscribe()
      subscribed = true
      if (!offImpulseOpen) {
        offImpulseOpen = realtimeWsClient.onOpen(() => {
          if (chartEnabled.value) sendSubscribe()
        })
      }
    } else if (subscribed) {
      sendUnsubscribe()
      subscribed = false
      if (offImpulseOpen) {
        offImpulseOpen()
        offImpulseOpen = null
      }
    }
  }

  const reload = async (): Promise<void> => {
    if (!chartEnabled.value) {
      impulseBoxes.value = []
      return
    }
    try {
      const items = await apiClient.getBigTrades({
        exchange: exchangeFilter(exchange.value).exchange,
        market_type: exchangeFilter(exchange.value).market_type,
        symbol: symbol.value,
        min_notional: minVolume.value || undefined,
        limit: IMPULSE_BOXES_LIMIT,
      })
      impulseBoxes.value = buildSnapshot(items)
    } catch {
      impulseBoxes.value = []
    }
  }

  watch([exchange, symbol], () => {
    syncSubscription()
    void reload()
  })

  watch(showImpulseBoxes, (enabled) => {
    syncListener()
    syncSubscription()
    if (enabled) {
      void reload()
    } else {
      impulseBoxes.value = []
    }
  })

  watch([minVolume, minMovePercent], () => {
    if (!chartEnabled.value) return
    syncSubscription()
    void reload()
  })

  onMounted(() => {
    syncListener()
    syncSubscription()
    void reload()
  })

  onBeforeUnmount(() => {
    if (offImpulseMessage) {
      offImpulseMessage()
      offImpulseMessage = null
    }
    if (subscribed) {
      sendUnsubscribe()
      subscribed = false
    }
    if (offImpulseOpen) {
      offImpulseOpen()
      offImpulseOpen = null
    }
  })

  return { impulseBoxes }
}
