import { supportsSeconds } from '@/shared/lib/exchange'
import { computed, onMounted, ref, watch } from 'vue'
import type { ComputedRef, Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import type { CandlesChartCandleInput } from '@/shared/lib/charts/controller'
import { ensureServerTimeOffsetMs } from '@/shared/api/server-time-offset'
import { useCandleCountdown } from '@/shared/composables/useCandleCountdown'
import { useBinanceCandles1s } from './useBinanceCandles1s'
import { useBybitCandles1s } from './useBybitCandles1s'
import { useGateCandles1s } from './useGateCandles1s'
import { useOkxCandles1s } from './useOkxCandles1s'
import { useSecondHistoryChain } from './useSecondHistoryChain'
import type { Timeframe } from './state'

interface OneSecondCandle {
  time: number
  open: number
  high: number
  low: number
  close: number
  volume: number
}

const SECOND_BAR_SIZES: Partial<Record<Timeframe, 1 | 5 | 15>> = {
  '1s': 1,
  '5s': 5,
  '15s': 15,
}

const collapseToBucket = (
  source: OneSecondCandle[],
  bucketSec: number,
): CandlesChartCandleInput[] => {
  if (bucketSec <= 1) {
    return source.map((candle) => ({
      time: candle.time,
      open: candle.open,
      high: candle.high,
      low: candle.low,
      close: candle.close,
      volume: candle.volume,
    }))
  }
  const result: CandlesChartCandleInput[] = []
  let current: CandlesChartCandleInput | null = null
  let currentBucket = -1
  for (const candle of source) {
    const bucket = Math.floor(candle.time / bucketSec) * bucketSec
    if (current === null || bucket !== currentBucket) {
      if (current !== null) result.push(current)
      currentBucket = bucket
      current = {
        time: bucket,
        open: candle.open,
        high: candle.high,
        low: candle.low,
        close: candle.close,
        volume: candle.volume,
      }
    } else {
      current.close = candle.close
      if (candle.high > current.high) current.high = candle.high
      if (candle.low < current.low) current.low = candle.low
      current.volume = (current.volume ?? 0) + candle.volume
    }
  }
  if (current !== null) result.push(current)
  return result
}

export interface SecondCandlesSource {
  isSeconds: ComputedRef<boolean>
  barSeconds: ComputedRef<1 | 5 | 15>
  candles: ComputedRef<CandlesChartCandleInput[]>
  isConnected: ComputedRef<boolean>
  isLoading: ComputedRef<boolean>
  countdownText: ComputedRef<string | null> | Ref<string | null>
  onLogicalRangeChange: (payload: { from: number; to: number; barsCount: number }) => void
  forceReconnect: () => void
}

export const useSecondCandlesSource = (source: {
  exchange: ComputedRef<Exchange> | Ref<Exchange>
  symbol: ComputedRef<string> | Ref<string>
  timeframe: ComputedRef<Timeframe> | Ref<Timeframe>
}): SecondCandlesSource => {
  const isSeconds = computed(() => supportsSeconds(source.exchange.value) && SECOND_BAR_SIZES[source.timeframe.value] !== undefined)
  const barSeconds = computed<1 | 5 | 15>(() => SECOND_BAR_SIZES[source.timeframe.value] ?? 1)

  const symbolFor = (exchange: Exchange): ComputedRef<string> =>
    computed(() => (isSeconds.value && source.exchange.value === exchange ? source.symbol.value : ''))

  const binance = useBinanceCandles1s({ symbol: computed(() => isSeconds.value && (source.exchange.value === 'binance_futures' || source.exchange.value === 'binance_spot') ? source.symbol.value : ''), marketType: computed(() => source.exchange.value === 'binance_spot' ? 'spot' : 'futures') })
  const bybit = useBybitCandles1s({ symbol: symbolFor('bybit_futures') })
  const gate = useGateCandles1s({ symbol: symbolFor('gate_futures') })
  const okx = useOkxCandles1s({ symbol: computed(() => isSeconds.value && (source.exchange.value === 'okx_swap' || source.exchange.value === 'okx_spot') ? source.symbol.value : '') })

  const active = computed(() => {
    if ((source.exchange.value === 'okx_swap' || source.exchange.value === 'okx_spot')) return okx
    if (source.exchange.value === 'bybit_futures') return bybit
    if (source.exchange.value === 'gate_futures') return gate
    return binance
  })

  const candles = computed<CandlesChartCandleInput[]>(() =>
    (isSeconds.value ? collapseToBucket(active.value.candles.value, barSeconds.value) : []))

  const isConnected = computed(() => active.value.isConnected.value)
  const isLoading = computed(() => active.value.isLoadingHistory.value && candles.value.length === 0)

  const lastCandleTime = computed<number | null>(() => {
    const last = candles.value[candles.value.length - 1]
    return last ? last.time : null
  })

  const countdownTimeframe = computed<'1s' | '5s' | '15s'>(() => {
    if (barSeconds.value === 15) return '15s'
    if (barSeconds.value === 5) return '5s'
    return '1s'
  })

  const serverOffsetMs = ref<number | null>(null)

  onMounted(() => {
    void ensureServerTimeOffsetMs('binance_futures').then((value) => {
      serverOffsetMs.value = value
    }).catch(() => {})
  })

  const { text: countdownText } = useCandleCountdown({
    timeframe: countdownTimeframe,
    lastCandleTime,
    serverOffsetMs,
  })

  const { onLogicalRangeChange, reset } = useSecondHistoryChain({
    canLoadMore: () => active.value.canLoadMoreHistory.value,
    isLoading: () => active.value.isLoadingHistory.value,
    loadMore: () => active.value.loadMoreHistory(),
  })

  watch(barSeconds, () => {
    reset()
  })

  const forceReconnect = (): void => {
    binance.forceReconnect()
    bybit.forceReconnect()
    okx.forceReconnect()
  }

  return {
    isSeconds,
    barSeconds,
    candles,
    isConnected,
    isLoading,
    countdownText,
    onLogicalRangeChange,
    forceReconnect,
  }
}
