import { EXCHANGE_FILTER_MAP as marketFilters } from '@/shared/lib/exchange'
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { apiClient, chartDataClient, type ChartInterval, type ChartLevel, type Exchange, type BigTradeResponse } from '@/shared/api'
import { ensureServerTimeOffsetMs } from '@/shared/api/server-time-offset'
import { useCandleCountdown, useLiveKlineStream, useRealtimeLevels, useTabVisibility } from '@/shared/composables'
import { useSecondCandlesSource } from './useSecondCandlesSource'
import { EXCHANGE_FILTER_MAP, toExchangeParams } from '@/shared/lib/exchange'
import { LEVEL_TIMEFRAMES } from '@/shared/lib/levelTimeframes'
import {
  CANDLES_BATCH_SIZE,
  RECONNECT_BACKFILL_CANDLES,
  OLDER_CANDLES_CHAIN_DELAY_MS,
  OLDER_CANDLES_REQUEST_COOLDOWN_MS,
  resolveOlderLoadIntent,
  resolveOlderRequestLimit,
  resolveVisibleEmptyBars,
  type ChartLogicalRangePayload,
} from '@/shared/lib/charts/history'
import { useAppMiniChartDensities } from '@/pages/app/model/useAppMiniChartDensities'
import { createChartLoadingTracker } from '@/pages/app/model/chartsLoadingRegistry'
import { fetchLevelsForTimeframes, normalizeChartLevelPoints, toChartLevelPoint, type ChartLevelPoint } from '@/pages/app/model/chartLevels'
import type { CandlesChartImpulseBoxInput } from '@/shared/lib/charts/controller'
import { realtimeWsClient, type BigTradePayload, type RealtimeIncomingMessage } from '@/shared/ws'
import { useBigTradeNotificationSettings } from '@/shared/composables/useBigTradeNotificationSettings'

type Timeframe = '1s' | '5s' | '15s' | '1m' | '5m' | '15m' | '1h' | '2h' | '4h' | '1d'

interface Props {
  exchange: Exchange
  symbol: string
  timeframe: Timeframe
  tickSize: string | null
  showMarketLevels: boolean
  showDensities: boolean
  showBreakoutLevels: boolean
  showImpulseBoxes: boolean
  minImpulseVolumeUsd: number
  densitiesBaseAsset?: string | null
}

