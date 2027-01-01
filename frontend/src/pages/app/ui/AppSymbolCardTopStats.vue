<script setup lang="ts">
import { computed, inject, ref, toRef, type Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import { useRealtimeFunding } from '@/shared/composables/useRealtimeFunding'
import { formatVolumeShort } from '../model/format'
import { ChartFeedbackKey, createChartFeedback } from '../model/useChartFeedback'
import AppBigTradeChartControls from './AppBigTradeChartControls.vue'

const props = defineProps<{
  exchange: Exchange
  symbol: string
  showBigTradeControls: boolean
}>()

const chartShowFunding = inject<Ref<boolean>>('chartShowFunding', ref(false))
const chartShowVolume = inject<Ref<boolean>>('chartShowVolume', ref(false))
const feedback = inject(ChartFeedbackKey, createChartFeedback, true)


const exchangeRef = toRef(props, 'exchange')

const { getRate, getCountdownMs } = useRealtimeFunding(exchangeRef)

const fundingRateText = computed(() => {
  const rate = getRate(props.symbol)
  if (rate === null) return null
  const pct = rate * 100
  const sign = pct > 0 ? '+' : ''
  return `${sign}${pct.toFixed(4)}%`
})

const fundingCountdownText = computed(() => {
  const ms = getCountdownMs(props.symbol)
  if (ms === null) return null
  const total = Math.floor(ms / 1000)
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  const pad = (n: number): string => n.toString().padStart(2, '0')
  return `${pad(h)}:${pad(m)}:${pad(s)}`
})

const hasFunding = computed(() => fundingRateText.value !== null && fundingCountdownText.value !== null)

const lastCandleVolumeUsd = computed<number | null>(() => {
  const v = feedback.lastVolumeBase.value
  return v !== null && Number.isFinite(v) ? v : null
})

const displayVolumeUsd = computed<number | null>(() =>
  feedback.hoveredVolumeUsd.value !== null ? feedback.hoveredVolumeUsd.value : lastCandleVolumeUsd.value,
)

const displayVolumeText = computed(() =>
  displayVolumeUsd.value === null ? '' : `$${formatVolumeShort(displayVolumeUsd.value)}`,
)

const priceScaleWidth = computed(() => feedback.priceScaleWidth.value)
const showBigTradeControlsEffective = computed(() => props.showBigTradeControls)
</script>

<template>
  <div
    v-if="priceScaleWidth > 0 && (showBigTradeControlsEffective || (hasFunding && chartShowFunding) || (displayVolumeUsd !== null && chartShowVolume))"
    class="app-page__cell-chart-top-stats"
  >
    <AppBigTradeChartControls v-if="showBigTradeControlsEffective" />
    <div
      v-if="hasFunding && chartShowFunding"
      class="app-page__cell-chart-funding-stat"
    >
      <span class="app-page__cell-chart-funding-stat-label">F:</span>
      <span class="app-page__cell-chart-funding-stat-value">{{ fundingRateText }}</span>
      <span class="app-page__cell-chart-funding-stat-sep">·</span>
      <span class="app-page__cell-chart-funding-stat-value">{{ fundingCountdownText }}</span>
    </div>
    <div
      v-if="displayVolumeUsd !== null && chartShowVolume"
      class="app-page__cell-chart-hover-stat"
    >
      <span class="app-page__cell-chart-hover-stat-label">V:</span>
      <span class="app-page__cell-chart-hover-stat-value">{{ displayVolumeText }}</span>
    </div>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__cell-chart-top-stats {
    flex: none;
    margin-left: auto;
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 4px;
    pointer-events: none;
  }

  & .app-page__cell-chart-hover-stat {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 4px 8px;
    font-family: var(--app-font-mono);
    background: color-mix(in srgb, var(--app-surface), transparent 25%);
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-md);
    font-size: 12px;
    font-weight: 600;
    line-height: 1;
    color: var(--app-text);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  & .app-page__cell-chart-hover-stat-label {
    color: var(--app-muted);
    font-weight: 500;
  }

  & .app-page__cell-chart-hover-stat-value {
    color: color-mix(in srgb, var(--app-text), transparent 22%);
  }

  & .app-page__cell-chart-funding-stat {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 4px 8px;
    font-family: var(--app-font-mono);
    background: var(--app-surface);
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-md);
    font-size: 12px;
    font-weight: 600;
    line-height: 1;
    color: var(--app-accent);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  & .app-page__cell-chart-funding-stat-label {
    color: var(--app-accent);
    opacity: 0.75;
    font-weight: 500;
  }

  & .app-page__cell-chart-funding-stat-value {
    color: var(--app-accent);
  }

  & .app-page__cell-chart-funding-stat-sep {
    color: var(--app-accent);
    opacity: 0.5;
  }
}

.app-page.app-page_mobile {
  & .app-page__cell-chart-top-stats {
    margin-left: 0;
    align-items: flex-start;
  }
}
</style>
