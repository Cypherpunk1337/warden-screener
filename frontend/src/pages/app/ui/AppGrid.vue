<script setup lang="ts">
import type { Exchange } from '@/shared/api'
import type { WatchlistGroup } from '@/shared/composables/useWatchlist'
import { useIsMobile } from '@/shared/composables/useIsMobile'
import AppSymbolCard from './AppSymbolCard.vue'
import type { Timeframe } from '../model/state'
import type { AppGridItem } from '../model/types'

interface Props {
  isSymbolsLoading: boolean
  isEmpty: boolean
  gridColumns: number
  gridRows: number
  displayGridItems: AppGridItem[]
  isCovered: boolean
  timeframe: Timeframe
  getTimeframeLabel: (value: Timeframe) => string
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
  getExchangeLabel: (value: Exchange) => string
  getExchangeLogo: (value: Exchange) => string
  getChangeClass: (value: number) => string
  getItemWatchGroup: (item: AppGridItem) => WatchlistGroup | null
}

const props = defineProps<Props>()

const isMobile = useIsMobile()

const emit = defineEmits<{
  toggleExpand: [item: AppGridItem, timeframe: Timeframe]
  setWatchGroup: [item: AppGridItem, group: WatchlistGroup | null]
  toggleImpulses: []
  toggleTwaps: []
  toggleTape: []
  'update:minImpulseVolumeUsd': [value: number]
}>()
</script>

<template>
  <div
    v-if="props.isSymbolsLoading"
    class="app-page__state"
  >
    Загрузка...
  </div>
  <div
    v-else-if="props.isEmpty"
    class="app-page__state"
  >
    Нет доступных монет
  </div>
  <div
    v-else
    class="app-page__grid"
    :class="{ 'app-page__grid_covered': props.isCovered }"
    :style="{
      gridTemplateColumns: `repeat(${props.gridColumns}, 1fr)`,
      gridTemplateRows: `repeat(${props.gridRows}, 1fr)`,
    }"
  >
    <AppSymbolCard
      v-for="item in props.displayGridItems"
      :key="`${item.exchange}:${item.symbol}`"
      :item="item"
      :exchange="item.exchange"
      :is-expanded="false"
      :timeframe="props.timeframe"
      :fullscreen-timeframe="props.timeframe"
      :show-timeframe-selector="!isMobile"
      :get-timeframe-label="props.getTimeframeLabel"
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
      :densities-base-asset="null"
      :get-exchange-label="props.getExchangeLabel"
      :get-exchange-logo="props.getExchangeLogo"
      :get-change-class="props.getChangeClass"
      :watch-group="props.getItemWatchGroup(item)"
      @toggle-expand="(cardItem, tf) => emit('toggleExpand', cardItem, tf)"
      @set-watch-group="emit('setWatchGroup', item, $event)"
      @toggle-impulses="emit('toggleImpulses')"
      @toggle-twaps="emit('toggleTwaps')"
      @toggle-tape="emit('toggleTape')"
      @update:min-impulse-volume-usd="emit('update:minImpulseVolumeUsd', $event)"
    />
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__grid {
    display: grid;
    flex: 1 1 0;
    min-height: 0;
    min-width: 0;
    gap: 3px;
    padding: 3px;
    background: transparent;
  }

  & .app-page__grid_covered > .app-page__cell {
    content-visibility: hidden;
  }
}
</style>
