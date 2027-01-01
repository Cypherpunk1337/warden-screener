<script setup lang="ts">
import { supportsSeconds, supportsTwoHours } from '@/shared/lib/exchange'

import { EXCHANGE_LABELS, EXCHANGE_LOGOS, isSpotExchange } from '@/shared/lib/exchange'
import { exchangeOptions, SECOND_TIMEFRAMES } from '../model/state'
import { UiTermCoinSelect, UiTermMenuItem, UiTermPopover } from '@/shared/ui/terminal'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { Exchange } from '@/shared/api'
import binanceExchangeLogo from '@/shared/assets/exchanges/binance-icon.svg'
import { BIG_TRADE_MIN_NOTIONAL_USD, useBigTradeNotificationSettings } from '@/shared/composables/useBigTradeNotificationSettings'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { useSymbolBlacklist, useWatchlist } from '@/shared/composables'
import { WATCHLIST_GROUP_COLORS, type WatchlistGroup } from '@/shared/composables/useWatchlist'
import WatchGroupPicker from '@/shared/ui/watch-group-picker/ui/WatchGroupPicker.vue'
import FloatingTooltip from '@/shared/ui/tooltip/ui/FloatingTooltip.vue'
import { useFloatingTooltip } from '@/shared/ui/tooltip/model/useFloatingTooltip'
import type { WidgetInstance } from '../model/useWorkspaces'
import { inject, toRef } from 'vue'
import { useEffectiveChartSettings, type ChartSettingField } from '../model/useEffectiveChartSettings'
import { OpenAppSettingsKey } from '../model/useGlobalChartSettings'
import { useRealtimeMetrics } from '@/shared/composables/useRealtimeMetrics'
import { toMarketKey } from '@/shared/lib/exchange'
import type { MetricsStreamItem } from '@/shared/ws/types'
import {
  formatCorrelation,
  formatNatr,
  formatRange5m,
  formatSignedPercent,
  formatTradesCount,
  formatVolumeShort,
} from '../model/format'
import { useWorkspaceChartIdentity } from '../model/workspace/useWorkspaceChartIdentity'

type Timeframe = '1s' | '5s' | '15s' | '1m' | '5m' | '15m' | '1h' | '2h' | '4h' | '1d'


interface ExchangeOption {
  value: Exchange
  label: string
  logo: string
}

const EXCHANGES: ExchangeOption[] = exchangeOptions.map((value) => ({ value, label: EXCHANGE_LABELS[value], logo: EXCHANGE_LOGOS[value] }))

const TIMEFRAMES: Timeframe[] = ['1s', '5s', '15s', '1m', '5m', '15m', '1h', '2h', '4h', '1d']

const { settings: bigTradeSettings } = useBigTradeNotificationSettings()

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  remove: []
  'update:config': [patch: Record<string, unknown>]
  'start-link': []
  duplicate: []
}>()

const isLinked = computed<boolean>(() => props.widget.linkedTo !== null)

const exchange = computed<Exchange>(() => {
  const e = props.widget.config?.exchange
  return (typeof e === 'string' && e.length > 0 ? e : 'binance_futures') as Exchange
})

const timeframe = computed<Timeframe>(() => {
  const t = props.widget.config?.timeframe
  if (!supportsSeconds(exchange.value) && (t === '1s' || t === '5s' || t === '15s')) return '1m'
  if (!supportsTwoHours(exchange.value) && t === '2h') return '1h'
  return (typeof t === 'string' && (TIMEFRAMES as string[]).includes(t) ? t : '1m') as Timeframe
})

const availableTimeframes = computed(() => TIMEFRAMES.filter((tf) => {
  if (SECOND_TIMEFRAMES.has(tf)) return supportsSeconds(exchange.value)
  if (tf === '2h') return supportsTwoHours(exchange.value)
  return true
}))

const { searchIndex, findSymbolByBaseAsset } = useSymbolsData()

