import { onBeforeUnmount, ref, shallowRef, watch, type Ref } from 'vue'
import { chartDataClient } from '@/shared/api/market-data'
import type { ChartCandle, Exchange } from '@/shared/api'
import { useLiveKlineStream } from '@/shared/composables/useLiveKlineStream'
import {
  OLDER_CANDLES_CHAIN_DELAY_MS,
  RECONNECT_BACKFILL_CANDLES,
  OLDER_CANDLES_REQUEST_COOLDOWN_MS,
  resolveOlderLoadIntent,
  resolveOlderRequestLimit,
  resolveVisibleEmptyBars,
  type ChartLogicalRangePayload,
} from '@/shared/lib/charts/history'

type Timeframe = '1s' | '5s' | '15s' | '1m' | '5m' | '15m' | '1h' | '2h' | '4h' | '1d'
type ChartInterval = '1m' | '3m' | '5m' | '15m' | '30m' | '1h' | '2h' | '4h' | '6h' | '8h' | '12h' | '1d'

const SNAPSHOT_LIMIT = 500

const TIMEFRAME_SECONDS: Record<Timeframe, number> = {
  '1s': 1,
  '5s': 5,
  '15s': 15,
  '1m': 60,
  '5m': 300,
  '15m': 900,
  '1h': 3600,
  '2h': 7200,
  '4h': 14400,
  '1d': 86400,
}

const toChartInterval = (value: Timeframe): ChartInterval =>
  value === '1s' || value === '5s' || value === '15s' ? '1m' : value

const normalizeCandles = (list: ChartCandle[]): ChartCandle[] => {
  const seen = new Map<number, ChartCandle>()
  for (const c of list) seen.set(c.time, c)
  return Array.from(seen.values()).sort((a, b) => a.time - b.time)
}

export interface UseWorkspaceChartCandlesParams {
  exchange: Ref<Exchange>
  symbol: Ref<string>
  timeframe: Ref<Timeframe>
}

