<script setup lang="ts">
import { EXCHANGE_LABELS as marketLabels } from '@/shared/lib/exchange'
import { EXCHANGE_LOGOS as marketLogos } from '@/shared/lib/exchange'
import { computed } from 'vue'
import type { Exchange } from '@/shared/api'
import { EXCHANGE_FILTER_MAP } from '@/shared/lib/exchange'
import { useFundingList, type FundingEntry } from '@/shared/composables'
import { useCoinActionMenu } from '../model/useCoinActionMenu'
import type { WidgetInstance } from '../model/useWorkspaces'
import type { DensityOpenPayload } from '../model/density/workspaceContext'
import AppCoinActionMenu from './AppCoinActionMenu.vue'
import AppFundingCountdown from './AppFundingCountdown.vue'

defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  'open-chart': [payload: DensityOpenPayload]
  'open-tigertrade': [payload: DensityOpenPayload]
  'open-vataga': [payload: DensityOpenPayload]
}>()

const { entries } = useFundingList()
const { menu, openMenu, closeMenu } = useCoinActionMenu()

const EXCHANGE_LOGO: Record<Exchange, string> = marketLogos

const EXCHANGE_LABEL: Record<Exchange, string> = marketLabels

const sortedEntries = computed<FundingEntry[]>(() =>
  [...entries.value].sort((a, b) => {
    const diff = Math.abs(b.rate) - Math.abs(a.rate)
    if (diff !== 0) return diff
    return a.baseAsset.localeCompare(b.baseAsset)
  }),
)

const entryKey = (entry: FundingEntry): string => `${entry.exchange}:${entry.symbol}`

const formatRate = (rate: number): string => {
  const pct = rate * 100
  const sign = pct > 0 ? '+' : ''
  return `${sign}${pct.toFixed(4)}%`
}

const onRowClick = (event: MouseEvent, entry: FundingEntry): void => {
  const filter = EXCHANGE_FILTER_MAP[entry.exchange]
  openMenu(event, {
    baseAsset: entry.baseAsset,
    sourceExchange: filter.exchange,
    sourceMarketType: filter.market_type,
    sourceSymbol: entry.symbol,
  })
}
</script>

<template>
  <div class="ws-funding-view">
    <div class="ws-funding-view__head">
      <span class="ws-funding-view__col-coin">Монета</span>
      <span class="ws-funding-view__col-rate">Ставка</span>
      <span class="ws-funding-view__col-time">Выплата</span>
    </div>

    <div class="ws-funding-view__body custom-scrollbar">
      <div
        v-if="sortedEntries.length === 0"
        class="ws-funding-view__empty"
      >Нет данных</div>
      <div
        v-for="entry in sortedEntries"
        :key="entryKey(entry)"
        class="ws-funding-view__row"
        @click.stop="onRowClick($event, entry)"
      >
        <span class="ws-funding-view__coin">
          <img
            :src="EXCHANGE_LOGO[entry.exchange]"
            :alt="EXCHANGE_LABEL[entry.exchange]"
            class="ws-funding-view__logo"
          >
          <span class="ws-funding-view__coin-name">{{ entry.baseAsset }}</span>
        </span>
        <span
          class="ws-funding-view__rate"
          :class="entry.rate >= 0 ? 'ws-funding-view__rate_pos' : 'ws-funding-view__rate_neg'"
        >{{ formatRate(entry.rate) }}</span>
        <span class="ws-funding-view__time">
          <AppFundingCountdown :next-funding-time="entry.nextFundingTime" />
        </span>
      </div>
    </div>

    <AppCoinActionMenu
      v-if="menu"
      :x="menu.x"
      :y="menu.y"
      :payload="menu.payload"
      @open-chart="emit('open-chart', $event)"
      @open-tigertrade="emit('open-tigertrade', $event)"
      @open-vataga="emit('open-vataga', $event)"
      @close="closeMenu"
    />
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-funding-view {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  & .ws-funding-view__head {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: 10px;
    align-items: center;
    flex-shrink: 0;
    padding: 6px 10px;
    border-bottom: 1px solid var(--grid-separator-color);
    font-size: 10px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.03em;
    color: var(--app-muted);
  }

  & .ws-funding-view__col-rate,
  & .ws-funding-view__col-time {
    text-align: right;
  }

  & .ws-funding-view__col-time {
    min-width: 64px;
  }

  & .ws-funding-view__body {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 2px 0;
  }

  & .ws-funding-view__empty {
    padding: 24px;
    text-align: center;
    color: var(--app-muted);
    font-size: 12px;
  }

  & .ws-funding-view__row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: 10px;
    align-items: center;
    padding: 6px 10px;
    border-bottom: 1px solid color-mix(in srgb, var(--grid-separator-color), transparent 60%);
    font-size: 12px;
    cursor: pointer;

    &:hover {
      background: color-mix(in srgb, var(--app-text), transparent 94%);
    }

    &:focus-visible {
      outline: none;
      background: color-mix(in srgb, var(--app-text), transparent 90%);
    }
  }

  & .ws-funding-view__coin {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
  }

  & .ws-funding-view__logo {
    width: 16px;
    height: 16px;
    object-fit: contain;
    display: block;
    flex-shrink: 0;
  }

  & .ws-funding-view__coin-name {
    font-weight: 600;
    color: var(--app-text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  & .ws-funding-view__rate {
    text-align: right;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }

  & .ws-funding-view__rate_pos {
    color: var(--app-positive, #10b981);
  }

  & .ws-funding-view__rate_neg {
    color: var(--app-negative, #ef4444);
  }

  & .ws-funding-view__time {
    text-align: right;
    min-width: 64px;
    color: var(--app-muted);
    font-variant-numeric: tabular-nums;
  }
}
</style>
