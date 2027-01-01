<script setup lang="ts">
import { supportsSeconds, supportsTwoHours } from '@/shared/lib/exchange'

import { computed, inject, ref, toRef } from 'vue'
import type { Exchange } from '@/shared/api'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { useEffectiveChartSettings } from '../model/useEffectiveChartSettings'
import WorkspaceChartView from './WorkspaceChartView.vue'
import AppBigTradeChartControls from './AppBigTradeChartControls.vue'
import WorkspaceSecondChartView from './WorkspaceSecondChartView.vue'
import WorkspaceChartTopStats from './WorkspaceChartTopStats.vue'
import WorkspaceChartDrawingsToolbar from './WorkspaceChartDrawingsToolbar.vue'
import VatagaButton from '@/shared/ui/vataga-button/ui/VatagaButton.vue'
import TigerTradeButton from '@/shared/ui/tigertrade-button/ui/TigerTradeButton.vue'
import { ChartDrawingsKey } from '../model/useChartDrawings'
import { TigerTradeLinkGroupKey } from '../model/useGlobalChartSettings'
import type { WidgetInstance } from '../model/useWorkspaces'
import type { ChartDrawing } from '@/shared/lib/charts/drawings'

type Timeframe = '1s' | '5s' | '15s' | '1m' | '5m' | '15m' | '1h' | '2h' | '4h' | '1d'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  'update:config': [patch: Record<string, unknown>]
  'update:serverTrendLines': [lines: ChartDrawing[]]
}>()

const drawingsApi = inject(ChartDrawingsKey, null)
const tigerTradeLinkGroupRef = inject(TigerTradeLinkGroupKey, null)
const tigerTradeLinkGroup = computed<string>(() => tigerTradeLinkGroupRef?.value ?? '0')

const effective = useEffectiveChartSettings(
  toRef(props, 'widget'),
  (patch) => emit('update:config', patch),
)

const onIndicatorRemove = (): void => {
  effective.setOverride('showCandleVolume', false)
}

const exchange = computed<Exchange>(() => {
  const e = props.widget.config?.exchange
  return (typeof e === 'string' && e.length > 0 ? e : 'binance_futures') as Exchange
})

const timeframe = computed<Timeframe>(() => {
  const t = props.widget.config?.timeframe
  if (!supportsSeconds(exchange.value) && (t === '1s' || t === '5s' || t === '15s')) return '1m'
  if (!supportsTwoHours(exchange.value) && t === '2h') return '1h'
  const allowed: Timeframe[] = ['1s', '5s', '15s', '1m', '5m', '15m', '1h', '2h', '4h', '1d']
  return (typeof t === 'string' && (allowed as string[]).includes(t) ? t : '1m') as Timeframe
})

const stripQuoteSuffix = (sym: string): string =>
  sym.replace(/[-_]?USDT-?SWAP$/i, '').replace(/[-_]?USDT$/i, '').replace(/[-_]?USDC$/i, '')

const baseAsset = computed<string>(() => {
  const ba = props.widget.config?.baseAsset
  if (typeof ba === 'string' && ba.length > 0) return ba
  const legacy = props.widget.config?.symbol
  if (typeof legacy === 'string' && legacy.length > 0) {
    const stripped = stripQuoteSuffix(legacy)
    return stripped || legacy
  }
  return 'BTC'
})

const { findSymbolByBaseAsset } = useSymbolsData()

const heuristicSymbol = (ex: Exchange, ba: string): string => {
  if (ex === 'okx_swap') return `${ba}-USDT-SWAP`
  if (ex === 'okx_spot') return `${ba}-USDT`
  if (ex === 'gate_spot' || ex === 'gate_futures') return `${ba}_USDT`
  if (ex === 'kucoin_spot') return `${ba}-USDT`
  if (ex === 'kucoin_futures') return `${ba === 'BTC' ? 'XBT' : ba}USDTM`
  if (ex === 'hyperliquid_futures') return ba
  return `${ba}USDT`
}

const symbol = computed<string>(() => {
  const resolved = findSymbolByBaseAsset(exchange.value, baseAsset.value)
  if (resolved) return resolved
  const hasBaseAsset = typeof props.widget.config?.baseAsset === 'string' && props.widget.config.baseAsset.length > 0
  if (!hasBaseAsset) {
    const legacy = props.widget.config?.symbol
    if (typeof legacy === 'string' && legacy.length > 0) return legacy
  }
  return heuristicSymbol(exchange.value, baseAsset.value)
})

