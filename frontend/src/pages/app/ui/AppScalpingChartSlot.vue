<script setup lang="ts">
import { EXCHANGE_LOGOS as marketLogos } from '@/shared/lib/exchange'
import type { TwapMarkerEntry } from '@/shared/ui/candles-chart/model/twapSliceMarker'
import { computed, inject, provide, ref, watch } from 'vue'
import type { Ref } from 'vue'
import { UiTermSpinner } from '@/shared/ui/terminal'
import VatagaButton from '@/shared/ui/vataga-button/ui/VatagaButton.vue'
import TigerTradeButton from '@/shared/ui/tigertrade-button/ui/TigerTradeButton.vue'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { useChartAppearance } from '@/shared/lib/charts/appearance'
import { EXCHANGE_LABELS, supportsSeconds, supportsTwoHours, toMarketKey } from '@/shared/lib/exchange'
import { useWatchlist, type WatchlistGroup } from '@/shared/composables/useWatchlist'
import type { Exchange } from '@/shared/api'
import AppMiniChart from './AppMiniChart.vue'
import AppSymbolCardHeader from './AppSymbolCardHeader.vue'
import AppSymbolCardMetrics from './AppSymbolCardMetrics.vue'
import WorkspaceChartTopStats from './WorkspaceChartTopStats.vue'
import { ChartFeedbackKey, createChartFeedback } from '../model/useChartFeedback'
import { useChartLevels } from '../model/useChartLevels'
import { useAppMiniChartDensities } from '../model/useAppMiniChartDensities'
import type { DensitySettings } from '../model/density/settings'
import { buildScalpingDensityChartFilter } from '../model/scalping/useScalpingDensitySettings'
import type { Timeframe } from '../model/state'
import { GlobalChartSettingsKey, TigerTradeLinkGroupKey, type GlobalChartSettings } from '../model/useGlobalChartSettings'
import { ScalpingMetricsKey } from '../model/scalping/useScalpingMetrics'
import { ScalpingImpulseRawRowsKey } from '../model/scalping/useScalpingImpulses'
import { ScalpingTwapChartKey } from '../model/scalping/useScalpingTwaps'
import { ScalpingAlgoChartKey } from '../model/scalping/useScalpingAlgo'
import { buildAlgoSeriesEntry } from '../model/scalping/algoMarkers'
import { buildImpulseMarkers } from '../model/scalping/impulseMarkers'
import type { AlgoSeriesEntry } from '@/shared/ui/candles-chart/model/algoSeriesMarker'
import { type ScalpingChartSlot } from '../model/scalping/mock'
import { SCALPING_TIMEFRAMES } from '../model/scalping/timeframes'
import { SECOND_TIMEFRAMES, getTimeframeLabel } from '../model/state'
import type { AppGridItem } from '../model/types'
import { useScalpingChartTimeframes } from '../model/scalping/useScalpingChartTimeframes'

const props = withDefaults(defineProps<{
  chart: ScalpingChartSlot
  flash?: boolean
}>(), {
  flash: false,
})

const emit = defineEmits<{
  expand: [payload: { exchange: Exchange; symbol: string; timeframe: Timeframe }]
}>()

const EXCHANGE_LOGOS: Record<Exchange, string> = marketLogos

const { findSymbolByBaseAsset, getTickSize, isLoading: isSymbolsLoading } = useSymbolsData()

const symbol = computed<string | null>(() =>
  findSymbolByBaseAsset(props.chart.exchange, props.chart.baseAsset))

const tickSize = computed<string | null>(() =>
  symbol.value ? getTickSize(props.chart.exchange, symbol.value) : null)

const { appearance } = useChartAppearance()

const feedback = createChartFeedback()
provide(ChartFeedbackKey, feedback)

const chartShowFunding = inject<Ref<boolean>>('chartShowFunding', ref(false))
const chartShowVolume = inject<Ref<boolean>>('chartShowVolume', ref(false))

