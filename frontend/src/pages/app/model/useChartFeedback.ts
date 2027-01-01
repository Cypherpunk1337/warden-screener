import type { SeriesMarker, Time } from 'lightweight-charts'
import { computed, ref } from 'vue'
import type { ComputedRef, InjectionKey, Ref } from 'vue'
import type { FundingMarkerInput } from '@/shared/ui/candles-chart/model/fundingMarker'
import type { TwapSliceMarkerReference } from '@/shared/ui/candles-chart/model/twapSliceMarker'
import type {
  CandlesChartImpulseBoxInput,
  CandlesChartDensityInput,
  CandlesChartLevelInput,
} from '@/shared/lib/charts/controller'
import type { ChartDrawing } from '@/shared/lib/charts/drawings'
import type { AggTradeRecord } from './useBinanceAggTrade1s'

export interface ChartOverlayRect {
  left: number
  top: number
  right: number
  bottom: number
}

export interface ChartFeedback {
  lastClose: Ref<number | null>
  lastCandleTimeMs: Ref<number | null>
  lastVolumeBase: Ref<number | null>
  barIntervalSeconds: Ref<number>
  hoveredVolumeUsd: Ref<number | null>
  priceScaleWidth: Ref<number>
  leftOverlayRects: Ref<ChartOverlayRect[]>
  fundingMarker: ComputedRef<FundingMarkerInput | null>
  twapSliceReference: ComputedRef<TwapSliceMarkerReference | null>
  impulseBoxes: Ref<CandlesChartImpulseBoxInput[]>
  markers: Ref<SeriesMarker<Time>[]>
  densityItems: Ref<CandlesChartDensityInput[]>
  levels: Ref<CandlesChartLevelInput[]> | ComputedRef<CandlesChartLevelInput[]>
  trendLines: Ref<ChartDrawing[]> | ComputedRef<ChartDrawing[]>
  rawTrades: Ref<AggTradeRecord[]>
  rawTradesLoadMore: () => Promise<void>
  rawTradesCanLoadMore: Ref<boolean>
  rawTradesIsLoadingHistory: Ref<boolean>
}

export const ChartFeedbackKey: InjectionKey<ChartFeedback> = Symbol('chart-feedback')

export const createChartFeedback = (): ChartFeedback => ({
  lastClose: ref<number | null>(null),
  lastCandleTimeMs: ref<number | null>(null),
  lastVolumeBase: ref<number | null>(null),
  barIntervalSeconds: ref(60),
  hoveredVolumeUsd: ref<number | null>(null),
  priceScaleWidth: ref(0),
  leftOverlayRects: ref<ChartOverlayRect[]>([]),
  fundingMarker: computed(() => null),
  twapSliceReference: computed(() => null),
  impulseBoxes: ref<CandlesChartImpulseBoxInput[]>([]),
  markers: ref<SeriesMarker<Time>[]>([]),
  densityItems: ref<CandlesChartDensityInput[]>([]),
  levels: ref<CandlesChartLevelInput[]>([]),
  trendLines: ref<ChartDrawing[]>([]),
  rawTrades: ref<AggTradeRecord[]>([]),
  rawTradesLoadMore: async (): Promise<void> => {},
  rawTradesCanLoadMore: ref(false),
  rawTradesIsLoadingHistory: ref(false),
})
