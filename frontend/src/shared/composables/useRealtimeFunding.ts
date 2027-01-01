import { computed, isRef, onBeforeUnmount, ref, shallowRef, triggerRef, watch, type Ref } from 'vue'
import { apiClient } from '@/shared/api'
import type { Exchange } from '@/shared/api'
import { EXCHANGE_FILTER_MAP, toExchangeKey, toMarketKey } from '@/shared/lib/exchange'
import {
  realtimeWsClient,
  type FundingUpdatePayload,
  type RealtimeIncomingMessage,
} from '@/shared/ws'

export interface FundingEntry {
  symbol: string
  baseAsset: string
  exchange: Exchange
  rate: number
  nextFundingTime: number
  updatedAt: number
}

const fundingByKey = shallowRef<Record<string, FundingEntry>>({})
const loadedExchanges = new Set<Exchange>()
const loadingExchanges = new Set<Exchange>()
const subscribedExchanges = new Set<Exchange>()
const desiredExchanges = new Set<Exchange>()
const refreshingExchanges = new Set<Exchange>()
const refreshTimers = new Map<Exchange, ReturnType<typeof setTimeout>>()
const consumers = ref(0)
const nowMs = ref(Date.now())

const REFRESH_INITIAL_DELAY_MS = 3000
const REFRESH_BACKOFF_FACTOR = 2
const REFRESH_MAX_ATTEMPTS = 5

let countdownTimer: ReturnType<typeof setInterval> | null = null
let offMessage: (() => void) | null = null
let offOpen: (() => void) | null = null

const isFundingMessage = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'funding.updated'; payload: FundingUpdatePayload } =>
  msg.type === 'funding.updated' && typeof (msg as Record<string, unknown>).payload === 'object'

let fundingTriggerFrame = 0

const applyEntry = (entry: FundingEntry): void => {
  fundingByKey.value[toMarketKey(entry.exchange, entry.symbol)] = entry
  if (fundingTriggerFrame !== 0) return
  fundingTriggerFrame = requestAnimationFrame(() => {
    fundingTriggerFrame = 0
    triggerRef(fundingByKey)
  })
}

const fetchAndApplySnapshot = async (exchange: Exchange): Promise<void> => {
  const filter = EXCHANGE_FILTER_MAP[exchange]
  const items = await apiClient.getFundingSnapshot(filter.exchange, filter.market_type)
  const next = { ...fundingByKey.value }
  for (const item of items) {
    const exchangeKey = toExchangeKey(item.exchange, item.market_type)
    if (!exchangeKey) continue
    next[toMarketKey(exchangeKey, item.symbol)] = {
      symbol: item.symbol.toUpperCase(),
      baseAsset: item.base_asset.toUpperCase(),
      exchange: exchangeKey,
      rate: item.rate,
      nextFundingTime: item.next_funding_time,
      updatedAt: item.updated_at,
    }
  }
  fundingByKey.value = next
}

const loadSnapshot = async (exchange: Exchange): Promise<void> => {
  if (loadedExchanges.has(exchange) || loadingExchanges.has(exchange)) return
  loadingExchanges.add(exchange)
  try {
    await fetchAndApplySnapshot(exchange)
    loadedExchanges.add(exchange)
  } catch {
    // ignore — фронт покажет «—», следующий вызов попробует снова
  } finally {
    loadingExchanges.delete(exchange)
  }
}

const subscribeFunding = (exchange: Exchange): void => {
  if (subscribedExchanges.has(exchange)) return
  const filter = EXCHANGE_FILTER_MAP[exchange]
  realtimeWsClient.send({
    type: 'subscribe',
    channel: 'funding.updated',
    filters: [filter],
  })
  subscribedExchanges.add(exchange)
}

const ensureGlobalListeners = (): void => {
  if (offMessage) return
  offMessage = realtimeWsClient.onMessage((message) => {
    if (!isFundingMessage(message)) return
    const p = message.payload
    const exchangeKey = toExchangeKey(p.exchange, p.market_type)
    if (!exchangeKey) return
    applyEntry({
      symbol: p.symbol.toUpperCase(),
      baseAsset: p.base_asset.toUpperCase(),
      exchange: exchangeKey,
      rate: p.rate,
      nextFundingTime: p.next_funding_time,
      updatedAt: p.timestamp,
    })
  }, ['funding.updated'])
  offOpen = realtimeWsClient.onOpen(() => {
    subscribedExchanges.clear()
    for (const ex of desiredExchanges) subscribeFunding(ex)
  })
}

const hasElapsedEntry = (exchange: Exchange, now: number): boolean => {
  for (const entry of Object.values(fundingByKey.value)) {
    if (entry.exchange === exchange && entry.nextFundingTime <= now) return true
  }
  return false
}

const finishRefresh = (exchange: Exchange): void => {
  const timer = refreshTimers.get(exchange)
  if (timer) clearTimeout(timer)
  refreshTimers.delete(exchange)
  refreshingExchanges.delete(exchange)
}

