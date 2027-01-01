import { onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import {
  BINANCE_FUTURES_WS_BASE,
  BINANCE_AGGTRADES_MAX_DEPTH_MS,
} from '@/shared/exchanges/binanceFutures'
import { runtimeConfig } from '@/shared/config/runtime'

interface Options {
  symbol: Ref<string>
  historyEnabled?: Ref<boolean>
  keepRawTrades?: Ref<boolean>
  initialWindowMs?: number
  moreWindowMs?: number
  gapFallbackWindowMs?: number
}

export interface AggTradeRecord {
  aggId: number
  timeMs: number
  price: number
  priceStr: string
  qty: number
  qtyStr: string
  isBuyerMaker: boolean
}

interface AggTradeEvent {
  e: string
  s: string
  a: number
  p: string
  q: string
  T: number
  m: boolean
}

interface RestAggTrade {
  a: number
  p: string
  q: string
  f: number
  l: number
  T: number
  m: boolean
}

interface CombinedStreamMessage {
  stream?: string
  data?: AggTradeEvent
}

interface WindowFetchResult {
  trades: RestAggTrade[]
  oldestTimeMs: number | null
  oldestAggId: number | null
  reachedDepthLimit: boolean
  rateLimited: boolean
  retryAfterMs: number
}

const DEFAULT_INITIAL_WINDOW_MS = 60 * 60 * 1000
const DEFAULT_MORE_WINDOW_MS = 60 * 60 * 1000
const DEFAULT_GAP_FALLBACK_WINDOW_MS = 5 * 60 * 1000
const RECONNECT_INITIAL_DELAY_MS = 1000
const RECONNECT_MAX_DELAY_MS = 30_000
const RAW_BUFFER_MAX_TRADES = 20_000
const HISTORY_LOAD_COOLDOWN_MS = 500
const RATE_LIMIT_FALLBACK_COOLDOWN_MS = 60_000
const RAW_COMMIT_THROTTLE_MS = 200

const AGG_TRADES_ENDPOINT = `${runtimeConfig.apiBaseUrl}/v1/binance/futures/agg-trades`

export const useBinanceAggTrade1s = (options: Options) => {
  const rawTrades = shallowRef<AggTradeRecord[]>([])
  const isConnected = shallowRef(false)
  const isLoadingHistory = shallowRef(false)
  const canLoadMoreHistory = shallowRef(true)

  const initialWindowMs = options.initialWindowMs ?? DEFAULT_INITIAL_WINDOW_MS
  const moreWindowMs = options.moreWindowMs ?? DEFAULT_MORE_WINDOW_MS
  const gapFallbackWindowMs = options.gapFallbackWindowMs ?? DEFAULT_GAP_FALLBACK_WINDOW_MS

  let activeWs: WebSocket | null = null
  let activeSymbol = ''
  let historyAbort: AbortController | null = null
  let firstWsAggId: number | null = null
  let firstWsTimeMs: number | null = null
  let lastKnownAggId: number | null = null
  let lastKnownTimeMs: number | null = null
  let liveRawBuffer: AggTradeRecord[] = []
  let historyRawBuffer: AggTradeRecord[] = []
  let historyOldestTimeMs: number | null = null
  let historyOldestAggId: number | null = null
  let nextHistoryLoadAllowedAt = 0
  let rawCommitTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectDelay = RECONNECT_INITIAL_DELAY_MS
  let stopped = false

  const isRawEnabled = (): boolean => (options.keepRawTrades?.value ?? false) || isHistoryEnabled()

  const commitRaw = (): void => {
    rawCommitTimer = null
    rawTrades.value = historyRawBuffer.concat(liveRawBuffer)
  }

  const scheduleRawCommit = (): void => {
    if (rawCommitTimer !== null) return
    rawCommitTimer = setTimeout(commitRaw, RAW_COMMIT_THROTTLE_MS)
  }

  const cancelRawCommit = (): void => {
    if (rawCommitTimer !== null) {
      clearTimeout(rawCommitTimer)
      rawCommitTimer = null
    }
  }

  const restTradesToRecords = (trades: RestAggTrade[]): AggTradeRecord[] => {
    const out: AggTradeRecord[] = []
    for (const t of trades) {
      const price = Number(t.p)
      const qty = Number(t.q)
      if (!Number.isFinite(price) || !Number.isFinite(qty)) continue
      out.push({ aggId: t.a, timeMs: t.T, price, priceStr: t.p, qty, qtyStr: t.q, isBuyerMaker: t.m })
    }
    return out
  }

  const isHistoryEnabled = (): boolean => options.historyEnabled?.value ?? true

  const handleLiveTrade = (event: AggTradeEvent): void => {
    if (event.e !== 'aggTrade') return
    const price = Number(event.p)
    const qty = Number(event.q)
    if (!Number.isFinite(price) || !Number.isFinite(qty)) return
    if (firstWsAggId === null) {
      firstWsAggId = event.a
      firstWsTimeMs = event.T
      if (isHistoryEnabled()) {
        const ctrl = new AbortController()
        historyAbort = ctrl
        if (lastKnownAggId === null || lastKnownTimeMs === null) {
          void loadInitialHistory(activeSymbol, event.a, event.T, ctrl.signal)
        } else {
          const gapMs = event.T - lastKnownTimeMs
          if (gapMs > gapFallbackWindowMs) {
            historyRawBuffer = []
            liveRawBuffer = []
            historyOldestTimeMs = null
            historyOldestAggId = null
            canLoadMoreHistory.value = true
            rawTrades.value = []
            void loadInitialHistory(activeSymbol, event.a, event.T, ctrl.signal)
          } else {
            historyRawBuffer = historyRawBuffer.concat(liveRawBuffer)
            liveRawBuffer = []
            if (gapMs > 0) {
              void loadGapFill(activeSymbol, event.a, event.T, lastKnownTimeMs, ctrl.signal)
            } else if (isRawEnabled()) {
              scheduleRawCommit()
            }
          }
        }
      }
    }
    lastKnownAggId = event.a
    lastKnownTimeMs = event.T
    if (isRawEnabled()) {
      liveRawBuffer.push({
        aggId: event.a,
        timeMs: event.T,
        price,
        priceStr: event.p,
        qty,
        qtyStr: event.q,
        isBuyerMaker: event.m,
      })
      if (liveRawBuffer.length > RAW_BUFFER_MAX_TRADES) {
        liveRawBuffer.splice(0, liveRawBuffer.length - RAW_BUFFER_MAX_TRADES)
      }
      scheduleRawCommit()
    }
  }

  const fetchWindow = async (
    symbol: string,
    fromMs: number,
    toMs: number,
    boundaryAggId: number | null,
    signal: AbortSignal,
  ): Promise<WindowFetchResult> => {
    const minTime = Date.now() - BINANCE_AGGTRADES_MAX_DEPTH_MS
    const result: WindowFetchResult = {
      trades: [],
      oldestTimeMs: null,
      oldestAggId: null,
      reachedDepthLimit: false,
      rateLimited: false,
      retryAfterMs: 0,
    }
    if (toMs <= minTime) {
      result.reachedDepthLimit = true
      return result
    }
    if (fromMs < minTime) fromMs = minTime
    if (toMs <= fromMs) {
      result.reachedDepthLimit = true
      return result
    }

    const url = new URL(AGG_TRADES_ENDPOINT, window.location.origin)
    url.searchParams.set('symbol', symbol.toUpperCase())
    url.searchParams.set('from_ms', String(fromMs))
    url.searchParams.set('to_ms', String(toMs))
    if (boundaryAggId !== null) {
      url.searchParams.set('boundary_agg_id', String(boundaryAggId))
    }

    const headers: Record<string, string> = { Accept: 'application/json' }
    const resp = await fetch(url.toString(), { signal, headers })
    if (resp.status === 429 || resp.status === 503) {
      result.rateLimited = true
      const retryAfter = resp.headers.get('Retry-After')
      const parsed = retryAfter ? Number(retryAfter) : Number.NaN
      result.retryAfterMs = Number.isFinite(parsed) && parsed > 0 ? parsed * 1000 : RATE_LIMIT_FALLBACK_COOLDOWN_MS
      return result
    }
    if (!resp.ok) {
      throw new Error(`agg-trades status ${resp.status}`)
    }
    const trades = (await resp.json()) as RestAggTrade[]
    result.trades = trades
    if (trades.length === 0) {
      if (fromMs <= minTime) result.reachedDepthLimit = true
      return result
    }
    result.oldestTimeMs = trades[0].T
    result.oldestAggId = trades[0].a
    if (fromMs <= minTime) result.reachedDepthLimit = true
    return result
  }

  const loadInitialHistory = async (
    symbol: string,
    boundaryAggId: number,
    boundaryTimeMs: number,
    signal: AbortSignal,
  ): Promise<void> => {
    if (!symbol) return
    isLoadingHistory.value = true
    try {
      const toMs = boundaryTimeMs - 1
      const fromMs = toMs - initialWindowMs
      const result = await fetchWindow(symbol, fromMs, toMs, boundaryAggId, signal)
      if (signal.aborted) return
      if (isRawEnabled()) historyRawBuffer = restTradesToRecords(result.trades)
      historyOldestTimeMs = result.oldestTimeMs ?? fromMs
      historyOldestAggId = result.oldestAggId
      if (result.reachedDepthLimit) canLoadMoreHistory.value = false
      if (result.rateLimited) nextHistoryLoadAllowedAt = Date.now() + result.retryAfterMs
      if (isRawEnabled()) scheduleRawCommit()
    } catch (err) {
      if (signal.aborted) return
      console.error('1s history initial load failed', err)
    } finally {
      if (!signal.aborted) isLoadingHistory.value = false
    }
  }

  const loadGapFill = async (
    symbol: string,
    boundaryAggId: number,
    boundaryTimeMs: number,
    lastKnownT: number,
    signal: AbortSignal,
  ): Promise<void> => {
    if (!symbol) return
    isLoadingHistory.value = true
    try {
      const fromMs = lastKnownT + 1
      const toMs = boundaryTimeMs - 1
      if (toMs <= fromMs) return
      const result = await fetchWindow(symbol, fromMs, toMs, boundaryAggId, signal)
      if (signal.aborted) return
      if (result.trades.length > 0 && isRawEnabled()) {
        historyRawBuffer = historyRawBuffer.concat(restTradesToRecords(result.trades))
        scheduleRawCommit()
      }
    } catch (err) {
      if (signal.aborted) return
      console.error('1s history gap-fill failed', err)
    } finally {
      if (!signal.aborted) isLoadingHistory.value = false
    }
  }

  const loadMoreHistory = async (): Promise<void> => {
    if (stopped) return
    if (!activeSymbol) return
    if (isLoadingHistory.value || !canLoadMoreHistory.value) return
    if (Date.now() < nextHistoryLoadAllowedAt) return
    if (historyOldestTimeMs === null) return

    const minTime = Date.now() - BINANCE_AGGTRADES_MAX_DEPTH_MS
    if (historyOldestTimeMs <= minTime) {
      canLoadMoreHistory.value = false
      return
    }

    const symbol = activeSymbol
    const ctrl = new AbortController()
    historyAbort = ctrl
    isLoadingHistory.value = true
    try {
      const toMs = historyOldestTimeMs - 1
      const fromMs = toMs - moreWindowMs
      const result = await fetchWindow(symbol, fromMs, toMs, null, ctrl.signal)
      if (ctrl.signal.aborted) return
      if (result.trades.length === 0) {
        if (result.reachedDepthLimit) canLoadMoreHistory.value = false
        if (result.rateLimited) nextHistoryLoadAllowedAt = Date.now() + result.retryAfterMs
        else {
          historyOldestTimeMs = fromMs
        }
        return
      }
      if (isRawEnabled()) historyRawBuffer = restTradesToRecords(result.trades).concat(historyRawBuffer)
      historyOldestTimeMs = result.oldestTimeMs ?? fromMs
      historyOldestAggId = result.oldestAggId
      if (result.reachedDepthLimit) canLoadMoreHistory.value = false
      if (result.rateLimited) nextHistoryLoadAllowedAt = Date.now() + result.retryAfterMs
      if (isRawEnabled()) scheduleRawCommit()
    } catch (err) {
      if (ctrl.signal.aborted) return
      console.error('1s history load-more failed', err)
    } finally {
      if (nextHistoryLoadAllowedAt <= Date.now()) {
        nextHistoryLoadAllowedAt = Date.now() + HISTORY_LOAD_COOLDOWN_MS
      }
      if (!ctrl.signal.aborted) isLoadingHistory.value = false
    }
  }

  const cleanupSocket = (): void => {
    if (reconnectTimer) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
    if (activeWs) {
      activeWs.onopen = null
      activeWs.onmessage = null
      activeWs.onerror = null
      activeWs.onclose = null
      try {
        activeWs.close()
      } catch {
        // ignore
      }
      activeWs = null
    }
    isConnected.value = false
    firstWsAggId = null
    firstWsTimeMs = null
  }

  const cancelHistory = (): void => {
    if (historyAbort) {
      historyAbort.abort()
      historyAbort = null
    }
    isLoadingHistory.value = false
  }

  const connect = (symbol: string): void => {
    cleanupSocket()
    if (!symbol) return
    const stream = `${symbol.toLowerCase()}@aggTrade`
    const url = `${BINANCE_FUTURES_WS_BASE}?streams=${stream}`
    const ws = new WebSocket(url)
    activeWs = ws
    ws.onopen = () => {
      if (ws !== activeWs) return
      isConnected.value = true
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
    }
    ws.onmessage = (ev: MessageEvent<string>) => {
      if (ws !== activeWs) return
      let parsed: CombinedStreamMessage
      try {
        parsed = JSON.parse(ev.data) as CombinedStreamMessage
      } catch {
        return
      }
      if (parsed.data) handleLiveTrade(parsed.data)
    }
    ws.onerror = () => {
      // close handler will trigger reconnect
    }
    ws.onclose = () => {
      if (ws !== activeWs) return
      isConnected.value = false
      activeWs = null
      if (stopped) return
      const delay = reconnectDelay
      reconnectDelay = Math.min(reconnectDelay * 2, RECONNECT_MAX_DELAY_MS)
      reconnectTimer = setTimeout(() => {
        reconnectTimer = null
        if (!stopped && activeSymbol) connect(activeSymbol)
      }, delay)
    }
  }

  const reset = (): void => {
    cancelHistory()
    cancelRawCommit()
    liveRawBuffer = []
    historyRawBuffer = []
    firstWsAggId = null
    firstWsTimeMs = null
    lastKnownAggId = null
    lastKnownTimeMs = null
    historyOldestTimeMs = null
    historyOldestAggId = null
    nextHistoryLoadAllowedAt = 0
    canLoadMoreHistory.value = true
    rawTrades.value = []
  }

  watch(
    () => options.symbol.value,
    (next) => {
      activeSymbol = next
      reset()
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      if (next) connect(next)
    },
    { immediate: true },
  )

  if (options.historyEnabled !== undefined) {
    watch(options.historyEnabled, (next) => {
      if (next && firstWsAggId !== null && firstWsTimeMs !== null && historyOldestTimeMs === null) {
        const ctrl = new AbortController()
        historyAbort = ctrl
        void loadInitialHistory(activeSymbol, firstWsAggId, firstWsTimeMs, ctrl.signal)
      } else if (!next) {
        cancelHistory()
      }
    })
  }

  const forceReconnect = (): void => {
    if (stopped) return
    if (!activeSymbol) return
    cleanupSocket()
    reconnectDelay = RECONNECT_INITIAL_DELAY_MS
    connect(activeSymbol)
  }

  const onVisibilityResume = (): void => {
    if (typeof document === 'undefined') return
    if (document.visibilityState !== 'visible') return
    forceReconnect()
  }

  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onVisibilityResume)
  }

  onBeforeUnmount(() => {
    stopped = true
    cancelHistory()
    cancelRawCommit()
    cleanupSocket()
    if (typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', onVisibilityResume)
    }
  })

  const resetState = (): void => {
    reset()
    if (activeSymbol) connect(activeSymbol)
  }

  return {
    rawTrades,
    isConnected,
    isLoadingHistory,
    canLoadMoreHistory,
    loadMoreHistory,
    forceReconnect,
    resetState,
  }
}