const isSecondsMode = computed(() => timeframe.value === '1s' || timeframe.value === '5s' || timeframe.value === '15s')

const lastPrice = ref<number | null>(null)
const onLastPrice = (value: number | null): void => {
  lastPrice.value = value
}

const displayVolumeUsd = ref<number | null>(null)
const onDisplayVolumeUsd = (value: number | null): void => {
  displayVolumeUsd.value = value
}

const priceScaleWidth = ref(0)
const onPriceScaleWidth = (value: number): void => {
  priceScaleWidth.value = value
}

const minImpulseVolumeUsd = computed<number>(() => {
  const v = props.widget.config?.minImpulseVolumeUsd
  return typeof v === 'number' && Number.isFinite(v) && v >= 0 ? v : 0
})
</script>

<template>
  <div class="ws-chart-widget-root">
    <WorkspaceSecondChartView
      v-if="isSecondsMode"
      :exchange="exchange"
      :symbol="symbol"
      :base-asset="baseAsset"
      :timeframe="(timeframe as '1s' | '5s' | '15s')"
      :show-market-levels="effective.showMarketLevels.value"
      :show-trend-lines="effective.showTrendLines.value"
      :show-funding="effective.showFunding.value"
      :show-densities="effective.showDensities.value"
      :show-impulses="effective.showImpulses.value"
      :show-candle-volume="effective.showCandleVolume.value"
      :show-drawings="effective.showDrawings.value"
      :min-impulse-volume-usd="minImpulseVolumeUsd"
      @update:last-price="onLastPrice"
      @update:display-volume-usd="onDisplayVolumeUsd"
      @update:price-scale-width="onPriceScaleWidth"
      @update:server-trend-lines="(v) => emit('update:serverTrendLines', v)"
      @indicator-remove="onIndicatorRemove"
    />
    <WorkspaceChartView
      v-else
      :exchange="exchange"
      :symbol="symbol"
      :base-asset="baseAsset"
      :timeframe="timeframe"
      :show-market-levels="effective.showMarketLevels.value"
      :show-trend-lines="effective.showTrendLines.value"
      :show-funding="effective.showFunding.value"
      :show-densities="effective.showDensities.value"
      :show-impulses="effective.showImpulses.value"
      :show-candle-volume="effective.showCandleVolume.value"
      :show-drawings="effective.showDrawings.value"
      :min-impulse-volume-usd="minImpulseVolumeUsd"
      @update:last-price="onLastPrice"
      @update:display-volume-usd="onDisplayVolumeUsd"
      @update:price-scale-width="onPriceScaleWidth"
      @update:server-trend-lines="(v) => emit('update:serverTrendLines', v)"
      @indicator-remove="onIndicatorRemove"
    />
    <div class="ws-chart-widget-root__tools">
      <div
        v-if="effective.showVatagaButton.value || effective.showTigerTradeButton.value"
        class="ws-chart-widget-root__terminals"
      >
        <VatagaButton
          v-if="effective.showVatagaButton.value"
          :exchange="exchange"
          :symbol="symbol"
        />
        <TigerTradeButton
          v-if="effective.showTigerTradeButton.value"
          :exchange="exchange"
          :symbol="symbol"
          :link-group="tigerTradeLinkGroup"
        />
      </div>
      <WorkspaceChartDrawingsToolbar
        v-if="effective.showDrawings.value && drawingsApi"
        class="ws-chart-widget-root__drawings"
        :drawings-api="drawingsApi"
      />
    </div>
    <WorkspaceChartTopStats
      :exchange="exchange"
      :symbol="symbol"
      :last-price="lastPrice"
      :display-volume-usd="displayVolumeUsd"
      :price-scale-width="priceScaleWidth"
      :show-funding="effective.showFunding.value"
      :show-candle-volume="effective.showCandleVolume.value"
    >
      <AppBigTradeChartControls v-if="effective.showImpulses.value" />
    </WorkspaceChartTopStats>
  </div>
</template>

<style lang="scss" scoped>
.ws-chart-widget-root {
  position: relative;
  width: 100%;
  height: 100%;
}

.ws-chart-widget-root__tools {
  position: absolute;
  top: 6px;
  left: 6px;
  z-index: 12;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  pointer-events: none;
}

.ws-chart-widget-root__terminals {
  display: flex;
  flex-direction: column;
  gap: 4px;

  & > * {
    pointer-events: auto;
  }
}

.ws-chart-widget-root__drawings {
  flex-direction: column;
  pointer-events: auto;
}

</style>