const availableExchanges = computed<ExchangeOption[]>(() => {
  if (searchIndex.value.length === 0) return EXCHANGES
  const filtered = EXCHANGES.filter((ex) =>
    findSymbolByBaseAsset(ex.value, baseAsset.value) !== null,
  )
  if (filtered.length === 0) return EXCHANGES
  if (!filtered.some((ex) => ex.value === exchange.value)) {
    const current = EXCHANGES.find((ex) => ex.value === exchange.value)
    if (current) return [current, ...filtered]
  }
  return filtered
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

const { tooltip, showTooltip, hideTooltip } = useFloatingTooltip()

type DropdownType = 'timeframe' | 'exchange' | null
const dropdown = ref<DropdownType>(null)
const dropdownRect = ref<{ top: number; left: number; width: number } | null>(null)

const tfBtnRef = ref<HTMLButtonElement | null>(null)
const exchangeBtnRef = ref<HTMLButtonElement | null>(null)
const coinSelectRef = ref<{ close: () => void } | null>(null)

const openDropdown = (type: Exclude<DropdownType, null>): void => {
  const btn = type === 'timeframe' ? tfBtnRef.value : exchangeBtnRef.value
  if (!btn) return
  hideTooltip()
  const rect = btn.getBoundingClientRect()
  dropdownRect.value = { top: rect.bottom + 4, left: rect.left, width: rect.width }
  dropdown.value = type
}

const closeDropdown = (): void => {
  dropdown.value = null
  dropdownRect.value = null
}

const isSettingsOpen = ref(false)

const openSettings = (): void => {
  isSettingsOpen.value = true
}

const closeSettings = (): void => {
  isSettingsOpen.value = false
}

const effective = useEffectiveChartSettings(
  toRef(props, 'widget'),
  (patch) => emit('update:config', patch),
)


const { symbol } = useWorkspaceChartIdentity(toRef(props, 'widget'))

const { watchGroup, setWatchGroup } = useWatchlist()

const watchMarketKey = computed(() => toMarketKey(exchange.value, symbol.value))
const activeWatchGroup = computed<WatchlistGroup | null>(() => watchGroup(watchMarketKey.value))
const watchBtnStyle = computed<{ color: string } | undefined>(() =>
  activeWatchGroup.value ? { color: WATCHLIST_GROUP_COLORS[activeWatchGroup.value] } : undefined)

const watchPicker = ref<{ x: number; y: number } | null>(null)

const onWatchBtnClick = (event: MouseEvent): void => {
  if (watchPicker.value) {
    watchPicker.value = null
    return
  }
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  watchPicker.value = { x: rect.left, y: rect.bottom + 4 }
}

const onWatchPickerSelect = (group: WatchlistGroup | null): void => {
  setWatchGroup(watchMarketKey.value, group)
  watchPicker.value = null
}

const openAppSettings = inject(OpenAppSettingsKey, null)

const openChartSettings = (): void => {
  openAppSettings?.('chart')
}

const exchangeForMetrics = computed<Exchange>(() => exchange.value)
const metricsBaseAssets = computed<string[]>(() => (baseAsset.value ? [baseAsset.value] : []))
const { metricsByKey } = useRealtimeMetrics(exchangeForMetrics, { baseAssets: metricsBaseAssets })

const metric = computed<MetricsStreamItem | null>(() =>
  metricsByKey.value[toMarketKey(exchange.value, symbol.value)] ?? null)

const changeClass = computed<string>(() => {
  const value = metric.value?.change_24h_percent
  if (typeof value !== 'number' || !Number.isFinite(value) || value === 0) return 'app-page__change_neutral'
  return value > 0 ? 'app-page__change_positive' : 'app-page__change_negative'
})

interface SettingRow {
  field: ChartSettingField
  label: string
}

const SETTING_GROUPS: Array<{ title: string; rows: SettingRow[] }> = [
  {
    title: 'Шапка графика',
    rows: [
      { field: 'showChange24h', label: 'Изменение 24ч' },
      { field: 'showNatr', label: 'NATR, 1м/15' },
      { field: 'showNatr1m30', label: 'NATR, 1м/30' },
      { field: 'showNatr5m14', label: 'NATR, 5м/14' },
      { field: 'showRange5m', label: 'Диапазон 5м' },
      { field: 'showCorrelation', label: 'Корреляция' },
      { field: 'showTradesCount', label: 'Кол-во сделок 24ч' },
      { field: 'showVolume24h', label: 'Объём 24ч ($)' },
    ],
  },
  {
    title: 'Область графика',
    rows: [
      { field: 'showImpulses', label: 'Участники' },
      { field: 'showDensities', label: 'Плотности' },
      { field: 'showTwap', label: 'TWAP' },
      { field: 'showMarketLevels', label: 'Уровни' },
      { field: 'showTrendLines', label: 'Трендовые уровни' },
      { field: 'showFunding', label: 'Фандинг' },
      { field: 'showDrawings', label: 'Инструменты разметки' },
      { field: 'showVatagaButton', label: 'Кнопка Vataga' },
      { field: 'showTigerTradeButton', label: 'Кнопка TigerTrade' },
    ],
  },
  {
    title: 'Нижняя часть графика',
    rows: [
      { field: 'showCandleVolume', label: 'Объём свечей' },
    ],
  },
]

const toggleSetting = (field: ChartSettingField, value: boolean): void => {
  effective.setOverride(field, value)
}

const revertSetting = (field: ChartSettingField): void => {
  effective.setOverride(field, null)
}

const onSelectExchange = (value: Exchange): void => {
  emit('update:config', { exchange: value })
  closeDropdown()
}


const onSelectTimeframe = (value: Timeframe): void => {
  emit('update:config', { timeframe: value })
  closeDropdown()
}


const { blacklistSet } = useSymbolBlacklist()

interface FilteredGroup {
  baseAsset: string
  matchIndex: number
  markets: Array<{ symbol: string; exchange: Exchange }>
}

const searchBaseAssets = (value: string): string[] =>
  groupsFor(value).map((group) => group.baseAsset)

const marketsOf = (baseAsset: string): FilteredGroup['markets'] =>
  groupsFor(baseAsset).find((group) => group.baseAsset === baseAsset)?.markets ?? []

const groupsFor = (rawQuery: string): FilteredGroup[] => {
  const q = rawQuery.trim().toUpperCase()
  if (q.length === 0) return []
  const blSet = blacklistSet.value
  const results: FilteredGroup[] = []
  for (const group of searchIndex.value) {
    const matchIndex = group.baseAsset.indexOf(q)
    if (matchIndex < 0) continue
    const sortedMarkets = [...group.markets]
      .filter((m) => !blSet.has(m.symbol.toUpperCase()))
      .sort((l, r) => {
        if (l.exchange === exchange.value && r.exchange !== exchange.value) return -1
        if (l.exchange !== exchange.value && r.exchange === exchange.value) return 1
        return 0
      })
    if (sortedMarkets.length === 0) continue
    results.push({ baseAsset: group.baseAsset, matchIndex, markets: sortedMarkets })
  }
  results.sort((l, r) => {
    if (l.matchIndex !== r.matchIndex) return l.matchIndex - r.matchIndex
    return l.baseAsset.localeCompare(r.baseAsset)
  })
  return results.slice(0, 50)
}


const exchangeLabel = (value: Exchange): string => {
  const found = EXCHANGES.find((e) => e.value === value)
  return found?.label ?? value
}

const exchangeLogoFor = (value: Exchange): string => {
  const found = EXCHANGES.find((e) => e.value === value)
  return found?.logo ?? binanceExchangeLogo
}


const onSelectSymbolMarket = (newBaseAsset: string, newExchange: Exchange): void => {
  const patch: Record<string, unknown> = { baseAsset: newBaseAsset }
  if (newExchange !== exchange.value) patch.exchange = newExchange
  emit('update:config', patch)
  coinSelectRef.value?.close()
}

const onDocKeydown = (event: KeyboardEvent): void => {
  if (event.key === 'Escape') {
    if (dropdown.value) closeDropdown()
    else if (isSettingsOpen.value) closeSettings()
  }
}

const onWindowScroll = (): void => {
  if (dropdown.value) closeDropdown()
}

watch(dropdown, (v) => {
  if (v) {
    window.addEventListener('scroll', onWindowScroll, true)
  } else {
    window.removeEventListener('scroll', onWindowScroll, true)
  }
})

onMounted(() => {
  document.addEventListener('keydown', onDocKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onDocKeydown)
  window.removeEventListener('scroll', onWindowScroll, true)
})
</script>

<template>
  <div class="ws-chart-header">
    <button
      ref="exchangeBtnRef"
      type="button"
      class="ws-chart-header__exchange"
      :class="{ 'ws-chart-header__exchange_open': dropdown === 'exchange' }"
      :aria-label="`Выбрать биржу. Сейчас ${exchangeLabel(exchange)}`"
      @mousedown.stop
      @mouseenter="showTooltip($event, `Биржа: ${exchangeLabel(exchange)}`)"
      @mouseleave="hideTooltip"
      @click="openDropdown('exchange')"
    >
      <img
        :src="exchangeLogoFor(exchange)"
        :alt="exchangeLabel(exchange)"
        class="ws-chart-header__exchange-logo"
      >
      <span class="ws-chart-header__exchange-type">{{ isSpotExchange(exchange) ? 'Spot' : 'Futures' }}</span>
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M6 9l6 6l6-6" />
      </svg>
    </button>
    <UiTermCoinSelect
      ref="coinSelectRef"
      :model-value="baseAsset"
      :search="searchBaseAssets"
      menu-width="260px"
    >
      <template #trigger="{ open }">
        <button
          type="button"
          class="ws-chart-header__symbol"
          aria-label="Сменить символ"
          @mouseenter="showTooltip($event, 'Сменить символ')"
          @mouseleave="hideTooltip"
          @click="open"
        >{{ baseAsset }}</button>
      </template>
      <template #option="{ baseAsset: option }">
        <div class="ws-chart-header__symbol-row">
          <span class="ws-chart-header__symbol-name">{{ option }}</span>
          <div class="ws-chart-header__symbol-markets">
            <button
              v-for="market in marketsOf(option)"
              :key="`${option}:${market.exchange}`"
              type="button"
              class="ws-chart-header__symbol-market"
              :aria-label="`${option} on ${exchangeLabel(market.exchange)}`"
              @click="onSelectSymbolMarket(option, market.exchange)"
            >
              <img
                :src="exchangeLogoFor(market.exchange)"
                :alt="exchangeLabel(market.exchange)"
                class="ws-chart-header__symbol-market-logo"
              >
            </button>
          </div>
        </div>
      </template>
    </UiTermCoinSelect>
    <div class="ws-chart-header__metrics app-page__cell-metrics">
      <span
        v-if="effective.showChange24h.value && metric"
        class="app-page__change"
        :class="changeClass"
        @mouseenter="showTooltip($event, 'Изменение цены за 24 часа')"
        @mouseleave="hideTooltip"
      >{{ formatSignedPercent(metric.change_24h_percent) }}</span>
      <template v-if="metric">
        <span
          v-if="effective.showNatr.value"
          class="app-page__metric app-page__metric_natr"
          @mouseenter="showTooltip($event, 'NATR(15): средний True Range за 15 последних 1-минутных свечей, в % от текущей цены')"
          @mouseleave="hideTooltip"
        >
          <span class="app-page__metric-value">{{ formatNatr(metric.natr) }}</span>
        </span>
        <span
          v-if="effective.showNatr1m30.value"
          class="app-page__metric app-page__metric_natr1m30"
          @mouseenter="showTooltip($event, 'NATR 1м/30: средний True Range за 30 последних 1-минутных свечей, в % от текущей цены')"
          @mouseleave="hideTooltip"
        >
          <span class="app-page__metric-value">{{ formatNatr(metric.natr_1m_30) }}</span>
        </span>
        <span
          v-if="effective.showNatr5m14.value"
          class="app-page__metric app-page__metric_natr5m14"
          @mouseenter="showTooltip($event, 'NATR 5м/14: средний True Range за 14 последних 5-минутных свечей, в % от текущей цены')"
          @mouseleave="hideTooltip"
        >
          <span class="app-page__metric-value">{{ formatNatr(metric.natr_5m_14) }}</span>
        </span>
        <span
          v-if="effective.showRange5m.value"
          class="app-page__metric app-page__metric_range"
          @mouseenter="showTooltip($event, 'Range 5m — ценовой диапазон за 5 минут')"
          @mouseleave="hideTooltip"
        >
          <span class="app-page__metric-value">{{ formatRange5m(metric.range_5m) }}</span>
        </span>
        <span
          v-if="effective.showCorrelation.value"
          class="app-page__metric app-page__metric_correlation"
          @mouseenter="showTooltip($event, 'Корреляция с BTC')"
          @mouseleave="hideTooltip"
        >
          <span class="app-page__metric-value">{{ formatCorrelation(metric.correlation) }}</span>
        </span>
        <span
          v-if="effective.showTradesCount.value"
          class="app-page__metric app-page__metric_trades"
          @mouseenter="showTooltip($event, 'Количество сделок за 24 часа')"
          @mouseleave="hideTooltip"
        >
          <span class="app-page__metric-value">{{ formatTradesCount(metric.trade_count_24h) }}</span>
        </span>
      </template>
      <span
        v-if="effective.showVolume24h.value && metric"
        class="app-page__metric app-page__metric_volume"
        @mouseenter="showTooltip($event, 'Суточный объём торгов в $')"
        @mouseleave="hideTooltip"
      >
        <span class="app-page__metric-value">{{ formatVolumeShort(metric.volume_usd) }}$</span>
      </span>
    </div>
    <button
      ref="tfBtnRef"
      type="button"
      class="ws-chart-header__tf"
      aria-label="Таймфрейм"
      @mousedown.stop
      @mouseenter="showTooltip($event, 'Таймфрейм')"
      @mouseleave="hideTooltip"
      @click="openDropdown('timeframe')"
    >
      <span>{{ timeframe }}</span>
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M6 9l6 6 6-6" />
      </svg>
    </button>
    <span class="ws-chart-header__spacer"></span>
    <button
      type="button"
      class="ws-chart-header__watch"
      :class="{ 'ws-chart-header__watch_active': activeWatchGroup !== null }"
      :style="watchBtnStyle"
      aria-label="Избранное"
      @mousedown.stop
      @mouseenter="showTooltip($event, activeWatchGroup ? 'Изменить группу' : 'В избранное')"
      @mouseleave="hideTooltip"
      @click.stop="onWatchBtnClick($event)"
    >
      <svg
        viewBox="0 0 24 24"
        aria-hidden="true"
      >
        <path
          v-if="activeWatchGroup"
          fill="currentColor"
          d="M11.48 3.499a.562.562 0 0 1 1.04 0l2.125 5.111a.563.563 0 0 0 .475.345l5.518.442c.499.04.701.663.321.988l-4.204 3.602a.563.563 0 0 0-.182.557l1.285 5.385a.562.562 0 0 1-.84.61l-4.725-2.885a.562.562 0 0 0-.586 0L6.982 20.54a.562.562 0 0 1-.84-.61l1.285-5.386a.562.562 0 0 0-.182-.557l-4.204-3.602a.562.562 0 0 1 .321-.988l5.518-.442a.563.563 0 0 0 .475-.345L11.48 3.5Z"
        />
        <path
          v-else
          fill="none"
          stroke="currentColor"
          stroke-width="1.5"
          stroke-linecap="round"
          stroke-linejoin="round"
          d="M11.48 3.499a.562.562 0 0 1 1.04 0l2.125 5.111a.563.563 0 0 0 .475.345l5.518.442c.499.04.701.663.321.988l-4.204 3.602a.563.563 0 0 0-.182.557l1.285 5.385a.562.562 0 0 1-.84.61l-4.725-2.885a.562.562 0 0 0-.586 0L6.982 20.54a.562.562 0 0 1-.84-.61l1.285-5.386a.562.562 0 0 0-.182-.557l-4.204-3.602a.562.562 0 0 1 .321-.988l5.518-.442a.563.563 0 0 0 .475-.345L11.48 3.5Z"
        />
      </svg>
    </button>
    <WatchGroupPicker
      v-if="watchPicker"
      :x="watchPicker.x"
      :y="watchPicker.y"
      :group="activeWatchGroup"
      @select="onWatchPickerSelect"
      @close="watchPicker = null"
    />
    <button
      type="button"
      class="ws-chart-header__link"
      :class="{ 'ws-chart-header__link_active': isLinked }"
      aria-label="Связать с виджетом"
      @mousedown.stop
      @mouseenter="showTooltip($event, isLinked ? 'Сменить связь' : 'Связать с виджетом')"
      @mouseleave="hideTooltip"
      @click="emit('start-link')"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M10 13a5 5 0 0 0 7.07 0l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
        <path d="M14 11a5 5 0 0 0-7.07 0l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
      </svg>
    </button>
    <button
      type="button"
      class="ws-chart-header__duplicate"
      aria-label="Дублировать виджет"
      @mousedown.stop
      @mouseenter="showTooltip($event, 'Дублировать виджет')"
      @mouseleave="hideTooltip"
      @click="emit('duplicate')"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
        <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
      </svg>
    </button>
    <button
      type="button"
      class="ws-chart-header__indicators"
      aria-label="Индикаторы виджета"
      @mousedown.stop
      @mouseenter="showTooltip($event, 'Индикаторы')"
      @mouseleave="hideTooltip"
      @click="openSettings"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 32 32"
        fill="currentColor"
        aria-hidden="true"
      >
        <polygon points="26 18 24 18 22 21.897 20 18 18 18 20.905 23 18 28 20 28 22 24.201 24 28 26 28 23.098 23 26 18" />
        <path d="M19,6V4H13.9133a1.9906,1.9906,0,0,0-1.9919,1.8188L11.2686,13H7v2h4.0867l-1,11H5v2h5.0867a1.9906,1.9906,0,0,0,1.9919-1.8188L13.0952,15H18V13H13.2769l.6364-7Z" />
      </svg>
    </button>
    <button
      type="button"
      class="ws-chart-header__settings"
      aria-label="Настройки графика"
      @mousedown.stop
      @mouseenter="showTooltip($event, 'Настройки графика')"
      @mouseleave="hideTooltip"
      @click="openChartSettings"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="currentColor"
        aria-hidden="true"
      >
        <path
          fill-rule="evenodd"
          clip-rule="evenodd"
          d="M11.078 2.25c-.917 0-1.699.663-1.85 1.567L9.05 4.889c-.02.12-.115.26-.297.348a7.493 7.493 0 0 0-.986.57c-.166.115-.334.126-.45.083L6.3 5.508a1.875 1.875 0 0 0-2.282.819l-.922 1.597a1.875 1.875 0 0 0 .432 2.385l.84.692c.095.078.17.229.154.43a7.598 7.598 0 0 0 0 1.139c.015.2-.059.352-.153.43l-.841.692a1.875 1.875 0 0 0-.432 2.385l.922 1.597a1.875 1.875 0 0 0 2.282.818l1.019-.382c.115-.043.283-.031.45.082.312.214.641.405.985.57.182.088.277.228.297.35l.178 1.071c.151.904.933 1.567 1.85 1.567h1.844c.916 0 1.699-.663 1.85-1.567l.178-1.072c.02-.12.114-.26.297-.349.344-.165.673-.356.985-.57.167-.114.335-.125.45-.082l1.02.382a1.875 1.875 0 0 0 2.28-.819l.923-1.597a1.875 1.875 0 0 0-.432-2.385l-.84-.692c-.095-.078-.17-.229-.154-.43a7.614 7.614 0 0 0 0-1.139c-.016-.2.059-.352.153-.43l.84-.692c.708-.582.891-1.59.433-2.385l-.922-1.597a1.875 1.875 0 0 0-2.282-.818l-1.02.382c-.114.043-.282.031-.449-.083a7.49 7.49 0 0 0-.985-.57c-.183-.087-.277-.227-.297-.348l-.179-1.072a1.875 1.875 0 0 0-1.85-1.567h-1.843ZM12 15.75a3.75 3.75 0 1 0 0-7.5 3.75 3.75 0 0 0 0 7.5Z"
        />
      </svg>
    </button>
    <button
      type="button"
      class="ws-chart-header__close"
      aria-label="Удалить виджет"
      @mousedown.stop
      @mouseenter="showTooltip($event, 'Удалить виджет')"
      @mouseleave="hideTooltip"
      @click="emit('remove')"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2.2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M6 18L18 6M6 6l12 12" />
      </svg>
    </button>

    <FloatingTooltip
      v-if="tooltip"
      :text="tooltip.text"
      :x="tooltip.x"
      :y="tooltip.y"
    />

    <UiTermPopover
      class="ws-chart-dropdown"
      :open="dropdown !== null && dropdownRect !== null"
      :top="dropdownRect?.top ?? 0"
      :left="dropdownRect?.left ?? 0"
      :min-width="`${dropdownRect?.width ?? 0}px`"
      :padded="false"
      @close="closeDropdown"
    >
      <template v-if="dropdown === 'exchange'">
        <UiTermMenuItem
          v-for="option in availableExchanges"
          :key="option.value"
          :active="option.value === exchange"
          :aria-label="option.label"
          @click="onSelectExchange(option.value)"
        >
          <img
            :src="option.logo"
            :alt="option.label"
            class="ws-chart-header__exchange-logo"
          >
          <span class="ws-chart-dropdown__option_exchange">{{ option.label }}</span>
        </UiTermMenuItem>
      </template>
      <template v-else>
        <UiTermMenuItem
          v-for="tf in availableTimeframes"
          :key="tf"
          class="ws-chart-dropdown__option_tf"
          :active="tf === timeframe"
          @click="onSelectTimeframe(tf)"
        >
          {{ tf }}
        </UiTermMenuItem>
      </template>
    </UiTermPopover>

    <Teleport to="body">
      <Transition name="modal">
        <div
          v-if="isSettingsOpen"
          class="ws-chart-settings-backdrop"
          @click.self="closeSettings"
        >
          <div class="ws-chart-settings">
            <header class="ws-chart-settings__head">
              <h3 class="ws-chart-settings__title">Настройки</h3>
              <button
                type="button"
                class="ws-chart-settings__close"
                aria-label="Закрыть"
                @click="closeSettings"
              >
                <svg
                  xmlns="http://www.w3.org/2000/svg"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2.2"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  aria-hidden="true"
                >
                  <path d="M6 18L18 6M6 6l12 12" />
                </svg>
              </button>
            </header>
            <div class="ws-chart-settings__body">
              <div class="ws-chart-settings__list">
                <template
                  v-for="group in SETTING_GROUPS"
                  :key="group.title"
                >
                  <div class="ws-chart-settings__group-title">{{ group.title }}</div>
                  <template
                    v-for="row in group.rows"
                    :key="row.field"
                  >
                    <label class="ws-chart-settings__row">
                      <input
                        type="checkbox"
                        class="ws-chart-settings__checkbox"
                        :checked="effective[row.field].value"
                        @change="toggleSetting(row.field, ($event.target as HTMLInputElement).checked)"
                      >
                      <span class="ws-chart-settings__label">{{ row.label }}</span>
                      <span
                        v-if="effective.isOverridden(row.field)"
                        class="ws-chart-settings__override"
                        title="Переопределено для этого виджета"
                      />
                      <button
                        v-if="effective.isOverridden(row.field)"
                        type="button"
                        class="ws-chart-settings__revert"
                        title="Сбросить к глобальной настройке"
                        @click.prevent="revertSetting(row.field)"
                      >
                        <svg
                          xmlns="http://www.w3.org/2000/svg"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          stroke-width="2"
                          stroke-linecap="round"
                          stroke-linejoin="round"
                          aria-hidden="true"
                        ><path d="M9 14L4 9l5-5" /><path d="M4 9h11a5 5 0 0 1 0 10h-4" /></svg>
                      </button>
                    </label>
                    <div
                      v-if="row.field === 'showImpulses' && effective.showImpulses.value"
                      class="ws-chart-settings__subfield"
                    >
                      <span class="ws-chart-settings__subfield-label">Мин. объём сделки, $</span>
                      <input
                        type="number"
                        :min="BIG_TRADE_MIN_NOTIONAL_USD"
                        step="1000"
                        class="ws-chart-settings__subfield-input"
                        :value="bigTradeSettings.chart_min_notional_usd"
                        @change="bigTradeSettings.chart_min_notional_usd = Math.max(BIG_TRADE_MIN_NOTIONAL_USD, Math.floor(Number(($event.target as HTMLInputElement).value) || 0))"
                      >
                    </div>
                    <div
                      v-if="row.field === 'showImpulses' && effective.showImpulses.value"
                      class="ws-chart-settings__subfield"
                    >
                      <span class="ws-chart-settings__subfield-label">Мин. движение, %</span>
                      <input
                        type="number"
                        min="0"
                        step="0.05"
                        class="ws-chart-settings__subfield-input"
                        :value="bigTradeSettings.chart_min_move_percent"
                        @change="bigTradeSettings.chart_min_move_percent = Math.max(0, Number(($event.target as HTMLInputElement).value) || 0)"
                      >
                    </div>
                  </template>
                </template>
              </div>
              <p class="ws-chart-settings__footer">
                По умолчанию настройки наследуются от глобальных. Чекбокс переопределяет значение для этого виджета.
              </p>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-chart-header {
    display: flex;
    align-items: center;
    flex-wrap: nowrap;
    gap: 6px;
    width: 100%;
    height: 100%;
    min-width: 0;
    overflow: hidden;
  }

  & .ws-chart-header__symbol,
  & .ws-chart-header__watch,
  & .ws-chart-header__indicators,
  & .ws-chart-header__link,
  & .ws-chart-header__duplicate,
  & .ws-chart-header__settings,
  & .ws-chart-header__close {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 4px 6px;
    border: none;
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    border-radius: 6px;
    font: inherit;
    font-size: 13px;
    line-height: 1;
    white-space: nowrap;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 0.06);
    }
  }

  & .ws-chart-header__exchange {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 22px;
    padding: 0 6px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface);
    color: var(--app-text);
    font: inherit;
    line-height: 1;
    flex-shrink: 0;
    cursor: pointer;
    transition: background-color 0.15s;

    &:hover {
      background: var(--app-surface-strong);
    }

    & > svg {
      width: 12px;
      height: 12px;
      color: var(--app-muted);
    }
  }

  & .ws-chart-header__exchange_open {
    border-color: var(--app-accent);
  }

  & .ws-chart-header__exchange-type {
    font-size: 11px;
    color: var(--app-muted);
    white-space: nowrap;
  }

  & .ws-chart-header__exchange-logo {
    width: 16px;
    height: 16px;
    display: block;
  }

  & .ws-chart-header__symbol {
    font-weight: 600;
  }

  & .ws-chart-header__metrics {
    min-width: 0;
    overflow: hidden;
  }

  & .ws-chart-header__timeframes {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    flex-shrink: 0;
    margin-left: 6px;
  }

  & .ws-chart-header__tf {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 22px;
    padding: 0 6px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface);
    color: var(--app-text);
    font: inherit;
    font-size: 12px;
    line-height: 1;
    cursor: pointer;
    transition: background-color 0.15s;

    &:hover {
      background: var(--app-surface-strong);
    }

    & > svg {
      width: 12px;
      height: 12px;
    }
  }

  & .ws-chart-header__tf-btn {
    height: 22px;
    min-width: 32px;
    padding: 0 6px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface);
    color: var(--app-text);
    font: inherit;
    font-size: 12px;
    line-height: 1;
    cursor: pointer;
    transition: background-color 0.15s;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  & .ws-chart-header__tf-btn_active {
    color: var(--app-accent);
    border-color: var(--app-accent);
    background: color-mix(in srgb, var(--app-accent), transparent 82%);
  }



  & .ws-chart-header__spacer {
    flex: 1;
  }

  & .ws-chart-header__watch,
  & .ws-chart-header__indicators,
  & .ws-chart-header__link,
  & .ws-chart-header__duplicate,
  & .ws-chart-header__settings,
  & .ws-chart-header__close {
    width: 24px;
    height: 24px;
    padding: 0;
    border: 1px solid var(--grid-separator-color);
    background: var(--app-surface);
    color: var(--app-text);
    justify-content: center;
    position: relative;
    flex-shrink: 0;
    transition: background-color 0.15s;

    & > svg {
      width: 14px;
      height: 14px;
      display: block;
      opacity: 0.55;
      transition: opacity 0.15s;
    }

    &:hover {
      background: var(--app-surface-strong);

      & > svg {
        opacity: 1;
      }
    }
  }

  & .ws-chart-header__watch_active > svg {
    opacity: 1;
  }

  & .ws-chart-header__link_active {
    color: var(--app-accent);
    border-color: var(--app-accent);

    & > svg {
      opacity: 1;
    }

    &:hover {
      color: var(--app-accent);
    }
  }
}







