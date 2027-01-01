<script setup lang="ts">
import { computed } from 'vue'
import type { Exchange } from '@/shared/api'
import { EXCHANGE_LOGOS, EXCHANGE_VENUE_LABELS, isSpotExchange } from '@/shared/lib/exchange'
import { WATCHLIST_GROUP_COLORS, type WatchlistGroup } from '@/shared/composables/useWatchlist'
import type { SymbolSearchMarket } from '../model/useSymbolSearch'

const props = defineProps<{
  markets: SymbolSearchMarket[]
  activeIndex: number
  focused: boolean
  currentExchange: Exchange
  watchGroupOf: (market: SymbolSearchMarket) => WatchlistGroup | null
}>()

const emit = defineEmits<{
  'select': [index: number]
}>()

interface MarketRow {
  market: SymbolSearchMarket
  index: number
}

const groups = computed<Array<{ label: string; items: MarketRow[] }>>(() => {
  const futures: MarketRow[] = []
  const spot: MarketRow[] = []

  props.markets.forEach((market, index) => {
    const row = { market, index }
    if (isSpotExchange(market.exchange)) spot.push(row)
    else futures.push(row)
  })

  return [
    { label: 'Фьючерсы', items: futures },
    { label: 'Спот', items: spot },
  ].filter((group) => group.items.length > 0)
})

const venueLabel = (exchange: Exchange): string => EXCHANGE_VENUE_LABELS[exchange]
const venueLogo = (exchange: Exchange): string => EXCHANGE_LOGOS[exchange]

const watchColor = (market: SymbolSearchMarket): string | null => {
  const group = props.watchGroupOf(market)
  return group === null ? null : WATCHLIST_GROUP_COLORS[group]
}
</script>

<template>
  <div class="symbol-search-markets custom-scrollbar">
    <template
      v-for="group in groups"
      :key="group.label"
    >
      <div class="symbol-search-markets__label">{{ group.label }}</div>
      <button
        v-for="item in group.items"
        :key="`${item.market.exchange}:${item.market.symbol}`"
        type="button"
        class="symbol-search-markets__row"
        :class="{
          'symbol-search-markets__row_active': item.index === activeIndex && focused,
          'symbol-search-markets__row_current': item.market.exchange === currentExchange,
        }"
        :data-market-index="item.index"
        @click="emit('select', item.index)"
      >
        <img
          class="symbol-search-markets__logo"
          :src="venueLogo(item.market.exchange)"
          :alt="venueLabel(item.market.exchange)"
          draggable="false"
        >
        <span class="symbol-search-markets__venue">{{ venueLabel(item.market.exchange) }}</span>
        <span class="symbol-search-markets__symbol">{{ item.market.symbol }}</span>
        <span
          v-if="watchColor(item.market)"
          class="symbol-search-markets__dot"
          :style="{ background: watchColor(item.market) ?? 'transparent' }"
        />
      </button>
    </template>
  </div>
</template>

<style lang="scss" scoped>
.symbol-search-markets {
  overflow-y: auto;
  overflow-x: hidden;
  padding: 6px 0 10px;
  min-height: 0;
}

.symbol-search-markets__label {
  padding: 8px 14px 4px;
  font-size: 10px;
  letter-spacing: 0.12em;
  text-transform: uppercase;
  color: var(--app-muted);
}

.symbol-search-markets__row {
  width: 100%;
  display: grid;
  grid-template-columns: 16px 68px minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
  padding: 7px 14px;
  border: 0;
  border-left: 2px solid transparent;
  background: transparent;
  color: var(--app-text);
  font-family: inherit;
  text-align: left;
  cursor: pointer;

  &:hover {
    background: rgb(var(--app-overlay-rgb) / 3%);
  }

  &_current {
    border-left-color: rgb(245 158 11 / 35%);
  }

  &_active {
    background: rgb(245 158 11 / 9%);
    border-left-color: var(--app-accent);
  }
}

.symbol-search-markets__logo {
  width: 16px;
  height: 16px;
  object-fit: contain;
}

.symbol-search-markets__venue {
  font-size: 12px;
  color: var(--app-muted);
}

.symbol-search-markets__symbol {
  font-family: var(--app-font-mono);
  font-size: 12.5px;
  letter-spacing: 0.02em;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.symbol-search-markets__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
}
</style>
