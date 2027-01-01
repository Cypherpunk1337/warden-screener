import { onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import { BINANCE_FUTURES_WS_BASE } from '@/shared/exchanges/binanceFutures'

interface Options {
  symbol: Ref<string>
  marketType?: Ref<'futures' | 'spot'>
  historyEnabled?: Ref<boolean>
}

interface Candle {
  time: number
  open: number
  high: number
  low: number
  close: number
  volume: number
}

interface BinanceWsKline {
  t?: number
  o?: string
  h?: string
  l?: string
  c?: string
  q?: string
}

interface BinanceWsPayload {
  e?: string
  k?: BinanceWsKline
  stream?: string
  data?: {
    e?: string
    ps?: string
    k?: BinanceWsKline
  }
}

interface WindowFetchResult {
  candles: Candle[]
  oldestTimeMs: number | null
  reachedEnd: boolean
  rateLimited: boolean
}

const BINANCE_CONTINUOUS_KLINES_URL = 'https://fapi.binance.com/fapi/v1/continuousKlines'
const HISTORY_REQUEST_LIMIT = 1000
const INITIAL_HISTORY_REQUESTS = 4
const MORE_HISTORY_REQUESTS = 4
const GAP_FILL_MAX_REQUESTS = 2
const SEAM_HEAL_ATTEMPTS = 8
const SEAM_HEAL_DELAY_MS = 1000
const SEAM_WINDOW_MS = 120_000
const GAP_FALLBACK_WINDOW_MS = 5 * 60 * 1000
const RECONNECT_INITIAL_DELAY_MS = 1000
const RECONNECT_MAX_DELAY_MS = 30_000
const HISTORY_LOAD_COOLDOWN_MS = 500
const CANDLES_COMMIT_THROTTLE_MS = 50
const LIVE_BUFFER_MAX_CANDLES = 7_200
const RATE_LIMIT_FALLBACK_COOLDOWN_MS = 60_000

const parseRestRow = (row: unknown): Candle | null => {
  if (!Array.isArray(row) || row.length < 8) return null
  const openTimeMs = Number(row[0])
  const open = Number(row[1])
  const high = Number(row[2])
  const low = Number(row[3])
  const close = Number(row[4])
  const volume = Number(row[7])
  if (
    !Number.isFinite(openTimeMs)
    || !Number.isFinite(open)
    || !Number.isFinite(high)
    || !Number.isFinite(low)
    || !Number.isFinite(close)
    || !Number.isFinite(volume)
  ) {
    return null
  }
  return {
    time: Math.floor(openTimeMs / 1000),
    open,
    high,
    low,
    close,
    volume,
  }
}

const parseWsKline = (kline: BinanceWsKline): Candle | null => {
  const openTimeMs = Number(kline.t)
  const open = Number(kline.o)
  const high = Number(kline.h)
  const low = Number(kline.l)
  const close = Number(kline.c)
  const volume = Number(kline.q)
  if (
    !Number.isFinite(openTimeMs)
    || !Number.isFinite(open)
    || !Number.isFinite(high)
    || !Number.isFinite(low)
    || !Number.isFinite(close)
    || !Number.isFinite(volume)
  ) {
    return null
  }
  return {
    time: Math.floor(openTimeMs / 1000),
    open,
    high,
    low,
    close,
    volume,
  }
}

export const useBinanceCandles1s = (options: Options) => {
  const isSpot = (): boolean => options.marketType?.value === 'spot'
  const candles = shallowRef<Candle[]>([])
  const isConnected = shallowRef(false)
  const isLoadingHistory = shallowRef(false)
  const canLoadMoreHistory = shallowRef(true)

  let activeWs: WebSocket | null = null
  let activeSymbol = ''
  let historyAbort: AbortController | null = null
  let firstWsTimeMs: number | null = null
  let lastKnownTimeMs: number | null = null
  let liveBuffer: Candle[] = []
  let historyBuffer: Candle[] = []
  let historyOldestTimeMs: number | null = null
  let nextHistoryLoadAllowedAt = 0
  let commitTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectDelay = RECONNECT_INITIAL_DELAY_MS
  let stopped = false

  const isHistoryEnabled = (): boolean => options.historyEnabled?.value ?? true

  const computeMerged = (): Candle[] => {
    if (liveBuffer.length === 0) return historyBuffer.slice()
    if (historyBuffer.length === 0) return liveBuffer.slice()
    const firstLiveTime = liveBuffer[0].time
    const out: Candle[] = []
    for (const c of historyBuffer) {
      if (c.time < firstLiveTime) out.push(c)
    }
    return out.concat(liveBuffer)
  }

  const commit = (): void => {
    commitTimer = null
    candles.value = computeMerged()
  }

  const scheduleCommit = (): void => {
    if (commitTimer !== null) return
    commitTimer = setTimeout(commit, CANDLES_COMMIT_THROTTLE_MS)
  }

  const cancelCommit = (): void => {
    if (commitTimer !== null) {
      clearTimeout(commitTimer)
      commitTimer = null
    }
  }

  const upsertLive = (candle: Candle): void => {
    const last = liveBuffer[liveBuffer.length - 1]
    if (last && last.time === candle.time) {
      liveBuffer[liveBuffer.length - 1] = candle
      return
    }
    if (last && candle.time < last.time) return
    liveBuffer.push(candle)
    if (liveBuffer.length > LIVE_BUFFER_MAX_CANDLES) {
      liveBuffer.splice(0, liveBuffer.length - LIVE_BUFFER_MAX_CANDLES)
    }
  }

  const fetchWindow = async (
    symbol: string,
    endTimeMs: number,
    maxRequests: number,
    stopAtMs: number | null,
    signal: AbortSignal,
  ): Promise<WindowFetchResult> => {
    const result: WindowFetchResult = {
      candles: [],
      oldestTimeMs: null,
      reachedEnd: false,
      rateLimited: false,
    }
    let cursor = endTimeMs
    for (let i = 0; i < maxRequests; i += 1) {
      const query = new URLSearchParams({
        pair: symbol,
        contractType: 'PERPETUAL',
        interval: '1s',
        limit: String(HISTORY_REQUEST_LIMIT),
        endTime: String(cursor),
      })
      if (isSpot()) { query.delete('pair'); query.delete('contractType'); query.set('symbol', symbol) }
      const url = isSpot() ? `${import.meta.env.VITE_BINANCE_SPOT_REST_URL}/api/v3/klines` : BINANCE_CONTINUOUS_KLINES_URL
      const resp = await fetch(`${url}?${query.toString()}`, { signal })
      if (resp.status === 429 || resp.status === 418) {
        result.rateLimited = true
        return result
      }
      if (!resp.ok) {
        throw new Error(`binance continuousKlines status ${resp.status}`)
      }
      const payload = (await resp.json()) as unknown
      if (!Array.isArray(payload) || payload.length === 0) {
        result.reachedEnd = true
        return result
      }
      const chunk: Candle[] = []
      let oldestInBatch = cursor
      for (const row of payload) {
        const candle = parseRestRow(row)
        if (!candle) continue
        const openTimeMs = candle.time * 1000
        if (openTimeMs < oldestInBatch) oldestInBatch = openTimeMs
        chunk.push(candle)
      }
      chunk.sort((left, right) => left.time - right.time)
      result.candles = chunk.concat(result.candles)
      result.oldestTimeMs = oldestInBatch
      cursor = oldestInBatch - 1
      if (stopAtMs !== null && oldestInBatch <= stopAtMs) return result
    }
    return result
  }

  const loadInitialHistory = async (
    symbol: string,
    boundaryTimeMs: number,
    signal: AbortSignal,
  ): Promise<void> => {
    if (!symbol) return
    isLoadingHistory.value = true
    try {
      const result = await fetchWindow(symbol, boundaryTimeMs, INITIAL_HISTORY_REQUESTS, null, signal)
      if (signal.aborted) return
      mergeIntoHistory(result.candles)
      historyOldestTimeMs = result.oldestTimeMs
      if (result.rateLimited) nextHistoryLoadAllowedAt = Date.now() + RATE_LIMIT_FALLBACK_COOLDOWN_MS
      if (result.reachedEnd || (result.oldestTimeMs === null && !result.rateLimited)) {
        canLoadMoreHistory.value = false
      }
      scheduleCommit()
    } catch (err) {
      if (signal.aborted) return
      console.error('binance 1s history initial load failed', err)
    } finally {
      if (!signal.aborted) isLoadingHistory.value = false
    }
  }

  const mergeIntoHistory = (incoming: Candle[]): void => {
    if (incoming.length === 0) return
    const merged = new Map<number, Candle>()
    for (const candle of historyBuffer) merged.set(candle.time, candle)
    for (const candle of incoming) merged.set(candle.time, candle)
    historyBuffer = Array.from(merged.values()).sort((left, right) => left.time - right.time)
  }

  const healSeam = async (
    symbol: string,
    liveStartMs: number,
    signal: AbortSignal,
  ): Promise<void> => {
    const liveStartSec = Math.floor(liveStartMs / 1000)
    for (let attempt = 0; attempt < SEAM_HEAL_ATTEMPTS; attempt += 1) {
      if (stopped || signal.aborted) return
      try {
        const result = await fetchWindow(symbol, liveStartMs, GAP_FILL_MAX_REQUESTS, liveStartMs - SEAM_WINDOW_MS, signal)
        if (signal.aborted) return
        mergeIntoHistory(result.candles)
        scheduleCommit()
        const newest = historyBuffer.length > 0 ? historyBuffer[historyBuffer.length - 1].time : null
        if (newest !== null && liveStartSec - newest <= 1) return
        if (result.rateLimited) return
      } catch (err) {
        if (signal.aborted) return
        console.error('binance 1s seam heal failed', err)
        return
      }
      await new Promise((resolve) => setTimeout(resolve, SEAM_HEAL_DELAY_MS))
    }
  }

  const loadGapFill = async (
    symbol: string,
    boundaryTimeMs: number,
    lastKnownT: number,
    signal: AbortSignal,
  ): Promise<void> => {
    if (!symbol) return
    isLoadingHistory.value = true
    try {
      const result = await fetchWindow(symbol, boundaryTimeMs, GAP_FILL_MAX_REQUESTS, lastKnownT, signal)
      if (signal.aborted) return
      if (result.candles.length > 0) {
        const merged = new Map<number, Candle>()
        for (const c of historyBuffer) merged.set(c.time, c)
        for (const c of result.candles) merged.set(c.time, c)
        historyBuffer = Array.from(merged.values()).sort((left, right) => left.time - right.time)
        scheduleCommit()
      }
      if (result.rateLimited) nextHistoryLoadAllowedAt = Date.now() + RATE_LIMIT_FALLBACK_COOLDOWN_MS
    } catch (err) {
      if (signal.aborted) return
      console.error('binance 1s history gap-fill failed', err)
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

    const ctrl = new AbortController()
    historyAbort = ctrl
    isLoadingHistory.value = true
    try {
      const result = await fetchWindow(activeSymbol, historyOldestTimeMs - 1, MORE_HISTORY_REQUESTS, null, ctrl.signal)
      if (ctrl.signal.aborted) return
      if (result.candles.length > 0) {
        historyBuffer = result.candles.concat(historyBuffer)
        scheduleCommit()
      }
      if (result.oldestTimeMs !== null) historyOldestTimeMs = result.oldestTimeMs
      if (result.reachedEnd) canLoadMoreHistory.value = false
      if (result.rateLimited) nextHistoryLoadAllowedAt = Date.now() + RATE_LIMIT_FALLBACK_COOLDOWN_MS
    } catch (err) {
      if (ctrl.signal.aborted) return
      console.error('binance 1s history load-more failed', err)
    } finally {
      if (nextHistoryLoadAllowedAt <= Date.now()) {
        nextHistoryLoadAllowedAt = Date.now() + HISTORY_LOAD_COOLDOWN_MS
      }
      if (!ctrl.signal.aborted) isLoadingHistory.value = false
    }
  }

  const handleLiveCandle = (candle: Candle, timeMs: number): void => {
    if (firstWsTimeMs === null) {
      firstWsTimeMs = timeMs
      if (isHistoryEnabled()) {
        const ctrl = new AbortController()
        historyAbort = ctrl
        if (lastKnownTimeMs === null) {
          void loadInitialHistory(activeSymbol, timeMs, ctrl.signal)
          void healSeam(activeSymbol, timeMs, ctrl.signal)
        } else {
          const gapMs = timeMs - lastKnownTimeMs
          if (gapMs > GAP_FALLBACK_WINDOW_MS) {
            historyBuffer = []
            liveBuffer = []
            historyOldestTimeMs = null
            canLoadMoreHistory.value = true
            candles.value = []
            void loadInitialHistory(activeSymbol, timeMs, ctrl.signal)
            void healSeam(activeSymbol, timeMs, ctrl.signal)
          } else {
            historyBuffer = computeMerged()
            liveBuffer = []
            if (gapMs > 1000) {
              void loadGapFill(activeSymbol, timeMs, lastKnownTimeMs, ctrl.signal)
            } else {
              scheduleCommit()
            }
          }
        }
      }
    }
    lastKnownTimeMs = timeMs
    upsertLive(candle)
    scheduleCommit()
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
      }
      activeWs = null
    }
    isConnected.value = false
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
    const stream = `${symbol.toLowerCase()}_perpetual@continuousKline_1s`
    const url = isSpot() ? `${import.meta.env.VITE_BINANCE_SPOT_WS_URL}/${symbol.toLowerCase()}@kline_1s` : `${BINANCE_FUTURES_WS_BASE}?streams=${stream}`
    const ws = new WebSocket(url)
    activeWs = ws
    ws.onopen = () => {
      if (ws !== activeWs) return
      isConnected.value = true
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
    }
    ws.onmessage = (ev: MessageEvent<string>) => {
      if (ws !== activeWs) return
      let parsed: BinanceWsPayload
      try {
        parsed = JSON.parse(ev.data) as BinanceWsPayload
      } catch {
        return
      }
      const data = parsed.data ?? parsed
      const kline = data.k
      if (data.e !== (isSpot() ? 'kline' : 'continuous_kline') || !kline) return
      const candle = parseWsKline(kline)
      if (!candle) return
      handleLiveCandle(candle, candle.time * 1000)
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
    liveBuffer = []
    historyBuffer = []
    firstWsTimeMs = null
    lastKnownTimeMs = null
    historyOldestTimeMs = null
    nextHistoryLoadAllowedAt = 0
    canLoadMoreHistory.value = true
    candles.value = []
  }

  watch(
    [() => options.symbol.value, () => options.marketType?.value],
    ([next]) => {
      activeSymbol = next
      reset()
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      if (next) connect(next)
      else cleanupSocket()
    },
    { immediate: true },
  )

  if (options.historyEnabled !== undefined) {
    watch(options.historyEnabled, (next) => {
      if (next && firstWsTimeMs !== null && historyOldestTimeMs === null) {
        const ctrl = new AbortController()
        historyAbort = ctrl
        void loadInitialHistory(activeSymbol, firstWsTimeMs, ctrl.signal)
        void healSeam(activeSymbol, firstWsTimeMs, ctrl.signal)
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

  onBeforeUnmount(() => {
    stopped = true
    cancelHistory()
    cancelCommit()
    cleanupSocket()
  })

  const resetState = (): void => {
    reset()
    if (activeSymbol) connect(activeSymbol)
  }

  return {
    candles,
    isConnected,
    isLoadingHistory,
    canLoadMoreHistory,
    loadMoreHistory,
    forceReconnect,
    resetState,
  }
}
