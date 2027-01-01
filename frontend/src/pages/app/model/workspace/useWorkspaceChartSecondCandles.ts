import { computed, type Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import type { CandlesChartCandleInput } from '@/shared/lib/charts/controller'
import { useBinanceCandles1s } from '@/pages/app/model/useBinanceCandles1s'
import { useBybitCandles1s } from '@/pages/app/model/useBybitCandles1s'
import { useGateCandles1s } from '@/pages/app/model/useGateCandles1s'
import { useOkxCandles1s } from '@/pages/app/model/useOkxCandles1s'

type SecondTimeframe = '1s' | '5s' | '15s'

interface OneSecondCandle {
  time: number
  open: number
  high: number
  low: number
  close: number
  volume: number
}

const collapseToBucket = (source: OneSecondCandle[], bucketSec: number): CandlesChartCandleInput[] => {
  if (bucketSec <= 1) {
    return source.map((c) => ({
      time: c.time,
      open: c.open,
      high: c.high,
      low: c.low,
      close: c.close,
      volume: c.volume,
    }))
  }
  const result: CandlesChartCandleInput[] = []
  let current: CandlesChartCandleInput | null = null
  let currentBucket = -1
  for (const c of source) {
    const bucket = Math.floor(c.time / bucketSec) * bucketSec
    if (current === null || bucket !== currentBucket) {
      if (current !== null) result.push(current)
      currentBucket = bucket
      current = {
        time: bucket,
        open: c.open,
        high: c.high,
        low: c.low,
        close: c.close,
        volume: c.volume,
      }
    } else {
      current.close = c.close
      if (c.high > current.high) current.high = c.high
      if (c.low < current.low) current.low = c.low
      current.volume = (current.volume ?? 0) + c.volume
    }
  }
  if (current !== null) result.push(current)
  return result
}

export interface UseWorkspaceChartSecondCandlesParams {
  exchange: Ref<Exchange>
  symbol: Ref<string>
  timeframe: Ref<SecondTimeframe>
}

export const useWorkspaceChartSecondCandles = ({ exchange, symbol, timeframe }: UseWorkspaceChartSecondCandlesParams) => {
  const upperSymbol = computed(() => symbol.value.toUpperCase())
  const binanceSymbol = computed(() => ((exchange.value === 'binance_futures' || exchange.value === 'binance_spot') ? upperSymbol.value : ''))
  const bybitSymbol = computed(() => (exchange.value === 'bybit_futures' ? upperSymbol.value : ''))
  const gateSymbol = computed(() => (exchange.value === 'gate_futures' ? upperSymbol.value : ''))
  const okxSymbol = computed(() => ((exchange.value === 'okx_swap' || exchange.value === 'okx_spot') ? upperSymbol.value : ''))

  const binance = useBinanceCandles1s({ symbol: binanceSymbol, marketType: computed(() => exchange.value === 'binance_spot' ? 'spot' : 'futures') })
  const bybit = useBybitCandles1s({ symbol: bybitSymbol })
  const gate = useGateCandles1s({ symbol: gateSymbol })
  const okx = useOkxCandles1s({ symbol: okxSymbol })

  const source = computed(() => {
    if ((exchange.value === 'okx_swap' || exchange.value === 'okx_spot')) return okx
    if (exchange.value === 'bybit_futures') return bybit
    if (exchange.value === 'gate_futures') return gate
    return binance
  })

  const barSeconds = computed<1 | 5 | 15>(() => {
    if (timeframe.value === '15s') return 15
    if (timeframe.value === '5s') return 5
    return 1
  })

  const candles = computed<CandlesChartCandleInput[]>(() =>
    collapseToBucket(source.value.candles.value, barSeconds.value),
  )

  const isConnected = computed(() => source.value.isConnected.value)
  const isLoadingHistory = computed(() => source.value.isLoadingHistory.value)
  const canLoadMoreHistory = computed(() => source.value.canLoadMoreHistory.value)
  const loadMoreHistory = (): Promise<void> => source.value.loadMoreHistory()

  return {
    candles,
    isConnected,
    isLoadingHistory,
    canLoadMoreHistory,
    loadMoreHistory,
  }
}
