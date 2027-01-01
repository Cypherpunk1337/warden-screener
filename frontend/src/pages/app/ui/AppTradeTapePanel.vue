<script setup lang="ts">
import { computed, inject, onBeforeUnmount, onMounted, ref, toRef, watch } from 'vue'
import { tradeTapeSettings } from '../model/tradeTapeSettings'
import { ChartFeedbackKey } from '../model/useChartFeedback'
import {
  useTradeTape,
  type TradeTapeSideFilter,
  type TradeTapeSortKey,
} from '../model/useTradeTape'
import type { AggTradeRecord } from '../model/useBinanceAggTrade1s'
import { UiTermPopover, UiTermSegmented, type UiTermSegment } from '@/shared/ui/terminal'

interface Props {
  coin: string
  tickSize: string | null
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:settingsActive': [value: boolean]
}>()

const settingsOpen = defineModel<boolean>('settingsOpen', { default: false })

const volumeInUsd = toRef(tradeTapeSettings, 'volumeInUsd')

watch(volumeInUsd, (v) => emit('update:settingsActive', v), { immediate: true })


const feedback = inject(ChartFeedbackKey, null)

const rawTrades = computed<AggTradeRecord[]>(() => feedback?.rawTrades.value ?? [])

const {
  sortKey,
  sortDirection,
  filters,
  sortedTrades,
  displayIsReversed,
  hasActiveFilters,
  toggleSort,
  updateFilters,
  resetFilters,
} = useTradeTape({ rawTrades })

const ROW_HEIGHT = 22
const OVERSCAN = 12
const LOAD_MORE_THRESHOLD_PX = ROW_HEIGHT * 6

const viewportRef = ref<HTMLDivElement | null>(null)
const scrollTop = ref(0)
const viewportHeight = ref(0)
const openedFilter = ref<TapeFilterKey | null>(null)
const filterAnchorRect = ref<DOMRect | null>(null)

const totalHeight = computed(() => sortedTrades.value.length * ROW_HEIGHT)

const visibleRange = computed(() => {
  const total = sortedTrades.value.length
  if (total === 0) return { start: 0, end: 0 }
  const start = Math.max(0, Math.floor(scrollTop.value / ROW_HEIGHT) - OVERSCAN)
  const end = Math.min(
    total,
    Math.ceil((scrollTop.value + viewportHeight.value) / ROW_HEIGHT) + OVERSCAN,
  )
  return { start, end }
})

const visibleRows = computed<AggTradeRecord[]>(() => {
  const list = sortedTrades.value
  const total = list.length
  const { start, end } = visibleRange.value
  if (total === 0 || start >= end) return []
  const out: AggTradeRecord[] = new Array(end - start)
  if (displayIsReversed.value) {
    for (let i = start; i < end; i += 1) out[i - start] = list[total - 1 - i]
  } else {
    for (let i = start; i < end; i += 1) out[i - start] = list[i]
  }
  return out
})

const offsetY = computed(() => visibleRange.value.start * ROW_HEIGHT)

const onScroll = (): void => {
  const el = viewportRef.value
  if (!el) return
  scrollTop.value = el.scrollTop
  maybeLoadMore()
}

const updateViewportHeight = (): void => {
  const el = viewportRef.value
  if (!el) return
  viewportHeight.value = el.clientHeight
}

let resizeObserver: ResizeObserver | null = null

watch(viewportRef, (el) => {
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
  if (!el) return
  updateViewportHeight()
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => updateViewportHeight())
    resizeObserver.observe(el)
  }
})

onBeforeUnmount(() => {
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
})

const maybeLoadMore = (): void => {
  if (!feedback) return
  if (sortKey.value !== 'time' || sortDirection.value !== 'desc') return
  const el = viewportRef.value
  if (!el) return
  if (feedback.rawTradesIsLoadingHistory.value || !feedback.rawTradesCanLoadMore.value) return
  const fromBottom = el.scrollHeight - el.scrollTop - el.clientHeight
  if (fromBottom <= LOAD_MORE_THRESHOLD_PX) {
    void feedback.rawTradesLoadMore()
  }
}

let prevTradesLength = 0