const displayVolumeUsd = computed<number | null>(() =>
  feedback.hoveredVolumeUsd.value !== null ? feedback.hoveredVolumeUsd.value : feedback.lastVolumeBase.value)

const metrics = inject(ScalpingMetricsKey, null)
const globalChartSettings = inject<GlobalChartSettings | null>(GlobalChartSettingsKey, null)
const tigerTradeLinkGroup = inject(TigerTradeLinkGroupKey, ref(''))

const chartExchange = computed(() => props.chart.exchange)
const chartSymbol = computed(() => symbol.value ?? '')
const showMarketLevels = computed(() =>
  symbol.value !== null && globalChartSettings?.showMarketLevels.value === true)
const { levels: chartLevels } = useChartLevels({
  exchange: chartExchange,
  symbol: chartSymbol,
  showMarketLevels,
  showBreakoutLevels: computed(() => false),
})

feedback.levels = chartLevels

const densitySettings = inject<Ref<DensitySettings> | null>('densitySettings', null)
const { densityItems } = useAppMiniChartDensities({
  showDensities: computed(() => props.chart.column === 'densities' && symbol.value !== null),
  symbol: chartSymbol,
  filter: computed(() => buildScalpingDensityChartFilter(props.chart.exchange, densitySettings?.value ?? null)),
})

watch(densityItems, (items) => {
  feedback.densityItems.value = items
}, { immediate: true })
feedback.twapSliceReference = computed(() => {
  if (feedback.lastCandleTimeMs.value === null) return null
  return {
    lastCandleTimeMs: feedback.lastCandleTimeMs.value,
    barIntervalSeconds: feedback.barIntervalSeconds.value,
  }
})

const item = computed(() =>
  metrics && symbol.value ? metrics.getItem(props.chart.exchange, symbol.value) : null)

const show = (key: keyof GlobalChartSettings): boolean => {
  const flag = globalChartSettings?.[key]
  return typeof flag === 'object' && flag !== null && 'value' in flag ? Boolean(flag.value) : true
}

const getChangeClass = (value: number): string => {
  if (value > 0) return 'app-page__change_positive'
  if (value < 0) return 'app-page__change_negative'
  return 'app-page__change_neutral'
}

const headerItem = computed<AppGridItem>(() => item.value ?? {
  exchange: props.chart.exchange,
  symbol: symbol.value ?? props.chart.baseAsset,
  baseAsset: props.chart.baseAsset,
  volumeUsd: 0,
  change24hPercent: 0,
  natr: null,
  natr1m30: null,
  natr5m14: null,
  range5m: null,
  correlation: null,
  tradeCount24h: null,
  tickSize: tickSize.value,
  updatedAtLabel: '—',
})

const getExchangeLabel = (value: Exchange): string => EXCHANGE_LABELS[value]
const getExchangeLogo = (value: Exchange): string => EXCHANGE_LOGOS[value]

const { watchGroup, setWatchGroup } = useWatchlist()
const marketKey = computed(() => toMarketKey(props.chart.exchange, symbol.value ?? props.chart.baseAsset))
const currentWatchGroup = computed<WatchlistGroup | null>(() => watchGroup(marketKey.value))
const onSetWatchGroup = (group: WatchlistGroup | null): void => {
  setWatchGroup(marketKey.value, group)
}

const impulseRows = inject(ScalpingImpulseRawRowsKey, null)
const algoChart = inject(ScalpingAlgoChartKey, null)
const twapChart = inject(ScalpingTwapChartKey, null)

const currentTwap = computed(() => {
  if (props.chart.column !== 'twap' || twapChart === null) return null
  const eventId = props.chart.eventId
  if (eventId === undefined) return null
  return twapChart.rows.value.find((row) => row.id === eventId) ?? null
})

watch(currentTwap, (row) => {
  if (row === null) return
  twapChart?.ensureSlices(row.twapId)
}, { immediate: true })