const runRefresh = (exchange: Exchange, attempt: number, delay: number): void => {
  const timer = setTimeout(() => {
    void (async () => {
      if (!hasElapsedEntry(exchange, Date.now())) {
        finishRefresh(exchange)
        return
      }
      await fetchAndApplySnapshot(exchange).catch(() => undefined)
      if (!hasElapsedEntry(exchange, Date.now()) || attempt >= REFRESH_MAX_ATTEMPTS) {
        finishRefresh(exchange)
        return
      }
      runRefresh(exchange, attempt + 1, delay * REFRESH_BACKOFF_FACTOR)
    })()
  }, delay)
  refreshTimers.set(exchange, timer)
}

const startRefresh = (exchange: Exchange): void => {
  if (refreshingExchanges.has(exchange)) return
  refreshingExchanges.add(exchange)
  runRefresh(exchange, 1, REFRESH_INITIAL_DELAY_MS)
}

const startCountdownTimer = (): void => {
  if (countdownTimer) return
  countdownTimer = setInterval(() => {
    const now = Date.now()
    nowMs.value = now
    for (const entry of Object.values(fundingByKey.value)) {
      if (entry.nextFundingTime <= now) startRefresh(entry.exchange)
    }
  }, 1000)
}

const stopGlobals = (): void => {
  if (fundingTriggerFrame !== 0) {
    cancelAnimationFrame(fundingTriggerFrame)
    fundingTriggerFrame = 0
  }
  if (countdownTimer) {
    clearInterval(countdownTimer)
    countdownTimer = null
  }
  for (const timer of refreshTimers.values()) clearTimeout(timer)
  refreshTimers.clear()
  refreshingExchanges.clear()
  if (offMessage) {
    offMessage()
    offMessage = null
  }
  if (offOpen) {
    offOpen()
    offOpen = null
  }
}

const ensureExchange = (ex: Exchange): void => {
  if (ex !== 'binance_futures' && ex !== 'bybit_futures' && ex !== 'okx_swap' && ex !== 'aster_futures' && ex !== 'gate_futures' && ex !== 'bitget_futures' && ex !== 'kucoin_futures' && ex !== 'hyperliquid_futures') return
  desiredExchanges.add(ex)
  void loadSnapshot(ex)
  realtimeWsClient.connect()
  if (realtimeWsClient.getStatus() === 'open') {
    subscribeFunding(ex)
  }
}

export const useRealtimeFunding = (
  exchangeInput: Exchange | Ref<Exchange>,
  options?: { enabled?: Ref<boolean> },
) => {
  const exchangeRef: Ref<Exchange> = isRef(exchangeInput) ? exchangeInput : ref(exchangeInput)
  const isEnabled = (): boolean => options?.enabled?.value ?? true

  consumers.value += 1

  const activate = (): void => {
    ensureGlobalListeners()
    startCountdownTimer()
    ensureExchange(exchangeRef.value)
  }

  if (isEnabled()) activate()

  watch(exchangeRef, (next) => {
    if (!isEnabled()) return
    ensureExchange(next)
  })

  if (options?.enabled) {
    watch(options.enabled, (enabled) => {
      if (enabled) activate()
    })
  }

  const getFunding = (symbol: string): FundingEntry | null => {
    const entry = fundingByKey.value[toMarketKey(exchangeRef.value, symbol)]
    return entry ?? null
  }

  const getRate = (symbol: string): number | null => getFunding(symbol)?.rate ?? null
  const getNextFundingTime = (symbol: string): number | null =>
    getFunding(symbol)?.nextFundingTime ?? null

  const getCountdownMs = (symbol: string): number | null => {
    const next = getNextFundingTime(symbol)
    if (next === null) return null
    return Math.max(0, next - nowMs.value)
  }

  onBeforeUnmount(() => {
    consumers.value -= 1
    if (consumers.value <= 0) {
      consumers.value = 0
      stopGlobals()
    }
  })

  return {
    getFunding,
    getRate,
    getNextFundingTime,
    getCountdownMs,
    nowMs: computed(() => nowMs.value),
  }
}

export const useFundingClock = () => {
  consumers.value += 1
  startCountdownTimer()

  onBeforeUnmount(() => {
    consumers.value -= 1
    if (consumers.value <= 0) {
      consumers.value = 0
      stopGlobals()
    }
  })

  return {
    nowMs: computed(() => nowMs.value),
  }
}

export const useFundingList = () => {
  consumers.value += 1
  ensureGlobalListeners()
  startCountdownTimer()

  for (const ex of Object.keys(EXCHANGE_FILTER_MAP) as Exchange[]) {
    ensureExchange(ex)
  }

  const entries = computed<FundingEntry[]>(() => Object.values(fundingByKey.value))

  const getCountdownMs = (entry: FundingEntry): number =>
    Math.max(0, entry.nextFundingTime - nowMs.value)

  onBeforeUnmount(() => {
    consumers.value -= 1
    if (consumers.value <= 0) {
      consumers.value = 0
      stopGlobals()
    }
  })

  return {
    entries,
    getCountdownMs,
    nowMs: computed(() => nowMs.value),
  }
}
