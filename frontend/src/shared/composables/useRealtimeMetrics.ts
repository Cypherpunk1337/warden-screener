import { onBeforeUnmount, ref, shallowRef, triggerRef, watch, type Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import { apiClient } from '@/shared/api'
import { useSymbolsData } from './useSymbolsData'
import {
  matchesSubscription,
  realtimeWsClient,
  type MetricsStreamItem,
  type RdsMetricsCandlePayload,
  type RdsMetricsTickerPayload,
  type RealtimeIncomingMessage,
  type WsConnectionStatus,
} from '@/shared/ws'
import { EXCHANGE_FILTER_MAP, toExchangeKey, toMarketKey } from '@/shared/lib/exchange'

const isTickerMessage = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'metrics.ticker'; payload: RdsMetricsTickerPayload } =>
  msg.type === 'metrics.ticker' && typeof (msg as Record<string, unknown>).payload === 'object'

const isCandleMessage = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'metrics.candle'; payload: RdsMetricsCandlePayload } =>
  msg.type === 'metrics.candle' && typeof (msg as Record<string, unknown>).payload === 'object'

const generateSubscriptionId = (): string => {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `sub-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
}

export const useRealtimeMetrics = (
  exchange: Ref<Exchange>,
  options?: { autoConnect?: boolean; enabled?: Ref<boolean>; baseAssets?: Ref<string[]> },
) => {
  const { findSymbolByBaseAsset } = useSymbolsData()
  const autoConnect = options?.autoConnect ?? true
  const isEnabled = (): boolean => options?.enabled?.value ?? true

  const tickerSubscriptionId = `metrics-ticker-${generateSubscriptionId()}`
  const candleSubscriptionId = `metrics-candle-${generateSubscriptionId()}`

  const status = ref<WsConnectionStatus>(realtimeWsClient.getStatus())
  const error = ref<string | null>(null)
  const metricsByKey = shallowRef<Record<string, MetricsStreamItem>>({})
  const isLoading = ref(false)
  const initialLoadError = ref<string | null>(null)

  let loadRequestId = 0

  let pendingUpdates: Record<string, MetricsStreamItem> = {}
  let rafId = 0
  const flushListeners: Array<() => void> = []

  const onFlush = (handler: () => void): (() => void) => {
    flushListeners.push(handler)
    return () => {
      const idx = flushListeners.indexOf(handler)
      if (idx >= 0) flushListeners.splice(idx, 1)
    }
  }

  const REACTIVITY_FLUSH_INTERVAL_MS = 500

  let reactivityTimer: ReturnType<typeof setTimeout> | null = null

  const flushUpdates = (): void => {
    rafId = 0
    if (Object.keys(pendingUpdates).length === 0) return
    const current = metricsByKey.value
    for (const key in pendingUpdates) {
      current[key] = pendingUpdates[key]!
    }
    pendingUpdates = {}
    if (!reactivityTimer) {
      reactivityTimer = setTimeout(() => {
        reactivityTimer = null
        triggerRef(metricsByKey)
        for (const listener of flushListeners) listener()
      }, REACTIVITY_FLUSH_INTERVAL_MS)
    }
  }

  const scheduleUpdate = (key: string, item: MetricsStreamItem): void => {
    pendingUpdates[key] = item
    if (rafId === 0) {
      rafId = requestAnimationFrame(flushUpdates)
    }
  }

  const scopedSymbols = (ex: Exchange): string[] | undefined => {
    const baseAssets = options?.baseAssets?.value
    if (!baseAssets || baseAssets.length === 0) return undefined
    const symbols: string[] = []
    for (const baseAsset of baseAssets) {
      const symbol = findSymbolByBaseAsset(ex, baseAsset)
      if (symbol) symbols.push(symbol)
    }
    return symbols.length > 0 ? symbols : undefined
  }

  const loadInitialMetrics = async (ex: Exchange, merge = false): Promise<void> => {
    if (!isEnabled()) return
    loadRequestId += 1
    const currentRequestId = loadRequestId
    isLoading.value = true
    initialLoadError.value = null

    try {
      const filter = EXCHANGE_FILTER_MAP[ex]
      const items = await apiClient.getMetrics(filter.exchange, filter.market_type, scopedSymbols(ex))
      if (currentRequestId !== loadRequestId) return

      const now = Math.floor(Date.now() / 1000)
      const next: Record<string, MetricsStreamItem> = merge ? { ...metricsByKey.value } : {}
      for (const item of items) {
        const exchangeKey = toExchangeKey(item.exchange, item.market_type)
        if (!exchangeKey) continue
        const key = toMarketKey(exchangeKey, item.symbol)
        const existing = merge ? next[key] : undefined
        if (existing) {
          next[key] = {
            ...existing,
            natr: existing.natr ?? item.natr,
            natr_1m_30: existing.natr_1m_30 ?? item.natr_1m_30,
            natr_5m_14: existing.natr_5m_14 ?? item.natr_5m_14,
            range_5m: existing.range_5m ?? item.range_5m,
            correlation: existing.correlation ?? item.correlation,
            trade_count_24h: existing.trade_count_24h ?? item.trade_count_24h,
          }
          continue
        }
        const streamed = pendingUpdates[key]
        next[key] = {
          exchange: exchangeKey,
          symbol: item.symbol.toUpperCase(),
          volume_usd: streamed?.volume_usd ?? item.volume24h_usdt,
          change_24h_percent: streamed?.change_24h_percent ?? item.change24h_pct,
          natr: item.natr,
          natr_1m_30: item.natr_1m_30,
          natr_5m_14: item.natr_5m_14,
          range_5m: item.range_5m,
          correlation: item.correlation,
          trade_count_24h: streamed?.trade_count_24h ?? item.trade_count_24h,
          updated_at: streamed?.updated_at ?? now,
        }
      }
      if (!merge) pendingUpdates = {}
      metricsByKey.value = next
      for (const listener of flushListeners) listener()
    } catch (rawError) {
      if (currentRequestId !== loadRequestId) return
      if (rawError instanceof Error) {
        initialLoadError.value = rawError.message
      } else {
        initialLoadError.value = 'Failed to load metrics'
      }
    } finally {
      if (currentRequestId === loadRequestId) {
        isLoading.value = false
      }
    }
  }

  const offStatus = realtimeWsClient.onStatus((nextStatus) => {
    status.value = nextStatus
  })

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (message.type === 'error' && typeof (message as Record<string, unknown>).message === 'string') {
      error.value = (message as Record<string, unknown>).message as string
      return
    }

    if (isTickerMessage(message)) {
      if (!matchesSubscription(message, tickerSubscriptionId)) return
      const p = message.payload
      const exchangeKey = toExchangeKey(p.exchange, p.market_type)
      if (!exchangeKey || exchangeKey !== exchange.value) return

      const key = toMarketKey(exchangeKey, p.symbol)
      const existing = pendingUpdates[key] ?? metricsByKey.value[key]
      if (isLoading.value && !existing) return
      scheduleUpdate(key, {
        exchange: exchangeKey,
        symbol: p.symbol.toUpperCase(),
        volume_usd: p.volume24h_usdt,
        change_24h_percent: p.change24h_pct,
        natr: existing?.natr ?? null,
        natr_1m_30: existing?.natr_1m_30 ?? null,
        natr_5m_14: existing?.natr_5m_14 ?? null,
        range_5m: existing?.range_5m ?? null,
        correlation: existing?.correlation ?? null,
        trade_count_24h: p.trade_count_24h,
        updated_at: p.updated_at,
      })
      return
    }

    if (isCandleMessage(message)) {
      if (!matchesSubscription(message, candleSubscriptionId)) return
      const p = message.payload
      const exchangeKey = toExchangeKey(p.exchange, p.market_type)
      if (!exchangeKey || exchangeKey !== exchange.value) return

      const key = toMarketKey(exchangeKey, p.symbol)
      const existing = pendingUpdates[key] ?? metricsByKey.value[key]
      scheduleUpdate(key, {
        exchange: exchangeKey,
        symbol: p.symbol.toUpperCase(),
        volume_usd: existing?.volume_usd ?? 0,
        change_24h_percent: existing?.change_24h_percent ?? 0,
        natr: p.natr,
        natr_1m_30: p.natr_1m_30,
        natr_5m_14: p.natr_5m_14,
        range_5m: p.range_5m,
        correlation: p.correlation,
        trade_count_24h: existing?.trade_count_24h ?? null,
        updated_at: p.updated_at,
      })
    }
  }, ['metrics.ticker', 'metrics.candle', 'error'])

  let sentScopeKey: string | null = null

  const scopeKeyOf = (ex: Exchange): string =>
    `${ex}|${[...(options?.baseAssets?.value ?? [])].sort().join(',')}`

  const sendSubscriptions = (ex: Exchange): void => {
    if (!isEnabled()) return
    if (scopeKeyOf(ex) === sentScopeKey) return
    const filter = EXCHANGE_FILTER_MAP[ex]
    const baseAssets = options?.baseAssets?.value
    const scope = baseAssets && baseAssets.length > 0 ? { base_assets: baseAssets } : {}
    realtimeWsClient.send({ type: 'subscribe', channel: 'metrics.ticker', filters: [filter], ...scope, subscription_id: tickerSubscriptionId })
    realtimeWsClient.send({ type: 'subscribe', channel: 'metrics.candle', filters: [filter], ...scope, subscription_id: candleSubscriptionId })
    sentScopeKey = scopeKeyOf(ex)
  }

  const offOpen = realtimeWsClient.onOpen(() => {
    sentScopeKey = null
    sendSubscriptions(exchange.value)
  })

  const unsubscribeStreams = (): void => {
    sentScopeKey = null
    realtimeWsClient.send({ type: 'unsubscribe', channel: 'metrics.ticker', subscription_id: tickerSubscriptionId })
    realtimeWsClient.send({ type: 'unsubscribe', channel: 'metrics.candle', subscription_id: candleSubscriptionId })
  }

  const resetStream = (next: Exchange): void => {
    pendingUpdates = {}
    if (rafId !== 0) {
      cancelAnimationFrame(rafId)
      rafId = 0
    }
    metricsByKey.value = {}
    void loadInitialMetrics(next)
    if (realtimeWsClient.getStatus() === 'open') {
      sendSubscriptions(next)
    }
  }

  watch(exchange, (next) => {
    resetStream(next)
  })

  if (options?.baseAssets) {
    watch(options.baseAssets, () => {
      if (!isEnabled()) return
      if (realtimeWsClient.getStatus() !== 'open') return
      if (scopeKeyOf(exchange.value) === sentScopeKey) return
      sendSubscriptions(exchange.value)
      void loadInitialMetrics(exchange.value, true)
    })
  }

  if (options?.enabled) {
    watch(options.enabled, (enabled) => {
      if (enabled) {
        resetStream(exchange.value)
        return
      }
      unsubscribeStreams()
      metricsByKey.value = {}
      pendingUpdates = {}
    })
  }

  if (autoConnect) {
    realtimeWsClient.connect()
  }

  if (realtimeWsClient.getStatus() === 'open') {
    sendSubscriptions(exchange.value)
  }

  void loadInitialMetrics(exchange.value)

  onBeforeUnmount(() => {
    if (rafId !== 0) cancelAnimationFrame(rafId)
    if (reactivityTimer) clearTimeout(reactivityTimer)
    offStatus()
    offMessage()
    offOpen()
    unsubscribeStreams()
  })

  return {
    status,
    error,
    metricsByKey,
    onFlush,
    isLoading,
    initialLoadError,
  }
}