const twapEntries = computed<TwapMarkerEntry[]>(() => {
  const row = currentTwap.value
  if (row === null || twapChart === null) return []
  return [{
    twapId: row.twapId,
    side: row.side,
    startedAtMs: row.startedAt,
    endAtMs: row.startedAt + row.minutes * 60_000,
    slices: twapChart.slicesFor(row.twapId),
  }]
})


const timeframes = useScalpingChartTimeframes()

const timeframe = computed<Timeframe>(() => {
  const stored = timeframes.read(props.chart.id, props.chart.timeframe)
  if (SECOND_TIMEFRAMES.has(stored) && !supportsSeconds(props.chart.exchange)) return '1m'
  if (stored === '2h' && !supportsTwoHours(props.chart.exchange)) return '1h'
  return stored
})

const algoEntries = computed<AlgoSeriesEntry[]>(() => {
  if (props.chart.column !== 'algo' || algoChart === null) return []
  const entries: AlgoSeriesEntry[] = []
  for (const item of algoChart.seriesFor(props.chart.exchange, props.chart.baseAsset)) {
    const entry = buildAlgoSeriesEntry(item.id, item.side, item.pattern, item.prints)
    if (entry !== null) entries.push(entry)
  }
  return entries
})

const syncEventMarkers = (): void => {
  if (props.chart.column !== 'impulse' || impulseRows === null) {
    feedback.markers.value = []
    feedback.impulseBoxes.value = []
    return
  }
  const { markers, boxes } = buildImpulseMarkers(impulseRows.value, props.chart.exchange, props.chart.baseAsset, appearance)
  feedback.markers.value = markers
  feedback.impulseBoxes.value = boxes
}

watch(
  [
    () => props.chart.column,
    () => props.chart.exchange,
    () => props.chart.baseAsset,
    () => impulseRows?.value,
  ],
  syncEventMarkers,
  { immediate: true },
)

const timeframeOptions = computed<Timeframe[]>(() =>
  SCALPING_TIMEFRAMES.filter((value) => {
    if (SECOND_TIMEFRAMES.has(value)) return supportsSeconds(props.chart.exchange)
    if (value === '2h') return supportsTwoHours(props.chart.exchange)
    return true
  }))

const onExpand = (): void => {
  if (symbol.value) emit('expand', { exchange: props.chart.exchange, symbol: symbol.value, timeframe: timeframe.value })
}

const onTimeframeChange = (value: Timeframe): void => {
  const next = SCALPING_TIMEFRAMES.find((tf) => tf === value)
  if (!next || (SECOND_TIMEFRAMES.has(next) && !supportsSeconds(props.chart.exchange))) return
  if (next === '2h' && !supportsTwoHours(props.chart.exchange)) return
  timeframes.write(props.chart.id, next)
}
</script>

