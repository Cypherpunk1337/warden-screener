import { computed, ref } from 'vue'
import type { ComputedRef, InjectionKey } from 'vue'
import type { Exchange } from '@/shared/api'
import type { MetricsStreamItem } from '@/shared/ws'
import { useRealtimeMetrics, useSymbolsData } from '@/shared/composables'
import { toMarketKey } from '@/shared/lib/exchange'
import { formatTime } from '../format'
import type { AppGridItem } from '../types'

export interface ScalpingMetricsApi {
  getItem: (exchange: Exchange, symbol: string) => AppGridItem
}

export const ScalpingMetricsKey: InjectionKey<ScalpingMetricsApi> = Symbol('scalping-metrics')

export const useScalpingMetrics = (
  slots: ComputedRef<{ exchange: Exchange; baseAsset: string }[]>,
): ScalpingMetricsApi => {
  const { getBaseAsset, getTickSize } = useSymbolsData()

  const isUsed = (exchange: Exchange): ComputedRef<boolean> =>
    computed(() => slots.value.some((slot) => slot.exchange === exchange))

  const baseAssetsOf = (exchange: Exchange): ComputedRef<string[]> =>
    computed(() => [...new Set(
      slots.value.filter((slot) => slot.exchange === exchange).map((slot) => slot.baseAsset),
    )])

  const { metricsByKey: binanceMetrics } = useRealtimeMetrics(ref<Exchange>('binance_futures'), {
    autoConnect: false,
    enabled: isUsed('binance_futures'),
    baseAssets: baseAssetsOf('binance_futures'),
  })

  const { metricsByKey: bybitMetrics } = useRealtimeMetrics(ref<Exchange>('bybit_futures'), {
    autoConnect: false,
    enabled: isUsed('bybit_futures'),
    baseAssets: baseAssetsOf('bybit_futures'),
  })

  const { metricsByKey: okxMetrics } = useRealtimeMetrics(ref<Exchange>('okx_swap'), {
    autoConnect: false,
    enabled: isUsed('okx_swap'),
    baseAssets: baseAssetsOf('okx_swap'),
  })

  const { metricsByKey: binanceSpotMetrics } = useRealtimeMetrics(ref<Exchange>('binance_spot'), {
    autoConnect: false, enabled: isUsed('binance_spot'), baseAssets: baseAssetsOf('binance_spot'),
  })
  const { metricsByKey: bybitSpotMetrics } = useRealtimeMetrics(ref<Exchange>('bybit_spot'), {
    autoConnect: false, enabled: isUsed('bybit_spot'), baseAssets: baseAssetsOf('bybit_spot'),
  })
  const { metricsByKey: okxSpotMetrics } = useRealtimeMetrics(ref<Exchange>('okx_spot'), {
    autoConnect: false, enabled: isUsed('okx_spot'), baseAssets: baseAssetsOf('okx_spot'),
  })
  const { metricsByKey: gateFuturesMetrics } = useRealtimeMetrics(ref<Exchange>('gate_futures'), {
    autoConnect: false, enabled: isUsed('gate_futures'), baseAssets: baseAssetsOf('gate_futures'),
  })
  const { metricsByKey: gateSpotMetrics } = useRealtimeMetrics(ref<Exchange>('gate_spot'), {
    autoConnect: false, enabled: isUsed('gate_spot'), baseAssets: baseAssetsOf('gate_spot'),
  })
  const { metricsByKey: asterFuturesMetrics } = useRealtimeMetrics(ref<Exchange>('aster_futures'), {
    autoConnect: false, enabled: isUsed('aster_futures'), baseAssets: baseAssetsOf('aster_futures'),
  })
  const { metricsByKey: asterSpotMetrics } = useRealtimeMetrics(ref<Exchange>('aster_spot'), {
    autoConnect: false, enabled: isUsed('aster_spot'), baseAssets: baseAssetsOf('aster_spot'),
  })
  const { metricsByKey: bitgetFuturesMetrics } = useRealtimeMetrics(ref<Exchange>('bitget_futures'), {
    autoConnect: false, enabled: isUsed('bitget_futures'), baseAssets: baseAssetsOf('bitget_futures'),
  })
  const { metricsByKey: bitgetSpotMetrics } = useRealtimeMetrics(ref<Exchange>('bitget_spot'), {
    autoConnect: false, enabled: isUsed('bitget_spot'), baseAssets: baseAssetsOf('bitget_spot'),
  })
  const { metricsByKey: kucoinFuturesMetrics } = useRealtimeMetrics(ref<Exchange>('kucoin_futures'), {
    autoConnect: false, enabled: isUsed('kucoin_futures'), baseAssets: baseAssetsOf('kucoin_futures'),
  })
  const { metricsByKey: kucoinSpotMetrics } = useRealtimeMetrics(ref<Exchange>('kucoin_spot'), {
    autoConnect: false, enabled: isUsed('kucoin_spot'), baseAssets: baseAssetsOf('kucoin_spot'),
  })
  const { metricsByKey: hyperliquidFuturesMetrics } = useRealtimeMetrics(ref<Exchange>('hyperliquid_futures'), {
    autoConnect: false, enabled: isUsed('hyperliquid_futures'), baseAssets: baseAssetsOf('hyperliquid_futures'),
  })

  const byExchange = computed<Record<Exchange, Record<string, MetricsStreamItem>>>(() => ({
    binance_futures: binanceMetrics.value,
    bybit_futures: bybitMetrics.value,
    okx_swap: okxMetrics.value,
    gate_spot: gateSpotMetrics.value,
    gate_futures: gateFuturesMetrics.value,
    aster_futures: asterFuturesMetrics.value,
    aster_spot: asterSpotMetrics.value,
    bitget_futures: bitgetFuturesMetrics.value,
    bitget_spot: bitgetSpotMetrics.value,
    kucoin_futures: kucoinFuturesMetrics.value,
    kucoin_spot: kucoinSpotMetrics.value,
    hyperliquid_futures: hyperliquidFuturesMetrics.value,
    okx_spot: okxSpotMetrics.value,
    bybit_spot: bybitSpotMetrics.value,
    binance_spot: binanceSpotMetrics.value,
  }))

  const getItem = (exchange: Exchange, symbol: string): AppGridItem => {
    const metric = byExchange.value[exchange][toMarketKey(exchange, symbol)]
    return {
      exchange,
      symbol,
      baseAsset: getBaseAsset(exchange, symbol),
      volumeUsd: metric?.volume_usd ?? 0,
      change24hPercent: metric?.change_24h_percent ?? 0,
      natr: metric?.natr ?? null,
      natr1m30: metric?.natr_1m_30 ?? null,
      natr5m14: metric?.natr_5m_14 ?? null,
      range5m: metric?.range_5m ?? null,
      correlation: metric?.correlation ?? null,
      tradeCount24h: metric?.trade_count_24h ?? null,
      tickSize: getTickSize(exchange, symbol),
      updatedAtLabel: metric ? formatTime(metric.updated_at) : '—',
    }
  }

  return { getItem }
}