export const useAppMiniChartController = (props: Props) => {

  const isLoading = ref(false)
  const isLoadingOlderCandles = ref(false)
  const canLoadOlderCandles = ref(true)
  const hasError = ref(false)
  const candles = shallowRef<
    Array<{
      time: number
      open: number
      high: number
      low: number
      close: number
      volume?: number
    }>
  >([])
  const levels = shallowRef<ChartLevelPoint[]>([])
  const marketLevels = shallowRef<ChartLevelPoint[]>([])
  const impulseBoxes = shallowRef<CandlesChartImpulseBoxInput[]>([])
  const serverOffsetMs = ref<number | null>(null)

  let requestId = 0
  let activeSnapshotKey = ''
  let nextOlderCandlesRequestAllowedAt = 0
  let olderCandlesContinuationTimer: ReturnType<typeof setTimeout> | null = null
  let lastLogicalRangePayload: ChartLogicalRangePayload | null = null
  let previousLogicalRangeFrom: number | null = null
  let offImpulseMessage: (() => void) | null = null
  const LEVELS_LIMIT = 200
  const IMPULSE_BOXES_LIMIT = 600
  const LOAD_CANDLES_MAX_ATTEMPTS = 3
  const LOAD_CANDLES_RETRY_BASE_DELAY_MS = 500
  const timeframeSeconds: Record<Timeframe, number> = {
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

  const buildSnapshotKey = (): string => `${props.exchange}:${props.symbol.toUpperCase()}:${toChartInterval(props.timeframe)}`
  const impulseBoxIntervalSeconds = computed(() => timeframeSeconds[props.timeframe] ?? 60)

  const seconds = useSecondCandlesSource({
    exchange: computed(() => props.exchange),
    symbol: computed(() => props.symbol),
    timeframe: computed(() => props.timeframe),
  })
  const lastCandleTime = computed<number | null>(() => {
    const last = candles.value[candles.value.length - 1]
    return last ? last.time : null
  })
  const timeframeRef = computed(() => props.timeframe)
  const { text: candleCountdownText } = useCandleCountdown({
    timeframe: timeframeRef,
    lastCandleTime,
    serverOffsetMs,
  })
  const chartVariant = computed<'full' | 'mini'>(() => (props.showDensities ? 'full' : 'mini'))
  const { settings: bigTradeSettings } = useBigTradeNotificationSettings()
  const chartBigTradeMinUsd = computed(() => bigTradeSettings.chart_min_notional_usd)

  const minImpulseVolumeUsdComputed = computed(() => {
    const parsed = Number(props.minImpulseVolumeUsd)
    if (!Number.isFinite(parsed) || parsed < 0) {
      return 0
    }
    return parsed
  })
  const { densityItems } = useAppMiniChartDensities({
    showDensities: computed(() => props.showDensities),
    symbol: computed(() => props.symbol),
    baseAsset: computed(() => props.densitiesBaseAsset ?? null),
  })

  const {
    levels: realtimeLevelItems,
    replaceFromApi: replaceLevelsFromApi,
    subscribe: subscribeLevels,
    unsubscribe: unsubscribeLevels,
  } = useRealtimeLevels({ autoConnect: false, onResync: () => void load() })

  const syncVisibleLevels = (): void => {
    const next: ChartLevelPoint[] = []

    if (props.showMarketLevels) {
      if (props.showBreakoutLevels) {
        next.push(...marketLevels.value)
      } else {
        next.push(...marketLevels.value.filter((item) => !item.breakout))
      }
    }

    levels.value = next
  }

  const normalizeCandles = (
    items: Array<{
      time: number
      open: number
      high: number
      low: number
      close: number
      volume?: number
    }>,
  ) => {
    const map = new Map<number, (typeof items)[number]>()
    items.forEach((item) => {
      if (!Number.isFinite(item.time)) {
        return
      }
      map.set(item.time, item)
    })
    return Array.from(map.values()).sort((left, right) => left.time - right.time)
  }

  const impulseBoxKey = (item: CandlesChartImpulseBoxInput): string =>
    `${item.time}:${item.direction}:${item.basePrice.toFixed(8)}:${item.impulsePrice.toFixed(8)}:${item.percent.toFixed(4)}:${item.netVolume ?? 'null'}`

  const normalizeImpulseBoxes = (items: CandlesChartImpulseBoxInput[]): CandlesChartImpulseBoxInput[] => {
    const map = new Map<string, CandlesChartImpulseBoxInput>()
    items.forEach((item) => {
      if (
        !Number.isFinite(item.time)
        || !Number.isFinite(item.basePrice)
        || !Number.isFinite(item.impulsePrice)
        || !Number.isFinite(item.percent)
        || item.basePrice <= 0
        || item.impulsePrice <= 0
      ) {
        return
      }
      map.set(impulseBoxKey(item), item)
    })
    return Array.from(map.values()).sort((left, right) => left.time - right.time)
  }

  const appendImpulseBoxes = (items: CandlesChartImpulseBoxInput[]): void => {
    if (items.length === 0) {
      return
    }
    const next = normalizeImpulseBoxes([...impulseBoxes.value, ...items])
    if (next.length > IMPULSE_BOXES_LIMIT) {
      next.splice(0, next.length - IMPULSE_BOXES_LIMIT)
    }
    impulseBoxes.value = next
  }

  const toBigTradeBox = (item: {
    side: 'buy' | 'sell'
    first_price: number
    last_price: number
    move_pct: number
    notional: number
    timestamp: number
  }): CandlesChartImpulseBoxInput | null => {
    if (item.first_price <= 0 || item.last_price <= 0) {
      return null
    }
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

  const buildBigTradeSnapshot = (items: BigTradeResponse[]): CandlesChartImpulseBoxInput[] => {
    const normalizedSymbol = props.symbol.toUpperCase()
    return normalizeImpulseBoxes(
      items
        .filter((item) => (
          String(item.symbol || '').toUpperCase() === normalizedSymbol
          && item.notional >= chartBigTradeMinUsd.value
          && Math.abs(item.move_pct) >= bigTradeSettings.chart_min_move_percent
        ))
        .map(toBigTradeBox)
        .filter((item): item is CandlesChartImpulseBoxInput => item !== null),
    )
  }

  const buildImpulseExchangeFilter = (): { exchange: string; market_type: string } => {
    const map: Record<Exchange, { exchange: string; market_type: string }> = marketFilters
    return map[props.exchange]
  }

  const handleRealtimeImpulse = (message: RealtimeIncomingMessage): void => {
    if (!props.showImpulseBoxes) {
      return
    }
    if (!isBigTradeMessage(message)) {
      return
    }
    const p = message.payload
    if (String(p.symbol || '').toUpperCase() !== props.symbol.toUpperCase()) {
      return
    }
    const exchangeFilter = buildImpulseExchangeFilter()
    if (p.exchange !== exchangeFilter.exchange || p.market_type !== exchangeFilter.market_type) {
      return
    }
    if (p.notional < minImpulseVolumeUsdComputed.value) {
      return
    }
    if (Math.abs(p.move_pct) < bigTradeSettings.chart_min_move_percent) {
      return
    }

    const item = toBigTradeBox(p)
    if (!item) {
      return
    }

    appendImpulseBoxes([item])
  }

  const syncImpulseMessageListener = (): void => {
    if (props.showImpulseBoxes) {
      if (!offImpulseMessage) {
        offImpulseMessage = realtimeWsClient.onMessage(handleRealtimeImpulse, ['bigtrade.detected'])
      }
    } else {
      if (offImpulseMessage) {
        offImpulseMessage()
        offImpulseMessage = null
      }
    }
  }

  const upsertLiveCandle = (update: {
    candle: {
      time: number
      open: number
      high: number
      low: number
      close: number
      volume?: number
    }
    isClosed: boolean
  }) => {
    if (isResyncing) return
    const list = candles.value
    const last = list[list.length - 1]
    if (last && Number.isFinite(update.candle.time)) {
      if (last.time === update.candle.time) {
        const next = list.slice()
        next[next.length - 1] = {
          ...last,
          open: last.open,
          high: Math.max(last.high, update.candle.high),
          low: Math.min(last.low, update.candle.low),
          close: update.candle.close,
          volume: update.candle.volume ?? last.volume,
        }
        candles.value = next
        return
      }
      if (update.candle.time > last.time) {
        candles.value = [...list, update.candle]
        return
      }
    }

    const current = [...list]
    const index = current.findIndex((item) => item.time === update.candle.time)

    if (index >= 0) {
      const existing = current[index]
      if (!existing) {
        return
      }
      current[index] = {
        ...existing,
        open: existing.open,
        high: Math.max(existing.high, update.candle.high),
        low: Math.min(existing.low, update.candle.low),
        close: update.candle.close,
        volume: update.candle.volume ?? existing.volume,
      }
    } else {
      current.push(update.candle)
    }

    candles.value = normalizeCandles(current)
  }

  let isBackfilling = false

  const backfillAfterStreamOpen = async (): Promise<void> => {
    if (isBackfilling) return
    if (candles.value.length === 0) return
    const list = candles.value
    const last = list[list.length - 1]
    if (!last) return
    const intervalSeconds = timeframeSeconds[props.timeframe] ?? 60
    const nowSeconds = Math.floor((Date.now() + (serverOffsetMs.value ?? 0)) / 1000)
    if (nowSeconds < last.time + intervalSeconds) return
    isBackfilling = true

    const snapshotExchange = props.exchange
    const snapshotSymbol = props.symbol
    const snapshotInterval = toChartInterval(props.timeframe)
    const currentRequestId = requestId

    try {
      const fresh = await chartDataClient.getCandles({
        exchange: snapshotExchange,
        symbol: snapshotSymbol,
        interval: snapshotInterval,
        limit: RECONNECT_BACKFILL_CANDLES,
      })
      if (currentRequestId !== requestId) return
      if (snapshotExchange !== props.exchange || snapshotSymbol !== props.symbol) return
      if (snapshotInterval !== toChartInterval(props.timeframe)) return
      if (fresh.length === 0) return
      candles.value = normalizeCandles([...candles.value, ...fresh])
    } catch {
      return
    } finally {
      isBackfilling = false
    }
  }

  const liveKlineStream = useLiveKlineStream({
    onCandle: (update) => {
      upsertLiveCandle(update)
    },
    onStreamOpen: () => {
      void backfillAfterStreamOpen()
    },
  })

  let isResyncing = false

  const chartLoadingTracker = createChartLoadingTracker()
  watch(isLoading, (value) => {
    chartLoadingTracker.report(value)
  })

  const liveStreamEnabled = ref(true)

  const startLiveKline = () => {
    if (!liveStreamEnabled.value) return
    liveKlineStream.start({
      exchange: props.exchange,
      symbol: props.symbol.toUpperCase(),
      interval: toChartInterval(props.timeframe),
    })
  }

  const clearOlderCandlesContinuation = (): void => {
    if (olderCandlesContinuationTimer !== null) {
      clearTimeout(olderCandlesContinuationTimer)
      olderCandlesContinuationTimer = null
    }
  }

  const scheduleOlderCandlesContinuation = (): void => {
    clearOlderCandlesContinuation()
    if (!canLoadOlderCandles.value) {
      return
    }
    olderCandlesContinuationTimer = setTimeout(() => {
      olderCandlesContinuationTimer = null
      const payload = lastLogicalRangePayload
      if (!payload) {
        return
      }
      const missingBars = Math.ceil(resolveVisibleEmptyBars(payload))
      if (missingBars <= 0) {
        return
      }
      void loadOlderCandles(missingBars, true)
    }, OLDER_CANDLES_CHAIN_DELAY_MS)
  }

  const loadOlderCandles = async (missingBars: number, isContinuation = false): Promise<void> => {
    if (isLoading.value || isLoadingOlderCandles.value || !canLoadOlderCandles.value) {
      return
    }
    if (!isContinuation && Date.now() < nextOlderCandlesRequestAllowedAt) {
      return
    }

    const oldestLoaded = candles.value[0]
    if (!oldestLoaded) {
      return
    }

    const snapshotKey = buildSnapshotKey()
    if (snapshotKey !== activeSnapshotKey) {
      return
    }

    isLoadingOlderCandles.value = true
    try {
      let olderCandles: Awaited<ReturnType<typeof chartDataClient.getCandles>> | null = null
      let lastError: unknown = null
      for (let attempt = 1; attempt <= LOAD_CANDLES_MAX_ATTEMPTS; attempt += 1) {
        try {
          olderCandles = await chartDataClient.getCandles({
            exchange: props.exchange,
            symbol: props.symbol,
            interval: toChartInterval(props.timeframe),
            limit: resolveOlderRequestLimit(missingBars),
            endTime: oldestLoaded.time - 1,
          })
          lastError = null
          break
        } catch (error) {
          lastError = error
          if (snapshotKey !== activeSnapshotKey) {
            return
          }
          if (attempt < LOAD_CANDLES_MAX_ATTEMPTS) {
            const delay = LOAD_CANDLES_RETRY_BASE_DELAY_MS * 2 ** (attempt - 1)
            await new Promise((resolve) => setTimeout(resolve, delay))
            if (snapshotKey !== activeSnapshotKey) {
              return
            }
          }
        }
      }
      if (lastError !== null || olderCandles === null) {
        throw lastError ?? new Error('Failed to load older candles')
      }

      if (snapshotKey !== activeSnapshotKey) {
        return
      }

      const normalizedOlder = normalizeCandles(olderCandles).filter((item) => item.time < oldestLoaded.time)
      if (normalizedOlder.length === 0) {
        canLoadOlderCandles.value = false
        return
      }

      candles.value = normalizeCandles([...normalizedOlder, ...candles.value])
      scheduleOlderCandlesContinuation()
    } catch {
      if (snapshotKey === activeSnapshotKey) {
        canLoadOlderCandles.value = false
      }
    } finally {
      nextOlderCandlesRequestAllowedAt = Date.now() + OLDER_CANDLES_REQUEST_COOLDOWN_MS
      if (snapshotKey === activeSnapshotKey) {
        isLoadingOlderCandles.value = false
      }
    }
  }

  const onChartLogicalRangeChange = (payload: ChartLogicalRangePayload): void => {
    lastLogicalRangePayload = payload
    const intent = resolveOlderLoadIntent(payload, previousLogicalRangeFrom)
    previousLogicalRangeFrom = intent.nextFrom
    if (intent.shouldLoad) {
      void loadOlderCandles(intent.missingBars)
    }
  }

  const loadImpulses = async (): Promise<void> => {
    if (!props.showImpulseBoxes) {
      impulseBoxes.value = []
      return
    }
    try {
      const filter = buildImpulseExchangeFilter()
      const items = await apiClient.getBigTrades({
        exchange: filter.exchange,
        market_type: filter.market_type,
        symbol: props.symbol,
        min_notional: chartBigTradeMinUsd.value || undefined,
        limit: IMPULSE_BOXES_LIMIT,
      })
      impulseBoxes.value = buildBigTradeSnapshot(items)
    } catch {
      impulseBoxes.value = []
    }
  }

  const load = async (): Promise<void> => {
    if (seconds.isSeconds.value) {
      isLoading.value = false
      hasError.value = false
      candles.value = []
      return
    }
    requestId += 1
    const currentRequestId = requestId
    isLoading.value = true
    isLoadingOlderCandles.value = false
    canLoadOlderCandles.value = true
    nextOlderCandlesRequestAllowedAt = 0
    clearOlderCandlesContinuation()
    lastLogicalRangePayload = null
    previousLogicalRangeFrom = null
    hasError.value = false

    try {
      let nextCandles: Awaited<ReturnType<typeof chartDataClient.getCandles>> | null = null
      let lastError: unknown = null
      for (let attempt = 1; attempt <= LOAD_CANDLES_MAX_ATTEMPTS; attempt += 1) {
        try {
          nextCandles = await chartDataClient.getCandles({
            exchange: props.exchange,
            symbol: props.symbol,
            interval: toChartInterval(props.timeframe),
            limit: CANDLES_BATCH_SIZE,
          })
          lastError = null
          break
        } catch (error) {
          lastError = error
          if (currentRequestId !== requestId) {
            return
          }
          if (attempt < LOAD_CANDLES_MAX_ATTEMPTS) {
            const delay = LOAD_CANDLES_RETRY_BASE_DELAY_MS * 2 ** (attempt - 1)
            await new Promise((resolve) => setTimeout(resolve, delay))
            if (currentRequestId !== requestId) {
              return
            }
          }
        }
      }
      if (lastError !== null || nextCandles === null) {
        throw lastError ?? new Error('Failed to load candles')
      }

      const [nextRawMarketLevels, nextRawImpulses, nextOffsetMs] = await Promise.all([
        props.showMarketLevels
          ? fetchLevelsForTimeframes(
            ...toExchangeParams(props.exchange),
            props.symbol,
            LEVELS_LIMIT,
            LEVEL_TIMEFRAMES,
          ).catch(() => [] as ChartLevel[])
          : Promise.resolve([] as ChartLevel[]),
        props.showImpulseBoxes
          ? apiClient.getBigTrades({
            exchange: buildImpulseExchangeFilter().exchange,
            market_type: buildImpulseExchangeFilter().market_type,
            symbol: props.symbol,
            min_notional: chartBigTradeMinUsd.value || undefined,
            limit: IMPULSE_BOXES_LIMIT,
          }).catch(() => [] as BigTradeResponse[])
          : Promise.resolve([] as BigTradeResponse[]),
        ensureServerTimeOffsetMs(props.exchange).catch(() => null),
      ])
      if (currentRequestId !== requestId) {
        return
      }
      if (nextOffsetMs !== null) {
        serverOffsetMs.value = nextOffsetMs
      }

      if (nextCandles.length === 0) {
        candles.value = []
        levels.value = []
        replaceLevelsFromApi([])
        impulseBoxes.value = []
        return
      }

      candles.value = normalizeCandles(nextCandles)
      replaceLevelsFromApi(nextRawMarketLevels ?? [])
      impulseBoxes.value = props.showImpulseBoxes ? buildBigTradeSnapshot(nextRawImpulses ?? []) : []
      activeSnapshotKey = buildSnapshotKey()

      syncVisibleLevels()
      startLiveKline()
    } catch {
      if (currentRequestId === requestId) {
        hasError.value = true
        candles.value = []
        levels.value = []
        replaceLevelsFromApi([])
        impulseBoxes.value = []
        activeSnapshotKey = ''
      }
    } finally {
      if (currentRequestId === requestId) {
        isLoading.value = false
      }
    }
  }

  const refreshOnResume = async (): Promise<void> => {
    if (isLoading.value) return
    const list = candles.value
    if (list.length === 0) return
    const last = list[list.length - 1]
    if (!last) return

    requestId += 1
    const currentRequestId = requestId

    const snapshotExchange = props.exchange
    const snapshotSymbol = props.symbol
    const snapshotInterval = toChartInterval(props.timeframe)

    isResyncing = true
    let fresh: Awaited<ReturnType<typeof chartDataClient.getCandles>> = []
    try {
      fresh = await chartDataClient.getCandles({
        exchange: snapshotExchange,
        symbol: snapshotSymbol,
        interval: snapshotInterval,
        limit: CANDLES_BATCH_SIZE,
      })
      if (currentRequestId !== requestId) return
      if (fresh.length > 0) {
        candles.value = normalizeCandles([...candles.value, ...fresh])
      }
    } catch {
      return
    } finally {
      if (currentRequestId === requestId) isResyncing = false
    }

    startLiveKline()
  }

  useTabVisibility({
    onResume: () => { void refreshOnResume() },
  })

  watch(
    () => [
      props.symbol,
      props.exchange,
      props.timeframe,
      props.showMarketLevels,
    ],
    () => {
      liveKlineStream.stop()
      void load()
    },
  )

  watch(
    () => props.showMarketLevels,
    (enabled) => {
      if (enabled) {
        subscribeLevels({ symbol: props.symbol, filters: [EXCHANGE_FILTER_MAP[props.exchange]], timeframes: [...LEVEL_TIMEFRAMES] })
      } else {
        unsubscribeLevels()
      }
    },
  )

  watch(
    () => props.showBreakoutLevels,
    () => {
      syncVisibleLevels()
    },
  )

  watch(
    () => props.showImpulseBoxes,
    (enabled) => {
      syncImpulseMessageListener()
      if (enabled) {
        void loadImpulses()
      } else {
        impulseBoxes.value = []
      }
    },
  )

  watch(
    () => props.minImpulseVolumeUsd,
    () => {
      if (props.showImpulseBoxes) {
        void loadImpulses()
      }
    },
  )

  watch(realtimeLevelItems, (nextLevels) => {
    marketLevels.value = normalizeChartLevelPoints(
      nextLevels
        .map(toChartLevelPoint)
        .filter((item): item is ChartLevelPoint => item !== null),
    )
    syncVisibleLevels()
  })

  onMounted(() => {
    void load()
    syncImpulseMessageListener()
    if (props.showMarketLevels) {
      subscribeLevels({ symbol: props.symbol, filters: [EXCHANGE_FILTER_MAP[props.exchange]], timeframes: [...LEVEL_TIMEFRAMES] })
    }
  })

  onBeforeUnmount(() => {
    requestId += 1
    activeSnapshotKey = ''
    clearOlderCandlesContinuation()
    if (offImpulseMessage) {
      offImpulseMessage()
      offImpulseMessage = null
    }
    liveKlineStream.stop()
    unsubscribeLevels()
    chartLoadingTracker.release()
  })

  const effectiveCandles = computed(() => (seconds.isSeconds.value ? seconds.candles.value : candles.value))
  const effectiveIsLoading = computed(() => (seconds.isSeconds.value ? seconds.isLoading.value : isLoading.value))
  const effectiveCountdownText = computed(() => (
    seconds.isSeconds.value ? seconds.countdownText.value : candleCountdownText.value
  ))

  const handleLogicalRangeChange = (payload: ChartLogicalRangePayload): void => {
    if (seconds.isSeconds.value) {
      seconds.onLogicalRangeChange(payload)
      return
    }
    onChartLogicalRangeChange(payload)
  }

  return {
    chartVariant,
    isSeconds: seconds.isSeconds,
    candles: effectiveCandles,
    levels,
    densityItems,
    impulseBoxes,
    impulseBoxIntervalSeconds,
    onChartLogicalRangeChange: handleLogicalRangeChange,
    isLoading: effectiveIsLoading,
    hasError,
    candleCountdownText: effectiveCountdownText,
    startLiveKline,
    stopLiveKline: () => liveKlineStream.stop(),
    liveStreamEnabled,
  }
}