<template>
  <article
    class="scalping-chart"
    :class="{ 'scalping-chart_flash': flash }"
  >
    <AppSymbolCardHeader
      :item="headerItem"
      :exchange="chart.exchange"
      :is-expanded="false"
      :watch-group="currentWatchGroup"
      :is-impulses-active="false"
      :is-twaps-active="false"
      :is-tape-active="false"
      :min-impulse-volume-usd="0"
      :get-exchange-label="getExchangeLabel"
      :get-exchange-logo="getExchangeLogo"
      hide-impulse-controls
      show-timeframe-selector
      :timeframe-options="timeframeOptions"
      :active-timeframe="timeframe"
      :get-timeframe-label="getTimeframeLabel"
      @timeframe-change="onTimeframeChange"
      @toggle-expand="onExpand"
      @set-watch-group="onSetWatchGroup"
    />
    <div
      class="scalping-chart__body"
      :style="{ backgroundColor: appearance.backgroundColor }"
    >
      <AppMiniChart
        v-if="symbol"
        :exchange="chart.exchange"
        :symbol="symbol"
        :timeframe="timeframe"
        :tick-size="tickSize"
        :show-market-levels="false"
        :show-densities="false"
        :show-breakout-levels="false"
        :show-impulse-boxes="false"
        :min-impulse-volume-usd="0"
        :twap-entries="twapEntries"
        :algo-entries="algoEntries"
      />
      <div
        v-else-if="isSymbolsLoading"
        class="scalping-chart__loading"
      >
        <UiTermSpinner :size="22" />
      </div>
      <span
        v-else
        class="scalping-chart__placeholder"
      >{{ chart.baseAsset }}</span>
      <div
        v-if="symbol"
        class="scalping-chart__top"
        :style="{ right: `${feedback.priceScaleWidth.value + 6}px` }"
      >
        <div class="scalping-chart__tools">
          <AppSymbolCardMetrics
            v-if="item"
            :item="item"
            :get-change-class="getChangeClass"
            on-chart
          />
          <div
            v-if="show('showVatagaButton') || show('showTigerTradeButton')"
            class="scalping-chart__terminals"
          >
            <VatagaButton
              v-if="show('showVatagaButton')"
              :exchange="chart.exchange"
              :symbol="symbol"
            />
            <TigerTradeButton
              v-if="show('showTigerTradeButton')"
              :exchange="chart.exchange"
              :symbol="symbol"
              :link-group="tigerTradeLinkGroup"
            />
          </div>
        </div>
        <WorkspaceChartTopStats
          :exchange="chart.exchange"
          :symbol="symbol"
          :last-price="feedback.lastClose.value"
          :display-volume-usd="displayVolumeUsd"
          :show-funding="chartShowFunding"
          :show-candle-volume="chartShowVolume"
          :price-scale-width="feedback.priceScaleWidth.value"
        />
      </div>
    </div>
  </article>
</template>

<style lang="scss">
@keyframes scalping-chart-flash {
  0%,
  100% {
    opacity: 0;
  }

  50% {
    opacity: 1;
  }
}

.app-page.app-page {
  & .scalping-chart {
    position: relative;
    display: flex;
    flex-direction: column;
    min-height: 0;
    height: 100%;
    overflow: hidden;
  }

  & .scalping-chart::after {
    content: '';
    position: absolute;
    inset: 0;
    z-index: 3;
    border: 2px solid var(--scalping-accent);
    border-radius: var(--scalping-card-radius);
    box-shadow: 0 0 10px color-mix(in srgb, var(--scalping-accent), transparent 55%),
      inset 0 0 10px color-mix(in srgb, var(--scalping-accent), transparent 75%);
    opacity: 0;
    pointer-events: none;
  }

  & .scalping-chart_flash::after {
    animation: scalping-chart-flash 0.55s ease-in-out 3;
  }

  & .scalping-chart__body {
    position: relative;
    flex: 1;
    min-height: 0;
    overflow: hidden;
  }

  & .scalping-chart__top {
    position: absolute;
    top: 6px;
    left: 6px;
    z-index: 10;
    display: flex;
    align-items: flex-start;
    gap: 6px;
    pointer-events: none;

    & .workspace-chart-top-stats {
      position: static;
      flex: none;
      margin-left: auto;
    }
  }

  & .scalping-chart__tools {
    flex: 1 1 auto;
    min-width: 0;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
  }

  & .scalping-chart__terminals {
    display: flex;
    align-items: center;
    gap: 4px;
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.12s ease;
  }

  & .scalping-chart:hover .scalping-chart__terminals,
  & .scalping-chart__terminals:focus-within {
    opacity: 1;
    pointer-events: auto;
  }

  & .scalping-chart__loading {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  & .scalping-chart__placeholder {
    position: absolute;
    top: 50%;
    left: 50%;
    transform: translate(-50%, -50%);
    color: color-mix(in srgb, var(--scalping-accent), transparent 78%);
    font-family: var(--app-font-terminal);
    font-size: 20px;
    font-weight: 700;
    letter-spacing: 0.08em;
    user-select: none;
    pointer-events: none;
  }
}
</style>