watch(sortedTrades, (list) => {
  const newLen = list.length
  const delta = newLen - prevTradesLength
  prevTradesLength = newLen
  if (delta <= 0) return
  if (sortKey.value !== 'time' || sortDirection.value !== 'desc') return
  const el = viewportRef.value
  if (!el || el.scrollTop < ROW_HEIGHT) return
  el.scrollTop += delta * ROW_HEIGHT
  scrollTop.value = el.scrollTop
})

watch([sortKey, sortDirection, filters], () => {
  const el = viewportRef.value
  if (!el) return
  el.scrollTop = 0
  scrollTop.value = 0
})

const formatTimePart = (timeMs: number): string => {
  const d = new Date(timeMs)
  const pad = (n: number): string => n.toString().padStart(2, '0')
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

const formatMcsPart = (timeMs: number): string => {
  const ms = timeMs % 1000
  return ms.toString().padStart(3, '0') + '000'
}

const priceDecimals = computed<number>(() => {
  const tickSizeRaw = props.tickSize
  if (!tickSizeRaw) return 4
  const tick = Number(tickSizeRaw)
  if (!Number.isFinite(tick) || tick <= 0) return 4
  if (tick >= 1) return 0
  const text = tickSizeRaw.includes('.') ? tickSizeRaw : tick.toString()
  if (!text.includes('.')) return 4
  const [, fraction = ''] = text.split('.')
  const trimmed = fraction.replace(/0+$/, '')
  return trimmed.length || 1
})

const formatPriceValue = (priceStr: string, price: number): string => {
  const decimals = priceDecimals.value
  if (priceStr) {
    const dot = priceStr.indexOf('.')
    if (dot === -1) return decimals === 0 ? priceStr : `${priceStr}.${'0'.repeat(decimals)}`
    const intPart = priceStr.slice(0, dot)
    const fracPart = priceStr.slice(dot + 1)
    if (fracPart.length >= decimals) return decimals === 0 ? intPart : `${intPart}.${fracPart.slice(0, decimals)}`
    return `${intPart}.${fracPart}${'0'.repeat(decimals - fracPart.length)}`
  }
  return Number.isFinite(price) ? price.toFixed(decimals) : '—'
}

const formatQtyValue = (qty: number): string => {
  if (!Number.isFinite(qty)) return '0'
  if (qty >= 1_000_000) return `${(qty / 1_000_000).toFixed(2)}M`
  if (qty >= 1_000) return `${(qty / 1_000).toFixed(2)}K`
  if (qty >= 1) return qty.toFixed(2)
  return qty.toPrecision(4)
}

const formatUsdValue = (value: number): string => {
  if (!Number.isFinite(value)) return '0'
  if (value >= 1_000_000) return `$${(value / 1_000_000).toFixed(2)}M`
  if (value >= 1_000) return `$${(value / 1_000).toFixed(1)}K`
  return `$${value.toFixed(0)}`
}

const formatVolumeCell = (t: AggTradeRecord): string =>
  volumeInUsd.value ? formatUsdValue(t.price * t.qty) : formatQtyValue(t.qty)

const sortIndicator = (key: TradeTapeSortKey): string => {
  if (sortKey.value !== key) return ''
  return sortDirection.value === 'asc' ? '▲' : '▼'
}

const onSortClick = (key: TradeTapeSortKey): void => {
  toggleSort(key)
}

type TapeFilterKey = TradeTapeSortKey | 'ms'

const onFilterClick = (key: TapeFilterKey, event: MouseEvent): void => {
  event.stopPropagation()
  if (openedFilter.value === key) {
    openedFilter.value = null
    filterAnchorRect.value = null
    return
  }
  const target = event.currentTarget as HTMLElement
  filterAnchorRect.value = target.getBoundingClientRect()
  openedFilter.value = key
}

const closeFilter = (): void => {
  openedFilter.value = null
  filterAnchorRect.value = null
}

const onGlobalPointerDown = (event: PointerEvent): void => {
  if (!openedFilter.value) return
  const target = event.target as HTMLElement | null
  if (target && target.closest('.trade-tape__filter-popover')) return
  if (target && target.closest('.trade-tape__filter-btn')) return
  closeFilter()
}

onMounted(() => {
  document.addEventListener('pointerdown', onGlobalPointerDown)
  updateViewportHeight()
  prevTradesLength = sortedTrades.value.length
})

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onGlobalPointerDown)
})