.ws-chart-settings-backdrop {
  position: fixed;
  inset: 0;
  z-index: 220;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: color-mix(in srgb, var(--app-backdrop-base), transparent 30%);
  backdrop-filter: blur(2px);
}

.ws-chart-settings {
  width: 100%;
  max-width: 360px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: 12px;
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.5);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.ws-chart-settings__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
  border-bottom: 1px solid var(--app-border);
}

.ws-chart-settings__title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text);
}

.ws-chart-settings__close {
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;

  & > svg {
    width: 14px;
    height: 14px;
  }

  &:hover {
    color: var(--app-text);
    background: rgb(var(--app-overlay-rgb) / 0.06);
  }
}

.ws-chart-settings__body {
  padding: 14px;
}

.ws-chart-settings__hint {
  margin: 0;
  font-size: 12px;
  color: var(--app-muted);
  line-height: 1.45;
}

.ws-chart-settings__list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.ws-chart-settings__group-title {
  margin-top: 10px;
  padding-bottom: 6px;
  border-bottom: 1px solid var(--grid-separator-color);
  color: var(--app-text);
  font-size: 12px;
  font-weight: 600;

  &:first-child {
    margin-top: 0;
  }
}

.ws-chart-settings__row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 6px;
  cursor: pointer;
  user-select: none;

  &:hover {
    background: rgb(var(--app-overlay-rgb) / 0.04);
  }
}