export const useWorkspaceChartCandles = ({ exchange, symbol, timeframe }: UseWorkspaceChartCandlesParams) => {
  const candles = shallowRef<ChartCandle[]>([])
  const isLoading = ref(false)
  const hasError = ref(false)
  const liveStreamEnabled = ref(true)

  let snapshotAbort: AbortController | null = null
  let olderAbort: AbortController | null = null
  let activeKey = ''
  let isLoadingOlder = false
  let canLoadOlder = true
  let nextOlderAllowedAt = 0
  let olderContinuationTimer: ReturnType<typeof setTimeout> | null = null
  let lastLogicalRangePayload: ChartLogicalRangePayload | null = null
  let previousFrom: number | null = null
  let isResyncing = false

  const upsertLiveCandle = (update: { candle: ChartCandle }): void => {
    if (isResyncing) return
    const list = candles.value
    const last = list[list.length - 1]
    if (!last) {
      candles.value = [update.candle]
      return
    }
    if (last.time === update.candle.time) {
      candles.value = [...list.slice(0, -1), update.candle]
      return
    }
    if (update.candle.time > last.time) {
      candles.value = normalizeCandles([...list, update.candle])
    }
  }

  let isBackfilling = false

  const backfillAfterStreamOpen = async (): Promise<void> => {
    if (isBackfilling) return
    const list = candles.value
    const last = list[list.length - 1]
    if (!last) return
    const key = activeKey
    if (key === '') return
    const intervalSeconds = TIMEFRAME_SECONDS[timeframe.value] ?? 60
    if (Math.floor(Date.now() / 1000) < last.time + intervalSeconds) return
    isBackfilling = true

    try {
      const fresh = await chartDataClient.getCandles({
        exchange: exchange.value,
        symbol: symbol.value,
        interval: toChartInterval(timeframe.value),
        limit: RECONNECT_BACKFILL_CANDLES,
      })
      if (activeKey !== key) return
      if (fresh.length === 0) return
      candles.value = normalizeCandles([...candles.value, ...fresh])
    } catch {
      return
    } finally {
      isBackfilling = false
    }
  }

  const liveStream = useLiveKlineStream({
    onCandle: (update) => {
      upsertLiveCandle(update)
    },
    onStreamOpen: () => {
      void backfillAfterStreamOpen()
    },
  })

  const startLive = (): void => {
    if (!liveStreamEnabled.value) return
    if (activeKey === '') return
    liveStream.start({
      exchange: exchange.value,
      symbol: symbol.value.toUpperCase(),
      interval: toChartInterval(timeframe.value),
    })
  }

  const reload = async (): Promise<void> => {
    const ex = exchange.value
    const sym = symbol.value
    const interval = toChartInterval(timeframe.value)
    const key = `${ex}:${sym.toUpperCase()}:${interval}`

    liveStream.stop()
    if (snapshotAbort) snapshotAbort.abort()
    if (olderAbort) olderAbort.abort()

    const abort = new AbortController()
    snapshotAbort = abort
    activeKey = key
    lastLogicalRangePayload = null
    previousFrom = null
    isLoadingOlder = false
    canLoadOlder = true
    nextOlderAllowedAt = 0
    clearOlderContinuation()

    candles.value = []
    isLoading.value = true
    hasError.value = false

    try {
      const fresh = await chartDataClient.getCandles({
        exchange: ex,
        symbol: sym,
        interval,
        limit: SNAPSHOT_LIMIT,
        signal: abort.signal,
      })
      if (activeKey !== key) return
      candles.value = normalizeCandles(fresh)
      isLoading.value = false
      startLive()
    } catch (err) {
      if (abort.signal.aborted) return
      if (activeKey !== key) return
      isLoading.value = false
      hasError.value = true
    }
  }

  const clearOlderContinuation = (): void => {
    if (olderContinuationTimer !== null) {
      clearTimeout(olderContinuationTimer)
      olderContinuationTimer = null
    }
  }

  const scheduleOlderContinuation = (): void => {
    clearOlderContinuation()
    if (!canLoadOlder) return
    olderContinuationTimer = setTimeout(() => {
      olderContinuationTimer = null
      const payload = lastLogicalRangePayload
      if (!payload) return
      const missingBars = Math.ceil(resolveVisibleEmptyBars(payload))
      if (missingBars <= 0) return
      void loadOlder(missingBars, true)
    }, OLDER_CANDLES_CHAIN_DELAY_MS)
  }

  const loadOlder = async (missingBars: number, isContinuation = false): Promise<void> => {
    if (isLoadingOlder || !canLoadOlder) return
    if (!isContinuation && Date.now() < nextOlderAllowedAt) return
    const list = candles.value
    if (list.length === 0) return
    const oldest = list[0]
    if (!oldest) return

    const ex = exchange.value
    const sym = symbol.value
    const interval = toChartInterval(timeframe.value)
    const key = `${ex}:${sym.toUpperCase()}:${interval}`
    if (key !== activeKey) return

    isLoadingOlder = true
    const abort = new AbortController()
    olderAbort = abort

    try {
      const older = await chartDataClient.getCandles({
        exchange: ex,
        symbol: sym,
        interval,
        limit: resolveOlderRequestLimit(missingBars),
        endTime: oldest.time - 1,
        signal: abort.signal,
      })
      if (activeKey !== key) return
      const normalizedOlder = normalizeCandles(older).filter((item) => item.time < oldest.time)
      if (normalizedOlder.length === 0) {
        canLoadOlder = false
        return
      }
      candles.value = normalizeCandles([...normalizedOlder, ...candles.value])
      scheduleOlderContinuation()
    } catch (err) {
      if (abort.signal.aborted) return
      if (activeKey === key) canLoadOlder = false
    } finally {
      isLoadingOlder = false
      nextOlderAllowedAt = Date.now() + OLDER_CANDLES_REQUEST_COOLDOWN_MS
    }
  }

  const onLogicalRangeChange = (payload: ChartLogicalRangePayload): void => {
    lastLogicalRangePayload = payload
    const intent = resolveOlderLoadIntent(payload, previousFrom)
    previousFrom = intent.nextFrom
    if (intent.shouldLoad) {
      void loadOlder(intent.missingBars)
    }
  }

  watch(
    () => [exchange.value, symbol.value, timeframe.value],
    () => {
      void reload()
    },
    { immediate: true },
  )

  watch(liveStreamEnabled, (enabled) => {
    if (enabled) startLive()
    else liveStream.stop()
  })

  let gapFillAbort: AbortController | null = null

  const gapFill = async (): Promise<void> => {
    const list = candles.value
    if (list.length === 0) return
    const ex = exchange.value
    const sym = symbol.value
    const interval = toChartInterval(timeframe.value)
    const key = `${ex}:${sym.toUpperCase()}:${interval}`
    if (key !== activeKey) return

    if (gapFillAbort) gapFillAbort.abort()
    const abort = new AbortController()
    gapFillAbort = abort
    isResyncing = true

    try {
      const fresh = await chartDataClient.getCandles({
        exchange: ex,
        symbol: sym,
        interval,
        limit: SNAPSHOT_LIMIT,
        signal: abort.signal,
      })
      if (activeKey !== key) return
      if (fresh.length === 0) return
      candles.value = normalizeCandles([...candles.value, ...fresh])
    } catch (err) {
      if (abort.signal.aborted) return
    } finally {
      if (gapFillAbort === abort) isResyncing = false
    }
  }

  const onVisibilityChange = (): void => {
    if (document.visibilityState !== 'visible') return
    if (activeKey === '') return
    void gapFill()
  }

  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onVisibilityChange)
  }

  onBeforeUnmount(() => {
    liveStream.stop()
    clearOlderContinuation()
    if (typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
    if (snapshotAbort) snapshotAbort.abort()
    if (olderAbort) olderAbort.abort()
    if (gapFillAbort) gapFillAbort.abort()
    snapshotAbort = null
    olderAbort = null
    gapFillAbort = null
  })

  return {
    candles,
    isLoading,
    hasError,
    onLogicalRangeChange,
    liveStreamEnabled,
  }
}