const parseNumberInput = (value: string): number | null => {
  if (value.trim() === '') return null
  const n = Number(value.replace(',', '.'))
  return Number.isFinite(n) ? n : null
}

const onPriceMinInput = (e: Event): void => {
  updateFilters({ priceMin: parseNumberInput((e.target as HTMLInputElement).value) })
}
const onPriceMaxInput = (e: Event): void => {
  updateFilters({ priceMax: parseNumberInput((e.target as HTMLInputElement).value) })
}
const onQtyMinInput = (e: Event): void => {
  updateFilters({ qtyMin: parseNumberInput((e.target as HTMLInputElement).value) })
}
const onQtyMaxInput = (e: Event): void => {
  updateFilters({ qtyMax: parseNumberInput((e.target as HTMLInputElement).value) })
}
const SIDE_OPTIONS: readonly UiTermSegment[] = [
  { value: 'all', label: 'Все' },
  { value: 'buy', label: 'Buy' },
  { value: 'sell', label: 'Sell' },
]

const onSideChange = (side: TradeTapeSideFilter): void => {
  updateFilters({ side })
}

const sanitizeMsPattern = (value: string): string => {
  const out: string[] = []
  for (let i = 0; i < value.length && out.length < 3; i += 1) {
    const ch = value[i].toLowerCase()
    if (/[0-9]/.test(ch)) out.push(ch)
    else if (ch === 'x' || ch === '*' || ch === '?') out.push('x')
  }
  return out.join('')
}

const onMsPatternInput = (e: Event): void => {
  const raw = (e.target as HTMLInputElement).value
  const cleaned = sanitizeMsPattern(raw)
  ;(e.target as HTMLInputElement).value = cleaned
  updateFilters({ msPattern: cleaned === '' ? null : cleaned })
}

const setMsLeadingDigit = (digit: number): void => {
  updateFilters({ msPattern: `${digit}xx` })
}

const headerInfoText = computed(() => {
  const total = rawTrades.value.length
  const shown = sortedTrades.value.length
  if (total === shown) return `${total} сделок`
  return `${shown} / ${total}`
})

const popoverPos = computed<{ top: number; left: number }>(() => {
  const rect = filterAnchorRect.value
  if (!rect) return { top: 0, left: 0 }
  return { top: rect.bottom + 4, left: rect.left }
})

const isLoadingHistory = computed(() => feedback?.rawTradesIsLoadingHistory.value ?? false)
const canLoadMore = computed(() => feedback?.rawTradesCanLoadMore.value ?? false)
</script>

