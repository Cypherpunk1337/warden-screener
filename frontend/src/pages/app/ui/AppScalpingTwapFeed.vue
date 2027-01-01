<script setup lang="ts">
import { inject, onBeforeUnmount, onMounted, ref } from 'vue'
import hyperliquidLogo from '@/shared/assets/exchanges/hyperliquid-icon.svg'
import { UiTermBadge, UiTermEmptyState, UiTermIconButton } from '@/shared/ui/terminal'
import VatagaButton from '@/shared/ui/vataga-button/ui/VatagaButton.vue'
import TigerTradeButton from '@/shared/ui/tigertrade-button/ui/TigerTradeButton.vue'
import { formatVolumeShort } from '../model/format'
import { GlobalChartSettingsKey, TigerTradeLinkGroupKey, type GlobalChartSettings } from '../model/useGlobalChartSettings'
import type { ScalpingTwapRow } from '../model/scalping/mock'

defineProps<{
  rows: ScalpingTwapRow[]
  isLive: boolean
}>()

const emit = defineEmits<{
  ignore: [baseAsset: string]
  open: [row: ScalpingTwapRow]
}>()

const globalChartSettings = inject<GlobalChartSettings | null>(GlobalChartSettingsKey, null)
const tigerTradeLinkGroup = inject(TigerTradeLinkGroupKey, ref(''))

const showVataga = (): boolean => globalChartSettings?.showVatagaButton.value === true

const showTigerTrade = (): boolean => globalChartSettings?.showTigerTradeButton.value === true

const nowMs = ref(Date.now())
let nowTimer: ReturnType<typeof setInterval> | null = null

onMounted(() => {
  nowTimer = setInterval(() => { nowMs.value = Date.now() }, 1000)
})

onBeforeUnmount(() => {
  if (nowTimer !== null) clearInterval(nowTimer)
})

const formatNotional = (value: number): string => `$${formatVolumeShort(value)}`

const formatDuration = (minutes: number): string => {
  if (minutes < 60) return `${minutes}м`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) {
    const rest = minutes % 60
    return rest === 0 ? `${hours}ч` : `${hours}ч ${rest}м`
  }
  const days = Math.floor(hours / 24)
  const restHours = hours % 24
  return restHours === 0 ? `${days}д` : `${days}д ${restHours}ч`
}

const formatRemaining = (row: ScalpingTwapRow): string => {
  const remainingMs = row.startedAt + row.minutes * 60_000 - nowMs.value
  if (remainingMs <= 0) return '0м'
  return formatDuration(Math.floor(remainingMs / 60_000))
}

const TWAP_SLICE_INTERVAL_SEC = 30

const formatPace = (row: ScalpingTwapRow): string => {
  if (row.minutes <= 0) return '—'
  const slices = (row.minutes * 60) / TWAP_SLICE_INTERVAL_SEC
  return `${formatNotional(row.notional / slices)}/${TWAP_SLICE_INTERVAL_SEC}сек`
}

const formatAvgPrice = (row: ScalpingTwapRow): string => {
  const price = row.avgPrice
  if (price === null || !Number.isFinite(price) || price <= 0) return '—'
  if (price >= 1000) return price.toFixed(2)
  if (price >= 1) return price.toFixed(4)
  return price.toPrecision(4)
}
</script>

<template>
  <div class="scalping-twap">
    <UiTermEmptyState
      v-if="rows.length === 0"
      :title="isLive ? 'Нет активных TWAP…' : 'Нет связи'"
      variant="inline"
    />
    <div
      v-for="row in rows"
      :key="row.id"
      class="scalping-twap__row"
      role="button"
      tabindex="0"
      :aria-label="`Открыть график ${row.symbol}`"
      @click="emit('open', row)"
      @keydown.enter.prevent="emit('open', row)"
      @keydown.space.prevent="emit('open', row)"
    >
      <div class="scalping-twap__top">
        <span
          class="scalping-twap__side"
          :class="row.side === 'buy' ? 'scalping-twap__side_buy' : 'scalping-twap__side_sell'"
        >{{ row.side === 'buy' ? 'BUY' : 'SELL' }}</span>
        <img
          :src="hyperliquidLogo"
          alt="Hyperliquid"
          title="Hyperliquid"
          class="scalping-feed__logo"
        >
        <span class="scalping-feed__base">{{ row.symbol }}</span>
        <span
          v-if="showVataga() || showTigerTrade()"
          class="scalping-feed__terminals scalping-twap__terminals"
        >
          <template v-if="row.chartExchange && row.chartSymbol">
            <VatagaButton
              v-if="showVataga()"
              :exchange="row.chartExchange"
              :symbol="row.chartSymbol"
              tooltip-placement="bottom-end"
            />
            <TigerTradeButton
              v-if="showTigerTrade()"
              :exchange="row.chartExchange"
              :symbol="row.chartSymbol"
              :link-group="tigerTradeLinkGroup"
              tooltip-placement="bottom-end"
            />
          </template>
        </span>
        <UiTermIconButton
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
      <div class="scalping-twap__bottom">
        <span class="scalping-twap__bar">
          <span
            class="scalping-twap__bar-fill"
            :class="row.side === 'buy' ? 'scalping-twap__bar-fill_buy' : 'scalping-twap__bar-fill_sell'"
            :style="{ width: `${row.progressPercent}%` }"
          ></span>
        </span>
        <span class="scalping-twap__progress">{{ Math.round(row.progressPercent) }}%</span>
      </div>
      <dl class="scalping-twap__stats">
        <dt>Исполнено</dt>
        <dd>{{ formatNotional(row.executedNotional) }} из {{ formatNotional(row.notional) }}</dd>
        <dt>Осталось</dt>
        <dd>{{ formatRemaining(row) }} из {{ formatDuration(row.minutes) }}</dd>
        <dt>Темп</dt>
        <dd>{{ formatPace(row) }}</dd>
        <dt>Ср. цена</dt>
        <dd>{{ formatAvgPrice(row) }}</dd>
      </dl>
      <div
        v-if="row.randomize || row.reduceOnly"
        class="scalping-twap__flags"
      >
        <UiTermBadge v-if="row.randomize">Рандомный</UiTermBadge>
        <UiTermBadge
          v-if="row.reduceOnly"
          tone="accent"
        >Закрытие позиции</UiTermBadge>
      </div>
    </div>
  </div>
</template>