.ws-chart-settings__checkbox {
  width: 16px;
  height: 16px;
  margin: 0;
  flex-shrink: 0;
  accent-color: var(--app-accent);
  cursor: pointer;
}

.ws-chart-settings__label {
  flex: 1;
  font-size: 13px;
  color: var(--app-text);
}

.ws-chart-settings__override {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--app-accent);
  flex-shrink: 0;
}

.ws-chart-settings__revert {
  width: 22px;
  height: 22px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  border-radius: 4px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;

  & > svg {
    width: 14px;
    height: 14px;
  }

  &:hover {
    color: var(--app-text);
    background: rgb(var(--app-overlay-rgb) / 0.06);
  }
}

.ws-chart-settings__subfield {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 6px 10px 6px 36px;
}

.ws-chart-settings__subfield-label {
  font-size: 12px;
  color: var(--app-muted);
}

.ws-chart-settings__subfield-input {
  width: 120px;
  padding: 6px 8px;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: var(--app-surface-strong);
  color: var(--app-text);
  font: inherit;
  font-size: 13px;
  text-align: right;
  appearance: textfield;
  -moz-appearance: textfield;

  &::-webkit-outer-spin-button,
  &::-webkit-inner-spin-button {
    -webkit-appearance: none;
    margin: 0;
  }

  &:focus {
    outline: 1px solid var(--app-accent);
    border-color: var(--app-accent);
  }
}

.ws-chart-settings__footer {
  margin: 12px 2px 0;
  font-size: 11px;
  color: var(--app-muted);
  line-height: 1.45;
}

.ws-chart-header__symbol-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 5px 10px;
  min-width: 0;

  &:hover {
    background: var(--app-surface-strong);
  }
}

.ws-chart-header__symbol-name {
  color: var(--app-text);
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ws-chart-header__symbol-markets {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.ws-chart-header__symbol-market {
  display: inline-flex;
  padding: 2px;
  border: none;
  background: transparent;
  cursor: pointer;
}

.ws-chart-header__symbol-market-logo {
  width: 14px;
  height: 14px;
  object-fit: contain;
}

.ws-chart-dropdown__option_exchange {
  font-size: 12px;
  line-height: 1;
  white-space: nowrap;
}

.ui-term-popover .ws-chart-header__exchange-logo {
  width: 16px;
  height: 16px;
  display: block;
  object-fit: contain;
}

.ws-chart-dropdown__option_tf {
  justify-content: center;
  font-variant-numeric: tabular-nums;
}
</style>