<template>
  <div class="trade-tape">
    <div
      v-if="settingsOpen"
      class="trade-tape__settings-form"
    >
      <label class="trade-tape__settings-toggle">
        <input
          v-model="volumeInUsd"
          type="checkbox"
        >
        <span>Отображать объём в $</span>
      </label>
    </div>
    <div class="trade-tape__meta">
      <span class="trade-tape__meta-coin">{{ props.coin }}</span>
      <span class="trade-tape__meta-info">{{ headerInfoText }}</span>
      <button
        v-if="hasActiveFilters"
        type="button"
        class="trade-tape__reset"
        @click="resetFilters"
      >
        Сбросить фильтры
      </button>
    </div>
    <div class="trade-tape__head">
      <button
        type="button"
        class="trade-tape__col trade-tape__col_time"
        @click="onSortClick('time')"
      >
        Время <span class="trade-tape__sort-ind">{{ sortIndicator('time') }}</span>
      </button>
      <div class="trade-tape__col trade-tape__col_ms">
        <button
          type="button"
          class="trade-tape__col-sort"
          @click="onSortClick('time')"
        >
          Мкс
        </button>
        <button
          type="button"
          class="trade-tape__filter-btn"
          :class="{ 'trade-tape__filter-btn_active': filters.msPattern !== null && filters.msPattern !== '' }"
          data-tooltip="Фильтр по маске мкс"
          aria-label="Фильтр Мкс"
          @click="(e) => onFilterClick('ms', e)"
        >
          <svg
            viewBox="0 0 14 14"
            fill="none"
            aria-hidden="true"
          >
            <path
              d="M2 2.5h10L8.2 7.3v3.5L5.8 12V7.3L2 2.5Z"
              stroke="currentColor"
              stroke-width="1.2"
              stroke-linejoin="round"
            />
          </svg>
        </button>
      </div>
      <div class="trade-tape__col trade-tape__col_price">
        <button
          type="button"
          class="trade-tape__col-sort"
          @click="onSortClick('price')"
        >
          Цена <span class="trade-tape__sort-ind">{{ sortIndicator('price') }}</span>
        </button>
        <button
          type="button"
          class="trade-tape__filter-btn"
          :class="{ 'trade-tape__filter-btn_active': filters.priceMin !== null || filters.priceMax !== null }"
          data-tooltip="Фильтр цены"
          aria-label="Фильтр цены"
          @click="(e) => onFilterClick('price', e)"
        >
          <svg
            viewBox="0 0 14 14"
            fill="none"
            aria-hidden="true"
          >
            <path
              d="M2 2.5h10L8.2 7.3v3.5L5.8 12V7.3L2 2.5Z"
              stroke="currentColor"
              stroke-width="1.2"
              stroke-linejoin="round"
            />
          </svg>
        </button>
      </div>
      <div class="trade-tape__col trade-tape__col_qty">
        <button
          type="button"
          class="trade-tape__col-sort"
          @click="onSortClick('qty')"
        >
          Объём <span class="trade-tape__sort-ind">{{ sortIndicator('qty') }}</span>
        </button>
        <button
          type="button"
          class="trade-tape__filter-btn"
          :class="{ 'trade-tape__filter-btn_active': filters.qtyMin !== null || filters.qtyMax !== null }"
          data-tooltip="Фильтр объёма"
          aria-label="Фильтр объёма"
          @click="(e) => onFilterClick('qty', e)"
        >
          <svg
            viewBox="0 0 14 14"
            fill="none"
            aria-hidden="true"
          >
            <path
              d="M2 2.5h10L8.2 7.3v3.5L5.8 12V7.3L2 2.5Z"
              stroke="currentColor"
              stroke-width="1.2"
              stroke-linejoin="round"
            />
          </svg>
        </button>
      </div>
      <div class="trade-tape__col trade-tape__col_side">
        <button
          type="button"
          class="trade-tape__col-sort"
          @click="onSortClick('side')"
        >
          Сторона <span class="trade-tape__sort-ind">{{ sortIndicator('side') }}</span>
        </button>
        <button
          type="button"
          class="trade-tape__filter-btn"
          :class="{ 'trade-tape__filter-btn_active': filters.side !== 'all' }"
          data-tooltip="Фильтр стороны"
          aria-label="Фильтр стороны"
          @click="(e) => onFilterClick('side', e)"
        >
          <svg
            viewBox="0 0 14 14"
            fill="none"
            aria-hidden="true"
          >
            <path
              d="M2 2.5h10L8.2 7.3v3.5L5.8 12V7.3L2 2.5Z"
              stroke="currentColor"
              stroke-width="1.2"
              stroke-linejoin="round"
            />
          </svg>
        </button>
      </div>
    </div>
    <div
      ref="viewportRef"
      class="trade-tape__viewport custom-scrollbar"
      @scroll.passive="onScroll"
    >
      <div
        v-if="sortedTrades.length === 0"
        class="trade-tape__empty"
      >
        <template v-if="rawTrades.length === 0">
          Ожидание сделок…
        </template>
        <template v-else>
          Нет данных под фильтр
        </template>
      </div>
      <div
        v-else
        class="trade-tape__spacer"
        :style="{ height: totalHeight + 'px' }"
      >
        <div
          class="trade-tape__rows"
          :style="{ transform: `translateY(${offsetY}px)` }"
        >
          <div
            v-for="t in visibleRows"
            :key="t.aggId"
            class="trade-tape__row"
            :class="{
              'trade-tape__row_buy': !t.isBuyerMaker,
              'trade-tape__row_sell': t.isBuyerMaker,
            }"
            :style="{ height: ROW_HEIGHT + 'px' }"
          >
            <span class="trade-tape__cell trade-tape__cell_time">{{ formatTimePart(t.timeMs) }}</span>
            <span class="trade-tape__cell trade-tape__cell_ms">{{ formatMcsPart(t.timeMs) }}</span>
            <span class="trade-tape__cell trade-tape__cell_price">{{ formatPriceValue(t.priceStr, t.price) }}</span>
            <span class="trade-tape__cell trade-tape__cell_qty">{{ formatVolumeCell(t) }}</span>
            <span class="trade-tape__cell trade-tape__cell_side">{{ t.isBuyerMaker ? 'Sell' : 'Buy' }}</span>
          </div>
        </div>
      </div>
      <div
        v-if="isLoadingHistory"
        class="trade-tape__loading"
      >
        Загружаем историю…
      </div>
      <div
        v-else-if="!canLoadMore && sortedTrades.length > 0"
        class="trade-tape__loading trade-tape__loading_done"
      >
        Глубже истории нет
      </div>
    </div>

    <UiTermPopover
      class="trade-tape__filter-popover trade-tape__filter-popover_ms"
      :open="openedFilter === 'ms'"
      :top="popoverPos.top"
      :left="popoverPos.left"
      @close="closeFilter"
    >
      <div class="trade-tape__filter-hint">
        Маска первых 3 цифр мс. <b>x</b> — любая цифра. Примеры: <code>1xx</code>, <code>00x</code>, <code>5x3</code>.
      </div>
      <div class="trade-tape__filter-row">
        <label>Маска</label>
        <input
          type="text"
          maxlength="3"
          placeholder="напр. 1xx"
          :value="filters.msPattern ?? ''"
          @input="onMsPatternInput"
        >
      </div>
      <div class="trade-tape__filter-hint trade-tape__filter-hint_muted">
        Быстрый выбор первой цифры:
      </div>
      <div class="trade-tape__filter-digits">
        <button
          v-for="d in 10"
          :key="d - 1"
          type="button"
          class="trade-tape__filter-digit"
          :class="{ 'trade-tape__filter-digit_active': filters.msPattern?.[0] === String(d - 1) }"
          @click="setMsLeadingDigit(d - 1)"
        >
          {{ d - 1 }}xx
        </button>
      </div>
      <button
        type="button"
        class="trade-tape__filter-clear"
        @click="updateFilters({ msPattern: null })"
      >
        Очистить
      </button>
    </UiTermPopover>

    <UiTermPopover
      class="trade-tape__filter-popover"
      :open="openedFilter === 'price'"
      :top="popoverPos.top"
      :left="popoverPos.left"
      @close="closeFilter"
    >
      <div class="trade-tape__filter-row">
        <label>от</label>
        <input
          type="number"
          inputmode="decimal"
          :value="filters.priceMin ?? ''"
          @input="onPriceMinInput"
        >
      </div>
      <div class="trade-tape__filter-row">
        <label>до</label>
        <input
          type="number"
          inputmode="decimal"
          :value="filters.priceMax ?? ''"
          @input="onPriceMaxInput"
        >
      </div>
      <button
        type="button"
        class="trade-tape__filter-clear"
        @click="updateFilters({ priceMin: null, priceMax: null })"
      >
        Очистить
      </button>
    </UiTermPopover>

    <UiTermPopover
      class="trade-tape__filter-popover"
      :open="openedFilter === 'qty'"
      :top="popoverPos.top"
      :left="popoverPos.left"
      @close="closeFilter"
    >
      <div class="trade-tape__filter-row">
        <label>от</label>
        <input
          type="number"
          inputmode="decimal"
          :value="filters.qtyMin ?? ''"
          @input="onQtyMinInput"
        >
      </div>
      <div class="trade-tape__filter-row">
        <label>до</label>
        <input
          type="number"
          inputmode="decimal"
          :value="filters.qtyMax ?? ''"
          @input="onQtyMaxInput"
        >
      </div>
      <button
        type="button"
        class="trade-tape__filter-clear"
        @click="updateFilters({ qtyMin: null, qtyMax: null })"
      >
        Очистить
      </button>
    </UiTermPopover>

    <UiTermPopover
      class="trade-tape__filter-popover trade-tape__filter-popover_side"
      :open="openedFilter === 'side'"
      :top="popoverPos.top"
      :left="popoverPos.left"
      @close="closeFilter"
    >
      <UiTermSegmented
        :model-value="filters.side"
        :options="SIDE_OPTIONS"
        variant="toggle"
        @update:model-value="onSideChange($event === 'buy' || $event === 'sell' ? $event : 'all')"
      />
    </UiTermPopover>
  </div>
