<script setup lang="ts">
import { inject, ref } from 'vue'
import { UiTermEmptyState, UiTermIconButton } from '@/shared/ui/terminal'
import FloatingTooltip from '@/shared/ui/tooltip/ui/FloatingTooltip.vue'
import { useFloatingTooltip } from '@/shared/ui/tooltip/model/useFloatingTooltip'
import VatagaButton from '@/shared/ui/vataga-button/ui/VatagaButton.vue'
import TigerTradeButton from '@/shared/ui/tigertrade-button/ui/TigerTradeButton.vue'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { GlobalChartSettingsKey, TigerTradeLinkGroupKey, type GlobalChartSettings } from '../model/useGlobalChartSettings'
import {
  SCALPING_EXCHANGE_LABELS,
  SCALPING_EXCHANGE_LOGOS,
  type ScalpingEventAccent,
  type ScalpingEventRow,
} from '../model/scalping/mock'

const props = withDefaults(defineProps<{
  rows: ScalpingEventRow[]
  ignorable?: boolean
  terminals?: boolean
  emptyTitle?: string
}>(), {
  ignorable: false,
  terminals: false,
  emptyTitle: 'Ожидание событий…',
})

const emit = defineEmits<{
  ignore: [baseAsset: string]
  open: [row: ScalpingEventRow]
}>()

const globalChartSettings = inject<GlobalChartSettings | null>(GlobalChartSettingsKey, null)
const tigerTradeLinkGroup = inject(TigerTradeLinkGroupKey, ref(''))
const { findSymbolByBaseAsset } = useSymbolsData()
const { tooltip, showTooltip, hideTooltip } = useFloatingTooltip()

const showVataga = (): boolean =>
  props.terminals && globalChartSettings?.showVatagaButton.value === true

const showTigerTrade = (): boolean =>
  props.terminals && globalChartSettings?.showTigerTradeButton.value === true

const terminalSymbol = (row: ScalpingEventRow): string | null =>
  row.chartExchange ? findSymbolByBaseAsset(row.chartExchange, row.symbol) : null

const mergedLogos = (row: ScalpingEventRow): string[] => {
  const merged = row.mergedExchanges
  if (!merged || merged.length < 2) return []
  return merged.filter((exchange) => exchange !== row.exchange)
}

const accentClass = (accent: ScalpingEventAccent): string =>
  accent === 'up'
    ? 'scalping-feed__value_up'
    : accent === 'down'
      ? 'scalping-feed__value_down'
      : 'scalping-feed__value_neutral'
</script>

<template>
  <div
    class="scalping-feed"
    :class="{
      'scalping-feed_ignorable': ignorable,
      'scalping-feed_terminals': showVataga() || showTigerTrade(),
    }"
  >
    <UiTermEmptyState
      v-if="rows.length === 0"
      :title="emptyTitle"
      variant="inline"
    />
    <div
      v-for="row in rows"
      :key="row.id"
      class="scalping-feed__row"
      role="button"
      tabindex="0"
      :aria-label="`Открыть график ${row.symbol}`"
      @click="emit('open', row)"
      @keydown.enter.prevent="emit('open', row)"
      @keydown.space.prevent="emit('open', row)"
    >
      <span class="scalping-feed__time">{{ row.time }}</span>
      <span class="scalping-feed__exchanges">
        <img
          :src="SCALPING_EXCHANGE_LOGOS[row.exchange]"
          :alt="SCALPING_EXCHANGE_LABELS[row.exchange]"
          :title="`${SCALPING_EXCHANGE_LABELS[row.exchange]} · ${row.market}`"
          class="scalping-feed__logo"
        >
        <img
          v-for="exchange in mergedLogos(row)"
          :key="exchange"
          :src="SCALPING_EXCHANGE_LOGOS[exchange]"
          :alt="SCALPING_EXCHANGE_LABELS[exchange]"
          :title="SCALPING_EXCHANGE_LABELS[exchange]"
          class="scalping-feed__merged-logo"
        >
        <span class="scalping-feed__market">{{ row.market }}</span>
      </span>
      <span class="scalping-feed__base">{{ row.symbol }}</span>
      <span
        class="scalping-feed__percent"
        :class="accentClass(row.accent)"
      >{{ row.value }}</span>
      <span class="scalping-feed__descriptor">
        <span
          v-if="row.hint"
          class="scalping-feed__hint"
          :aria-label="row.hint"
          @mouseenter="showTooltip($event, row.hint)"
          @mouseleave="hideTooltip"
        >?</span>
        <template v-else>{{ row.descriptor }}</template>
      </span>
      <span class="scalping-feed__type">{{ row.type }}</span>
      <span
        v-if="showVataga() || showTigerTrade()"
        class="scalping-feed__terminals"
      >
        <template v-if="row.chartExchange && terminalSymbol(row)">
          <VatagaButton
            v-if="showVataga()"
            :exchange="row.chartExchange"
            :symbol="terminalSymbol(row) ?? ''"
            tooltip-placement="bottom-end"
          />
          <TigerTradeButton
            v-if="showTigerTrade()"
            :exchange="row.chartExchange"
            :symbol="terminalSymbol(row) ?? ''"
            :link-group="tigerTradeLinkGroup"
            tooltip-placement="bottom-end"
          />
        </template>
      </span>
      <UiTermIconButton
        v-if="ignorable"
        class="scalping-feed__ignore"
        :label="`Игнорировать ${row.symbol}`"
        tooltip="Игнорировать монету"
        tooltip-placement="bottom-end"
        :size="16"
        :icon-size="10"
        @click.stop="emit('ignore', row.symbol)"
      >
        <svg
          viewBox="0 0 24 24"
          fill="none"
          aria-hidden="true"
        >
          <path
            d="M18.364 18.364A9 9 0 005.636 5.636m12.728 12.728A9 9 0 015.636 5.636m12.728 12.728L5.636 5.636"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </UiTermIconButton>
    </div>
    <FloatingTooltip
      v-if="tooltip"
      :text="tooltip.text"
      :x="tooltip.x"
      :y="tooltip.y"
    />
  </div>
</template>
