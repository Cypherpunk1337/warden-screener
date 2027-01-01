import { onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'

interface Options {
  symbol: Ref<string>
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

interface OkxWsPayload {
  arg?: { channel?: string; instId?: string }
  data?: string[][]
}

interface OkxRestPayload {
  code?: string
  data?: string[][]
}

interface WindowFetchResult {
  candles: Candle[]
  oldestTsMs: number | null
  reachedEnd: boolean
  rateLimited: boolean
}

const OKX_WS_URL = 'wss://ws.okx.com:8443/ws/v5/business'
const OKX_HISTORY_CANDLES_URL = 'https://www.okx.com/api/v5/market/history-candles'
const HISTORY_REQUEST_LIMIT = 300
const INITIAL_HISTORY_REQUESTS = 12
const MORE_HISTORY_REQUESTS = 12
const GAP_FILL_MAX_REQUESTS = 4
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
const PING_INTERVAL_MS = 25_000

const parseRow = (row: string[]): Candle | null => {
  if (row.length < 9) return null
  const tsMs = Number(row[0])
  const open = Number(row[1])
  const high = Number(row[2])
  const low = Number(row[3])
  const close = Number(row[4])
  const volume = Number(row[7])
  if (
    !Number.isFinite(tsMs)
    || !Number.isFinite(open)
    || !Number.isFinite(high)
    || !Number.isFinite(low)
    || !Number.isFinite(close)
    || !Number.isFinite(volume)
  ) {
    return null
  }
  return {
    time: Math.floor(tsMs / 1000),
    open,
    high,
    low,
    close,
    volume,
  }
}

export const useOkxCandles1s = (options: Options) => {
  const candles = shallowRef<Candle[]>([])
  const isConnected = shallowRef(false)
  const isLoadingHistory = shallowRef(false)
  const canLoadMoreHistory = shallowRef(true)

  let activeWs: WebSocket | null = null
  let activeSymbol = ''
  let historyAbort: AbortController | null = null
  let firstWsTsMs: number | null = null
  let lastKnownTsMs: number | null = null
  let liveBuffer: Candle[] = []
  let historyBuffer: Candle[] = []
  let historyOldestTsMs: number | null = null
  let nextHistoryLoadAllowedAt = 0
  let commitTimer: ReturnType<typeof setTimeout> | null = null
  let pingTimer: ReturnType<typeof setInterval> | null = null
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
    instId: string,
    afterMs: number,
    maxRequests: number,
    stopAtMs: number | null,
    signal: AbortSignal,
  ): Promise<WindowFetchResult> => {
    const result: WindowFetchResult = {
      candles: [],
      oldestTsMs: null,
      reachedEnd: false,
      rateLimited: false,
    }
    let cursor = afterMs
    for (let i = 0; i < maxRequests; i += 1) {
      const query = new URLSearchParams({
        instId,
        bar: '1s',
        limit: String(HISTORY_REQUEST_LIMIT),
        after: String(cursor),
      })
      const resp = await fetch(`${OKX_HISTORY_CANDLES_URL}?${query.toString()}`, { signal })
      if (resp.status === 429) {
        result.rateLimited = true
        return result
      }
      if (!resp.ok) {
        throw new Error(`okx history-candles status ${resp.status}`)
      }
      const payload = (await resp.json()) as OkxRestPayload
      if (payload.code !== '0' || !Array.isArray(payload.data)) {
        throw new Error(`okx history-candles code ${payload.code ?? 'unknown'}`)
      }
      if (payload.data.length === 0) {
        result.reachedEnd = true
        return result
      }
      const chunk: Candle[] = []
      let oldestInBatch = cursor
      for (const row of payload.data) {
        const tsMs = Number(row[0])
        if (Number.isFinite(tsMs) && tsMs < oldestInBatch) oldestInBatch = tsMs
        const candle = parseRow(row)
        if (candle) chunk.push(candle)
      }
      chunk.reverse()
      result.candles = chunk.concat(result.candles)
      result.oldestTsMs = oldestInBatch
      cursor = oldestInBatch
      if (stopAtMs !== null && oldestInBatch <= stopAtMs) return result
    }
    return result
  }

  const loadInitialHistory = async (
    instId: string,
    boundaryTsMs: number,
    signal: AbortSignal,
  ): Promise<void> => {
    if (!instId) return
    isLoadingHistory.value = true
    try {
      const result = await fetchWindow(instId, boundaryTsMs, INITIAL_HISTORY_REQUESTS, null, signal)
      if (signal.aborted) return
      mergeIntoHistory(result.candles)
      historyOldestTsMs = result.oldestTsMs
      if (result.rateLimited) nextHistoryLoadAllowedAt = Date.now() + RATE_LIMIT_FALLBACK_COOLDOWN_MS
      if (result.reachedEnd || (result.oldestTsMs === null && !result.rateLimited)) {
        canLoadMoreHistory.value = false
      }
      scheduleCommit()
    } catch (err) {
      if (signal.aborted) return
      console.error('okx 1s history initial load failed', err)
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
    instId: string,
    liveStartMs: number,
    signal: AbortSignal,
  ): Promise<void> => {
    const liveStartSec = Math.floor(liveStartMs / 1000)
    for (let attempt = 0; attempt < SEAM_HEAL_ATTEMPTS; attempt += 1) {
      if (stopped || signal.aborted) return
      try {
        const result = await fetchWindow(instId, liveStartMs, GAP_FILL_MAX_REQUESTS, liveStartMs - SEAM_WINDOW_MS, signal)
        if (signal.aborted) return
        mergeIntoHistory(result.candles)
        scheduleCommit()
        const newest = historyBuffer.length > 0 ? historyBuffer[historyBuffer.length - 1].time : null
        if (newest !== null && liveStartSec - newest <= 1) return
        if (result.rateLimited) return
      } catch (err) {
        if (signal.aborted) return
        console.error('okx 1s seam heal failed', err)
        return
      }
      await new Promise((resolve) => setTimeout(resolve, SEAM_HEAL_DELAY_MS))
    }
  }

  const loadGapFill = async (
    instId: string,
    boundaryTsMs: number,
    lastKnownT: number,
    signal: AbortSignal,
  ): Promise<void> => {
    if (!instId) return
    isLoadingHistory.value = true
    try {
      const result = await fetchWindow(instId, boundaryTsMs, GAP_FILL_MAX_REQUESTS, lastKnownT, signal)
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
      console.error('okx 1s history gap-fill failed', err)
    } finally {
      if (!signal.aborted) isLoadingHistory.value = false
    }
  }

  const loadMoreHistory = async (): Promise<void> => {
    if (stopped) return
    if (!activeSymbol) return
    if (isLoadingHistory.value || !canLoadMoreHistory.value) return
    if (Date.now() < nextHistoryLoadAllowedAt) return
    if (historyOldestTsMs === null) return

    const ctrl = new AbortController()
    historyAbort = ctrl
    isLoadingHistory.value = true
    try {
      const result = await fetchWindow(activeSymbol, historyOldestTsMs, MORE_HISTORY_REQUESTS, null, ctrl.signal)
      if (ctrl.signal.aborted) return
      if (result.candles.length > 0) {
        historyBuffer = result.candles.concat(historyBuffer)
        scheduleCommit()
      }
      if (result.oldestTsMs !== null) historyOldestTsMs = result.oldestTsMs
      if (result.reachedEnd) canLoadMoreHistory.value = false
      if (result.rateLimited) nextHistoryLoadAllowedAt = Date.now() + RATE_LIMIT_FALLBACK_COOLDOWN_MS
    } catch (err) {
      if (ctrl.signal.aborted) return
      console.error('okx 1s history load-more failed', err)
    } finally {
      if (nextHistoryLoadAllowedAt <= Date.now()) {
        nextHistoryLoadAllowedAt = Date.now() + HISTORY_LOAD_COOLDOWN_MS
      }
      if (!ctrl.signal.aborted) isLoadingHistory.value = false
    }
  }

  const handleLiveCandle = (candle: Candle, tsMs: number): void => {
    if (firstWsTsMs === null) {
      firstWsTsMs = tsMs
      if (isHistoryEnabled()) {
        const ctrl = new AbortController()
        historyAbort = ctrl
        if (lastKnownTsMs === null) {
          void loadInitialHistory(activeSymbol, tsMs, ctrl.signal)
          void healSeam(activeSymbol, tsMs, ctrl.signal)
        } else {
          const gapMs = tsMs - lastKnownTsMs
          if (gapMs > GAP_FALLBACK_WINDOW_MS) {
            historyBuffer = []
            liveBuffer = []
            historyOldestTsMs = null
            canLoadMoreHistory.value = true
            candles.value = []
            void loadInitialHistory(activeSymbol, tsMs, ctrl.signal)
            void healSeam(activeSymbol, tsMs, ctrl.signal)
          } else {
            historyBuffer = computeMerged()
            liveBuffer = []
            if (gapMs > 1000) {
              void loadGapFill(activeSymbol, tsMs, lastKnownTsMs, ctrl.signal)
            } else {
              scheduleCommit()
            }
          }
        }
      }
    }
    lastKnownTsMs = tsMs
    upsertLive(candle)
    scheduleCommit()
  }

  const cleanupSocket = (): void => {
    if (reconnectTimer) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
    if (pingTimer) {
      clearInterval(pingTimer)
      pingTimer = null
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
    firstWsTsMs = null
  }

  const cancelHistory = (): void => {
    if (historyAbort) {
      historyAbort.abort()
      historyAbort = null
    }
    isLoadingHistory.value = false
  }

  const connect = (instId: string): void => {
    cleanupSocket()
    if (!instId) return
    const ws = new WebSocket(OKX_WS_URL)
    activeWs = ws
    ws.onopen = () => {
      if (ws !== activeWs) return
      isConnected.value = true
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      ws.send(JSON.stringify({ op: 'subscribe', args: [{ channel: 'candle1s', instId }] }))
      pingTimer = setInterval(() => {
        if (ws === activeWs && ws.readyState === WebSocket.OPEN) ws.send('ping')
      }, PING_INTERVAL_MS)
    }
    ws.onmessage = (ev: MessageEvent<string>) => {
      if (ws !== activeWs) return
      if (ev.data === 'pong') return
      let parsed: OkxWsPayload
      try {
        parsed = JSON.parse(ev.data) as OkxWsPayload
      } catch {
        return
      }
      if (parsed.arg?.channel !== 'candle1s' || parsed.arg?.instId !== instId) return
      if (!Array.isArray(parsed.data)) return
      for (const row of parsed.data) {
        const tsMs = Number(row[0])
        const candle = parseRow(row)
        if (!candle || !Number.isFinite(tsMs)) continue
        handleLiveCandle(candle, tsMs)
      }
    }
    ws.onerror = () => {
      // close handler will trigger reconnect
    }
    ws.onclose = () => {
      if (ws !== activeWs) return
      isConnected.value = false
      activeWs = null
      if (pingTimer) {
        clearInterval(pingTimer)
        pingTimer = null
      }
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
    firstWsTsMs = null
    lastKnownTsMs = null
    historyOldestTsMs = null
    nextHistoryLoadAllowedAt = 0
    canLoadMoreHistory.value = true
    candles.value = []
  }

  watch(
    () => options.symbol.value,
    (next) => {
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
      if (next && firstWsTsMs !== null && historyOldestTsMs === null) {
        const ctrl = new AbortController()
        historyAbort = ctrl
        void loadInitialHistory(activeSymbol, firstWsTsMs, ctrl.signal)
        void healSeam(activeSymbol, firstWsTsMs, ctrl.signal)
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