</template>

<style lang="scss">
.trade-tape {
  display: flex;
  flex-direction: column;
  flex: 1 1 auto;
  min-height: 0;
  overflow: hidden;
  font-size: 11px;
}

.trade-tape__settings-form {
  display: flex;
  align-items: center;
  padding: 10px;
  border-bottom: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-surface), black 6%);
  flex-shrink: 0;
}

.trade-tape__settings-toggle {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 8px;
  margin: 0 -8px;
  border-radius: var(--app-radius-sm);
  cursor: pointer;
  color: var(--app-text);
  font-size: 12px;
  transition: background 0.1s ease;

  &:hover {
    background: var(--app-surface-strong);
  }

  input { cursor: pointer; }
}

.trade-tape__meta {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px;
  border-bottom: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-surface), black 4%);
  flex-shrink: 0;
}

.trade-tape__meta-coin {
  font-weight: 600;
  letter-spacing: 0.04em;
  color: var(--app-text);
}

.trade-tape__meta-info {
  color: var(--app-muted);
  font-variant-numeric: tabular-nums;
  margin-left: auto;
}

.trade-tape__reset {
  border: 1px solid var(--app-border);
  background: transparent;
  color: var(--app-muted);
  border-radius: var(--app-radius-sm);
  font-size: 10px;
  padding: 2px 6px;
  cursor: pointer;

  &:hover { color: var(--app-text); border-color: var(--app-text); }
}

