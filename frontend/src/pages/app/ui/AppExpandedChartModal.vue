<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import type { Exchange } from '@/shared/api'
import type { WatchlistGroup } from '@/shared/composables/useWatchlist'
import AppSymbolCard from './AppSymbolCard.vue'
import type { Timeframe } from '../model/state'
import type { AppGridItem } from '../model/types'
import { EXPANDED_CHART_ANIMATION_MS } from '../model/expandedChart'

interface Props {
  item: AppGridItem
  exchange: Exchange
  exchangeOptions: Exchange[]
  timeframe: Timeframe
  timeframeOptions: Timeframe[]
  watchGroup: WatchlistGroup | null
  chartShowBreakoutLevels: boolean
  chartShowMarketLevels: boolean
  chartShowTrendLines: boolean
  showImpulses: boolean
  showDensities: boolean
  showTwaps: boolean
  showTape: boolean
  minImpulseVolumeUsd: number
  showVatagaButton: boolean
  showTigerTradeButton: boolean
  tigerTradeLinkGroup: string
  densitiesBaseAsset: string | null
  getExchangeLabel: (value: Exchange) => string
  getExchangeLogo: (value: Exchange) => string
  getChangeClass: (value: number) => string
  getTimeframeLabel: (value: Timeframe) => string
}

const props = defineProps<Props>()

const isReady = ref(false)
const isChartVisible = ref(false)
let chartRevealTimer: ReturnType<typeof setTimeout> | null = null

onMounted(() => {
  requestAnimationFrame(() => {
    requestAnimationFrame(() => {
      isReady.value = true
      chartRevealTimer = setTimeout(() => {
        chartRevealTimer = null
        isChartVisible.value = true
      }, EXPANDED_CHART_ANIMATION_MS)
    })
  })
})

onBeforeUnmount(() => {
  if (chartRevealTimer !== null) {
    clearTimeout(chartRevealTimer)
    chartRevealTimer = null
  }
})

const emit = defineEmits<{
  close: []
  openIndicators: []
  openChartSettings: []
  exchangeChange: [value: Exchange]
  timeframeChange: [value: Timeframe]
  setWatchGroup: [group: WatchlistGroup | null]
  toggleImpulses: []
  toggleTwaps: []
  toggleTape: []
  'update:minImpulseVolumeUsd': [value: number]
}>()

let pressStartedOnBackdrop = false

const onBackdropMouseDown = (event: MouseEvent): void => {
  pressStartedOnBackdrop = event.target === event.currentTarget
}

const onBackdropClick = (event: MouseEvent): void => {
  if (event.target !== event.currentTarget) return
  if (!pressStartedOnBackdrop) return
  pressStartedOnBackdrop = false
  emit('close')
}
</script>

<template>
  <div
    class="app-page__expanded-modal-backdrop"
    @mousedown="onBackdropMouseDown"
    @click="onBackdropClick"
  >
    <div
      class="app-page__expanded-modal-shell"
      :class="{ 'app-page__expanded-modal-shell_ready': isReady }"
    >
      <AppSymbolCard
        class="app-page__expanded-modal-card"
        :defer-chart="!isChartVisible"
        :item="props.item"
        :exchange="props.exchange"
        :is-expanded="true"
        :watch-group="props.watchGroup"
        :timeframe="props.timeframe"
        :fullscreen-timeframe="props.timeframe"
        :chart-show-breakout-levels="props.chartShowBreakoutLevels"
        :chart-show-market-levels="props.chartShowMarketLevels"
        :chart-show-trend-lines="props.chartShowTrendLines"
        :show-impulses="props.showImpulses"
        :show-densities="props.showDensities"
        :show-twaps="props.showTwaps"
        :show-tape="props.showTape"
        :min-impulse-volume-usd="props.minImpulseVolumeUsd"
        :show-vataga-button="props.showVatagaButton"
        :show-tiger-trade-button="props.showTigerTradeButton"
        :tiger-trade-link-group="props.tigerTradeLinkGroup"
        :densities-base-asset="props.densitiesBaseAsset"
        :show-timeframe-selector="true"
        :timeframe-options="props.timeframeOptions"
        :exchange-options="props.exchangeOptions"
        :show-chart-actions="true"
        :get-exchange-label="props.getExchangeLabel"
        :get-exchange-logo="props.getExchangeLogo"
        :get-change-class="props.getChangeClass"
        :get-timeframe-label="props.getTimeframeLabel"
        @toggle-expand="emit('close')"
        @open-indicators="emit('openIndicators')"
        @open-chart-settings="emit('openChartSettings')"
        @exchange-change="emit('exchangeChange', $event)"
        @timeframe-change="emit('timeframeChange', $event)"
        @set-watch-group="emit('setWatchGroup', $event)"
        @toggle-impulses="emit('toggleImpulses')"
        @toggle-twaps="emit('toggleTwaps')"
        @toggle-tape="emit('toggleTape')"
        @update:min-impulse-volume-usd="emit('update:minImpulseVolumeUsd', $event)"
      />
    </div>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__expanded-modal-backdrop {
    position: fixed;
    inset: 0;
    z-index: 70;
    display: flex;
    align-items: stretch;
    justify-content: stretch;
    padding: calc(var(--app-expanded-header-offset, 32px) + 32px) 32px 32px;
    background: color-mix(in srgb, var(--app-backdrop-base), transparent 18%);
    backdrop-filter: blur(2px);
  }

  & .app-page__expanded-modal-shell {
    flex: 1;
    display: flex;
    min-width: 0;
    min-height: 0;
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-lg);
    background-color: var(--app-surface-solid);
    box-shadow: 0 12px 40px rgba(0, 0, 0, 0.5);
    overflow: hidden;
    opacity: 0;
    transform: scale(0.96);
    transition: transform 0.35s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.35s ease;
  }

  & .app-page__expanded-modal-shell_ready {
    opacity: 1;
    transform: scale(1);
  }

  & .app-page__expanded-modal-card {
    flex: 1;
    min-width: 0;
    min-height: 0;
    border: 0;
    background: transparent;
  }

  & .expanded-chart-enter-active,
  & .expanded-chart-leave-active {
    transition: opacity 0.35s ease;
  }

  & .expanded-chart-enter-from,
  & .expanded-chart-leave-to {
    opacity: 0;
  }

  & .expanded-chart-leave-to .app-page__expanded-modal-shell {
    opacity: 0;
    transform: scale(0.96);
  }
}

.app-page.app-page_mobile {
  & .app-page__expanded-modal-backdrop {
    z-index: 72;
    padding: 0;
  }

  & .app-page__expanded-modal-shell {
    border: 0;
    border-radius: 0;
    box-shadow: none;
  }
}
</style>
