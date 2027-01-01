import { computed, onBeforeUnmount, onMounted, ref, watch, type ComputedRef, type Ref } from 'vue'
import { apiClient, type Exchange, type ChartTrendLine } from '@/shared/api'
import { useRealtimeTrendLines, useTabVisibility } from '@/shared/composables'
import { toUnixSeconds } from '@/shared/lib/charts/levels'
import { EXCHANGE_FILTER_MAP, toExchangeParams } from '@/shared/lib/exchange'
import type { ChartDrawing, TrendLineDrawing } from '@/shared/lib/charts/drawings'
import { useChartAppearance } from '@/shared/lib/charts/appearance'

const MAX_DISTANCE_PCT = 10
const TREND_LINE_ALPHA = 0.8

const { appearance: chartAppearance } = useChartAppearance()

const serverTrendLineColor = (): string => {
  const normalized = chartAppearance.levelColor.replace('#', '')
  if (normalized.length !== 6) return chartAppearance.levelColor
  const r = Number.parseInt(normalized.slice(0, 2), 16)
  const g = Number.parseInt(normalized.slice(2, 4), 16)
  const b = Number.parseInt(normalized.slice(4, 6), 16)
  if (!Number.isFinite(r) || !Number.isFinite(g) || !Number.isFinite(b)) return chartAppearance.levelColor
  return `rgba(${r}, ${g}, ${b}, ${TREND_LINE_ALPHA})`
}

const toTrendLineFromServer = (item: ChartTrendLine): TrendLineDrawing | null => {
  const startTime = toUnixSeconds(item.start.time)
  const endTime = toUnixSeconds(item.end.time)
  if (startTime === null || endTime === null) return null
  if (!Number.isFinite(item.start.price) || !Number.isFinite(item.end.price)) return null
  return {
    id: `server_trend_${item.id}`,
    type: 'trend_line',
    startTime,
    startPrice: item.start.price,
    endTime,
    endPrice: item.end.price,
    color: serverTrendLineColor(),
    extendLeft: false,
    extendRight: true,
    touchPoints: item.touches
      .map((tp) => {
        const t = toUnixSeconds(tp.time)
        if (t === null || !Number.isFinite(tp.price)) return null
        return { time: t, price: tp.price }
      })
      .filter((p): p is { time: number; price: number } => p !== null),
  }
}

interface UseChartTrendLinesOptions {
  exchange: Ref<Exchange> | ComputedRef<Exchange>
  symbol: Ref<string> | ComputedRef<string>
  show: Ref<boolean> | ComputedRef<boolean>
  currentPrice: Ref<number | null> | ComputedRef<number | null>
}

export const useChartTrendLines = ({ exchange, symbol, show, currentPrice }: UseChartTrendLinesOptions) => {
  const rawTrendLines = ref<TrendLineDrawing[]>([])
  const {
    items: realtimeItems,
    replaceFromApi,
    subscribe: subscribeTrendLines,
    unsubscribe: unsubscribeTrendLines,
  } = useRealtimeTrendLines({ autoConnect: false })

  const isAllowed = (): boolean => show.value

  const reload = async (): Promise<void> => {
    if (!isAllowed()) {
      replaceFromApi([])
      return
    }
    try {
      const raw = await apiClient.getTrendLines(...toExchangeParams(exchange.value), { symbol: symbol.value })
      replaceFromApi(raw ?? [])
    } catch {
      replaceFromApi([])
    }
  }

  const ensureSubscription = (): void => {
    if (isAllowed()) {
      subscribeTrendLines({ symbol: symbol.value, filters: [EXCHANGE_FILTER_MAP[exchange.value]] })
    } else {
      unsubscribeTrendLines()
    }
  }

  watch(realtimeItems, (next) => {
    rawTrendLines.value = next
      .map(toTrendLineFromServer)
      .filter((item): item is TrendLineDrawing => item !== null)
  })

  const trendLines = computed<ChartDrawing[]>(() => {
    const price = currentPrice.value
    if (price === null || !Number.isFinite(price) || price <= 0) return rawTrendLines.value
    return rawTrendLines.value.filter((l) => Math.abs(l.endPrice - price) / price * 100 <= MAX_DISTANCE_PCT)
  })

  watch([exchange, symbol], () => {
    ensureSubscription()
    void reload()
  })

  watch(show, () => {
    ensureSubscription()
    void reload()
  })

  useTabVisibility({
    onResume: () => {
      ensureSubscription()
      void reload()
    },
  })

  onMounted(() => {
    ensureSubscription()
    void reload()
  })

  onBeforeUnmount(() => {
    unsubscribeTrendLines()
  })

  return { trendLines }
}
