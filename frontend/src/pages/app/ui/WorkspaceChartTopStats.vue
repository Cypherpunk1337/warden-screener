<script setup lang="ts">
import { computed, toRef, useSlots } from 'vue'
import type { Exchange } from '@/shared/api'
import { useRealtimeFunding } from '@/shared/composables/useRealtimeFunding'
import { formatVolumeShort } from '../model/format'

const props = withDefaults(defineProps<{
  exchange: Exchange
  symbol: string
  lastPrice: number | null
  displayVolumeUsd: number | null
  showFunding: boolean
  showCandleVolume: boolean
  priceScaleWidth?: number
}>(), {
  priceScaleWidth: 0,
})

const exchangeRef = toRef(props, 'exchange')

const { getRate, getCountdownMs } = useRealtimeFunding(exchangeRef, { enabled: toRef(props, 'showFunding') })

const fundingRateText = computed<string | null>(() => {
  const rate = getRate(props.symbol)
  if (rate === null) return null
  const pct = rate * 100
  const sign = pct > 0 ? '+' : ''
  return `${sign}${pct.toFixed(4)}%`
})

const fundingCountdownText = computed<string | null>(() => {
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

const displayVolumeText = computed<string | null>(() =>
  props.displayVolumeUsd === null ? null : `$${formatVolumeShort(props.displayVolumeUsd)}`,
)

const shouldShowFundingPill = computed(() => props.showFunding && hasFunding.value)
const shouldShowCandleVolumePill = computed(() => props.showCandleVolume && displayVolumeText.value !== null)

const slots = useSlots()

const hasAnyPill = computed(() =>
  shouldShowFundingPill.value
  || shouldShowCandleVolumePill.value,
)

const shouldRender = computed(() =>
  props.priceScaleWidth > 0 && (hasAnyPill.value || Boolean(slots.default)),
)
</script>

<template>
  <div
    v-if="shouldRender"
    class="workspace-chart-top-stats"
    :style="{ right: `${props.priceScaleWidth + 6}px` }"
  >
    <slot />
    <div
      v-if="shouldShowFundingPill"
      class="workspace-chart-top-stats__pill workspace-chart-top-stats__pill_funding"
    >
      <span class="workspace-chart-top-stats__label">F:</span>
      <span class="workspace-chart-top-stats__value">{{ fundingRateText }}</span>
      <span class="workspace-chart-top-stats__sep">·</span>
      <span class="workspace-chart-top-stats__value">{{ fundingCountdownText }}</span>
    </div>
    <div
      v-if="shouldShowCandleVolumePill"
      class="workspace-chart-top-stats__pill"
    >
      <span class="workspace-chart-top-stats__label">V:</span>
      <span class="workspace-chart-top-stats__value">{{ displayVolumeText }}</span>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.workspace-chart-top-stats {
  position: absolute;
  top: 6px;
  z-index: 10;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
  pointer-events: none;
}

.workspace-chart-top-stats__pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 8px;
  background: color-mix(in srgb, var(--app-surface), transparent 25%);
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-md);
  font-size: 12px;
  font-weight: 600;
  line-height: 1;
  color: var(--app-text);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;

  & .workspace-chart-top-stats__value {
    color: color-mix(in srgb, var(--app-text), transparent 22%);
  }
}

.workspace-chart-top-stats__pill_funding {
  background: var(--app-surface);
  color: var(--app-accent);

  & .workspace-chart-top-stats__label {
    color: var(--app-accent);
    opacity: 0.75;
  }

  & .workspace-chart-top-stats__value {
    color: var(--app-accent);
  }

  & .workspace-chart-top-stats__sep {
    color: var(--app-accent);
    opacity: 0.5;
  }
}

.workspace-chart-top-stats__label {
  color: var(--app-muted);
  font-weight: 500;
}

.workspace-chart-top-stats__sep {
  color: var(--app-muted);
}

.workspace-chart-top-stats__value_up {
  color: var(--app-positive, #10b981);
}

.workspace-chart-top-stats__value_down {
  color: var(--app-negative, #ef4444);
}
</style>