.trade-tape__head {
  display: grid;
  grid-template-columns: 64px 56px 1fr 78px 60px;
  gap: 0;
  background: var(--app-surface-strong);
  border-bottom: 1px solid var(--app-border);
  flex-shrink: 0;
}

.trade-tape__col {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 4px 6px;
  background: transparent;
  border: none;
  color: var(--app-muted);
  font-size: 10px;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  cursor: pointer;
  user-select: none;
  -webkit-user-select: none;
  font-family: inherit;

  &:hover { color: var(--app-text); }
}

.trade-tape__col_ms,
.trade-tape__col_price,
.trade-tape__col_qty,
.trade-tape__col_side {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0;
}

.trade-tape__col-sort {
  flex: 1 1 auto;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 4px 4px 4px 6px;
  background: transparent;
  border: none;
  color: var(--app-muted);
  font-size: 10px;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  cursor: pointer;
  user-select: none;
  -webkit-user-select: none;
  font-family: inherit;

  &:hover { color: var(--app-text); }
}

.trade-tape__filter-btn {
  flex-shrink: 0;
  width: 20px;
  height: 20px;
  padding: 0;
  margin: 0 2px;
  background: transparent;
  border: 1px solid transparent;
  border-radius: var(--app-radius-sm);
  color: var(--app-muted);
  cursor: pointer;
  user-select: none;
  -webkit-user-select: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;

  svg {
    width: 12px;
    height: 12px;
    display: block;
  }

  &:hover {
    color: var(--app-text);
    background: color-mix(in srgb, var(--app-accent), transparent 88%);
    border-color: color-mix(in srgb, var(--app-accent), transparent 70%);
  }
}

.trade-tape__filter-btn_active {
  color: var(--app-accent);
  background: color-mix(in srgb, var(--app-accent), transparent 80%);
  border-color: var(--app-accent);

  &:hover {
    color: color-mix(in srgb, var(--app-accent), white 15%);
    background: color-mix(in srgb, var(--app-accent), transparent 70%);
  }
}

.trade-tape__sort-ind {
  font-size: 9px;
  color: var(--app-accent);
}

.trade-tape__viewport {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
}

.trade-tape__spacer {
  position: relative;
  width: 100%;
}

.trade-tape__rows {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  will-change: transform;
}

.trade-tape__row {
  display: grid;
  grid-template-columns: 64px 56px 1fr 78px 60px;
  align-items: center;
  font-variant-numeric: tabular-nums;
  border-bottom: 1px solid color-mix(in srgb, var(--app-border), transparent 60%);
  color: var(--app-text);
}

.trade-tape__row_buy { color: var(--app-success); }
.trade-tape__row_sell { color: var(--app-danger); }

.trade-tape__cell {
  padding: 0 6px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.trade-tape__cell_time { color: var(--app-muted); }
.trade-tape__cell_ms { color: var(--app-muted); }
.trade-tape__cell_price { text-align: right; }
.trade-tape__cell_qty { text-align: right; }
.trade-tape__cell_side {
  text-align: center;
  font-size: 10px;
  letter-spacing: 0.04em;
  font-weight: 600;
}

.trade-tape__empty {
  padding: 14px 10px;
  text-align: center;
  color: var(--app-muted);
}

.trade-tape__loading {
  padding: 6px 10px;
  text-align: center;
  color: var(--app-muted);
  font-size: 10px;
  border-top: 1px solid color-mix(in srgb, var(--app-border), transparent 50%);
  position: sticky;
  bottom: 0;
  background: var(--app-surface);
}

.trade-tape__loading_done {
  color: color-mix(in srgb, var(--app-muted), transparent 30%);
}

.trade-tape__filter-popover {
  --ui-term-popover-gap: 6px;
  --ui-term-popover-padding: 8px;

  min-width: 160px;
}

.trade-tape__filter-row {
  display: flex;
  align-items: center;
  gap: 6px;

  label {
    color: var(--app-muted);
    font-size: 10px;
    text-transform: uppercase;
    width: 22px;
  }

  input {
    flex: 1 1 auto;
    background: var(--app-surface);
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    color: var(--app-text);
    font-size: 11px;
    padding: 3px 6px;
    font-family: inherit;
    font-variant-numeric: tabular-nums;
    appearance: textfield;
    -moz-appearance: textfield;

    &::-webkit-outer-spin-button,
    &::-webkit-inner-spin-button {
      -webkit-appearance: none;
      appearance: none;
      margin: 0;
    }

    &:focus {
      outline: none;
      border-color: var(--app-accent);
    }
  }
}

.trade-tape__filter-clear {
  background: transparent;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  color: var(--app-muted);
  font-size: 10px;
  padding: 3px 6px;
  cursor: pointer;
  margin-top: 2px;

  &:hover { color: var(--app-text); border-color: var(--app-text); }
}

.trade-tape__filter-popover_side {
  flex-direction: row;
  flex-wrap: wrap;
}

.trade-tape__filter-popover_ms {
  min-width: 220px;
}

.trade-tape__filter-hint {
  font-size: 10px;
  color: var(--app-muted);
  line-height: 1.35;

  code {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    background: color-mix(in srgb, var(--app-accent), transparent 84%);
    color: var(--app-text);
    padding: 0 4px;
    border-radius: 3px;
  }

  b {
    color: var(--app-text);
    font-weight: 600;
  }
}

.trade-tape__filter-hint_muted {
  color: color-mix(in srgb, var(--app-muted), transparent 25%);
  margin-top: 2px;
}

.trade-tape__filter-digits {
  display: grid;
  grid-template-columns: repeat(5, 1fr);
  gap: 4px;
}

.trade-tape__filter-digit {
  height: 22px;
  padding: 0;
  background: transparent;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  color: var(--app-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  cursor: pointer;

  &:hover {
    color: var(--app-text);
    border-color: var(--app-text);
  }
}

.trade-tape__filter-digit_active {
  background: color-mix(in srgb, var(--app-accent), transparent 70%);
  border-color: var(--app-accent);
  color: var(--app-text);
  font-weight: 600;
}

</style>
