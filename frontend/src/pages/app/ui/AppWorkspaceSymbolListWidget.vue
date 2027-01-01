<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, toRef } from 'vue'
import { UiTermMenuItem, UiTermPopover } from '@/shared/ui/terminal'
import {
  SIDEBAR_COLUMN_LABELS,
  type SidebarColumnKey,
} from '../model/useSidebarColumns'
import type { SidebarNumericColumnKey, SidebarFilterOp } from '../model/useSidebarFilters'
import {
  useWorkspaceSymbolList,
  type SymbolListSortKey,
} from '../model/workspace/useWorkspaceSymbolList'
import {
  formatVolumeShort,
  formatSignedPercent,
  formatNatr,
  formatRange5m,
  formatCorrelation,
  formatTradesCount,
} from '../model/format'
import {
  useSidebarWeights,
  type WeightedColumnKey,
} from '../model/useSidebarWeights'
import { WATCHLIST_GROUP_COLORS, type WatchlistGroup } from '@/shared/composables/useWatchlist'
import WatchGroupPicker from '@/shared/ui/watch-group-picker/ui/WatchGroupPicker.vue'
import SidebarFilterPopup from './SidebarFilterPopup.vue'
import type { WidgetInstance } from '../model/useWorkspaces'
import { UiTermEmptyState } from '@/shared/ui/terminal'

const props = defineProps<{
  widget: WidgetInstance
  searchQuery: string
}>()

const emit = defineEmits<{
  'update:config': [patch: Record<string, unknown>]
  'select-symbol': [baseAsset: string]
}>()

const emitConfigPatch = (patch: Record<string, unknown>): void => {
  emit('update:config', patch)
}

const selectedBaseAsset = computed<string | null>(() => {
  const v = props.widget.config?.selectedBaseAsset
  return typeof v === 'string' && v.length > 0 ? v : null
})

const {
  sortKey,
  sortOrder,
  setSort,
  visibleColumns,
  columns,
  hasColumnsOverride,
  resetColumns,
  setColumnVisible,
  moveColumn,
  filters,
  setFilter,
  rows,
  watchGroupRow,
  setWatchGroupRow,
  dispose,
} = useWorkspaceSymbolList({
  widget: toRef(props, 'widget'),
  emitConfigPatch,
  searchQuery: toRef(props, 'searchQuery'),
})

const isNumericColumn = (key: SidebarColumnKey): key is SidebarNumericColumnKey => key !== 'symbol'

const headerArrow = (key: SidebarColumnKey): '↓' | '↑' => {
  if (sortKey.value !== key) return '↓'
  const isDefault = key === 'symbol' ? sortOrder.value === 'asc' : sortOrder.value === 'desc'
  return isDefault ? '↓' : '↑'
}

const formatFilterValue = (key: SidebarNumericColumnKey, value: number): string => {
  switch (key) {
    case 'volume': return formatVolumeShort(value)
    case 'change': return `${value.toFixed(2)}%`
    case 'natr': return `${value.toFixed(2)}%`
    case 'natr1m30': return `${value.toFixed(2)}%`
    case 'natr5m14': return `${value.toFixed(2)}%`
    case 'range5m': return `${value.toFixed(2)}%`
    case 'correlation': return value.toFixed(2)
    case 'tradesCount': return formatTradesCount(value)
    case 'setup': return String(Math.round(value))
  }
}

const filterIndicatorText = (key: SidebarColumnKey): string => {
  if (!isNumericColumn(key)) return ''
  const f = filters.value[key]
  if (!f) return ''
  return `${f.op === '>=' ? '≥' : '≤'} ${formatFilterValue(key, f.value)}`
}

const formatCell = (key: SidebarColumnKey, row: typeof rows.value[number]): string => {
  switch (key) {
    case 'symbol': return row.baseAsset
    case 'volume': return row.volumeUsd !== null ? formatVolumeShort(row.volumeUsd) : '—'
    case 'change': return row.change24hPercent !== null ? formatSignedPercent(row.change24hPercent) : '—'
    case 'natr': return formatNatr(row.natr)
    case 'natr1m30': return formatNatr(row.natr1m30)
    case 'natr5m14': return formatNatr(row.natr5m14)
    case 'range5m': return formatRange5m(row.range5m)
    case 'correlation': return formatCorrelation(row.correlation)
    case 'tradesCount': return formatTradesCount(row.tradeCount24h)
    case 'setup': return '—'
  }
}

const changeCellClass = (value: number | null): string => {
  if (value === null) return ''
  if (value > 0) return 'ws-symbol-list-view__cell_up'
  if (value < 0) return 'ws-symbol-list-view__cell_down'
  return ''
}

const { isEmphasized, getColor, isWeightKey, weightsSignature } = useSidebarWeights()

const weightValueOf = (key: WeightedColumnKey, row: typeof rows.value[number]): number | null => {
  switch (key) {
    case 'volume': return row.volumeUsd
    case 'natr': return row.natr
    case 'natr1m30': return row.natr1m30
    case 'natr5m14': return row.natr5m14
    case 'range5m': return row.range5m
    case 'correlation': return row.correlation
    case 'tradesCount': return row.tradeCount24h
    case 'setup': return null
  }
}

const cellStyle = (key: SidebarColumnKey, row: typeof rows.value[number]): Record<string, string> => {
  if (!isWeightKey(key)) return {}
  const value = weightValueOf(key, row)
  if (!isEmphasized(key, value)) return {}
  return { fontWeight: '700', color: getColor(key) }
}

const onClickHeader = (key: SidebarColumnKey): void => {
  setSort(key as SymbolListSortKey)
}

const onClickRow = (baseAsset: string): void => {
  emit('select-symbol', baseAsset)
}

const contextMenu = ref<{ key: SidebarColumnKey; x: number; y: number } | null>(null)

const onHeaderContextMenu = (e: MouseEvent, key: SidebarColumnKey): void => {
  e.preventDefault()
  if (key === 'symbol') return
  contextMenu.value = { key, x: e.clientX, y: e.clientY }
}

const closeContextMenu = (): void => {
  contextMenu.value = null
}

const onMenuHide = (): void => {
  if (!contextMenu.value) return
  setColumnVisible(contextMenu.value.key, false)
  contextMenu.value = null
}

const filterPopup = ref<{
  key: SidebarNumericColumnKey
  op: SidebarFilterOp
  initialValue: number | null
  x: number
  y: number
} | null>(null)

const onMenuOpenFilter = (op: SidebarFilterOp): void => {
  if (!contextMenu.value) return
  const key = contextMenu.value.key
  if (!isNumericColumn(key)) return
  const existing = filters.value[key]
  filterPopup.value = {
    key,
    op,
    initialValue: existing && existing.op === op ? existing.value : null,
    x: contextMenu.value.x,
    y: contextMenu.value.y,
  }
  contextMenu.value = null
}

const onMenuClearFilter = (): void => {
  if (!contextMenu.value) return
  const key = contextMenu.value.key
  if (isNumericColumn(key)) setFilter(key, null)
  contextMenu.value = null
}

const onFilterApply = (value: number): void => {
  if (!filterPopup.value) return
  setFilter(filterPopup.value.key, { op: filterPopup.value.op, value })
  filterPopup.value = null
}

const onFilterClose = (): void => {
  filterPopup.value = null
}

const hasFilter = (key: SidebarColumnKey): boolean =>
  isNumericColumn(key) && filters.value[key] !== undefined

const draggingKey = ref<SidebarColumnKey | null>(null)
const dragOverKey = ref<SidebarColumnKey | null>(null)

const onDragStart = (e: DragEvent, key: SidebarColumnKey): void => {
  draggingKey.value = key
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', key)
  }
}

const onDragOver = (e: DragEvent, key: SidebarColumnKey): void => {
  if (draggingKey.value === null || draggingKey.value === key) return
  e.preventDefault()
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
  dragOverKey.value = key
}

const onDragLeave = (key: SidebarColumnKey): void => {
  if (dragOverKey.value === key) dragOverKey.value = null
}

const onDrop = (e: DragEvent, key: SidebarColumnKey): void => {
  e.preventDefault()
  const from = draggingKey.value
  draggingKey.value = null
  dragOverKey.value = null
  if (!from || from === key) return
  const targetIndex = columns.value.findIndex((c) => c.key === key)
  if (targetIndex < 0) return
  moveColumn(from, targetIndex)
}

const onDragEnd = (): void => {
  draggingKey.value = null
  dragOverKey.value = null
}

const addColMenuOpen = ref(false)
const addColBtnRef = ref<HTMLElement | null>(null)
const addColRect = ref<{ top: number; left: number }>({ top: 0, left: 0 })
const hiddenColumns = computed(() => columns.value.filter((c) => !c.visible))

const toggleAddColMenu = (): void => {
  if (!addColMenuOpen.value) {
    const rect = addColBtnRef.value?.getBoundingClientRect()
    addColRect.value = { top: (rect?.bottom ?? 0) + 4, left: rect?.left ?? 0 }
  }
  addColMenuOpen.value = !addColMenuOpen.value
}

const onAddColumn = (key: SidebarColumnKey): void => {
  setColumnVisible(key, true)
  addColMenuOpen.value = false
}

const onMenuResetColumns = (): void => {
  resetColumns()
  closeContextMenu()
}

const onWindowScroll = (): void => {
  if (contextMenu.value) contextMenu.value = null
  if (filterPopup.value) filterPopup.value = null
  if (addColMenuOpen.value) addColMenuOpen.value = false
}

const favPicker = ref<{ symbol: string; x: number; y: number } | null>(null)

const favCellStyle = (symbol: string): { color: string } | undefined => {
  const group = watchGroupRow(symbol)
  return group ? { color: WATCHLIST_GROUP_COLORS[group] } : undefined
}

const onFavCellClick = (e: MouseEvent, symbol: string): void => {
  if (favPicker.value?.symbol === symbol) {
    favPicker.value = null
    return
  }
  const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
  favPicker.value = { symbol, x: rect.left, y: rect.bottom + 4 }
}

const onFavPickerSelect = (group: WatchlistGroup | null): void => {
  if (favPicker.value) {
    setWatchGroupRow(favPicker.value.symbol, group)
  }
  favPicker.value = null
}

onMounted(() => {
  window.addEventListener('scroll', onWindowScroll, true)
})

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onWindowScroll, true)
  dispose()
})
</script>

<template>
  <div class="ws-symbol-list-view">
    <div class="ws-symbol-list-view__table">
      <div class="ws-symbol-list-view__head">
        <button
          type="button"
          class="ws-symbol-list-view__col ws-symbol-list-view__col_fav"
          :class="{ 'ws-symbol-list-view__col_active': sortKey === 'watchlist' }"
          data-ws-tooltip="Сортировать по избранному"
          data-ws-tooltip-placement="bottom-start"
          aria-label="Sort by watchlist"
          @click="setSort('watchlist' as SymbolListSortKey)"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 24 24"
            fill="currentColor"
            aria-hidden="true"
          ><path d="M12 17.27 18.18 21l-1.64-7.03L22 9.24l-7.19-.61L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21z" /></svg>
        </button>
        <div
          v-for="col in visibleColumns"
          :key="col.key"
          class="ws-symbol-list-view__col-wrap"
          :class="{
            'ws-symbol-list-view__col-wrap_numeric': col.key !== 'symbol',
            'ws-symbol-list-view__col-wrap_dragging': draggingKey === col.key,
            'ws-symbol-list-view__col-wrap_drag-over': dragOverKey === col.key,
          }"
          draggable="true"
          @click="onClickHeader(col.key)"
          @contextmenu="onHeaderContextMenu($event, col.key)"
          @dragstart="onDragStart($event, col.key)"
          @dragover="onDragOver($event, col.key)"
          @dragleave="onDragLeave(col.key)"
          @drop="onDrop($event, col.key)"
          @dragend="onDragEnd"
        >
          <div
            class="ws-symbol-list-view__col"
            :class="{
              'ws-symbol-list-view__col_active': sortKey === col.key,
              'ws-symbol-list-view__col_numeric': col.key !== 'symbol',
            }"
          >
            <span class="ws-symbol-list-view__col-top">
              <span class="ws-symbol-list-view__arrow">{{ headerArrow(col.key) }}</span>
              <span class="ws-symbol-list-view__label">{{ SIDEBAR_COLUMN_LABELS[col.key] }}</span>
            </span>
            <span
              class="ws-symbol-list-view__filter-indicator"
              :class="{ 'ws-symbol-list-view__filter-indicator_active': hasFilter(col.key) }"
            >{{ filterIndicatorText(col.key) }}</span>
          </div>
        </div>
        <button
          v-if="hiddenColumns.length > 0"
          ref="addColBtnRef"
          type="button"
          class="ws-symbol-list-view__add-col-btn"
          :class="{ 'ws-symbol-list-view__add-col-btn_active': addColMenuOpen }"
          data-ws-tooltip="Добавить столбец"
          data-ws-tooltip-placement="bottom-end"
          aria-label="Добавить столбец"
          @click="toggleAddColMenu"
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
          ><path d="M12 5v14M5 12h14" /></svg>
        </button>
      </div>
      <div class="ws-symbol-list-view__body custom-scrollbar">
        <button
          v-for="row in rows"
          :key="row.symbol"
          v-memo="[row, row.baseAsset === selectedBaseAsset, watchGroupRow(row.symbol), visibleColumns, weightsSignature]"
          type="button"
          class="ws-symbol-list-view__row"
          :class="{ 'ws-symbol-list-view__row_selected': row.baseAsset === selectedBaseAsset }"
          @click="onClickRow(row.baseAsset)"
        >
          <span
            class="ws-symbol-list-view__cell ws-symbol-list-view__cell_fav"
            :class="{ 'ws-symbol-list-view__cell_fav_active': watchGroupRow(row.symbol) !== null }"
            :style="favCellStyle(row.symbol)"
            role="button"
            tabindex="0"
            aria-label="Set watchlist group"
            @click.stop="onFavCellClick($event, row.symbol)"
          >
            <svg
              xmlns="http://www.w3.org/2000/svg"
              viewBox="0 0 24 24"
              fill="currentColor"
              aria-hidden="true"
            ><path d="M12 17.27 18.18 21l-1.64-7.03L22 9.24l-7.19-.61L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21z" /></svg>
          </span>
          <span
            v-for="col in visibleColumns"
            :key="col.key"
            class="ws-symbol-list-view__cell"
            :class="[
              col.key !== 'symbol' ? 'ws-symbol-list-view__cell_numeric' : '',
              col.key === 'change' ? changeCellClass(row.change24hPercent) : '',
              col.key === 'symbol' ? 'ws-symbol-list-view__cell_symbol' : '',
            ]"
            :style="cellStyle(col.key, row)"
          >{{ formatCell(col.key, row) }}</span>
        </button>
        <UiTermEmptyState
          v-if="rows.length === 0"
          title="Нет данных"
          variant="inline"
        />
      </div>
    </div>

    <WatchGroupPicker
      v-if="favPicker"
      :x="favPicker.x"
      :y="favPicker.y"
      :group="watchGroupRow(favPicker.symbol)"
      @select="onFavPickerSelect"
      @close="favPicker = null"
    />

    <UiTermPopover
      :open="contextMenu !== null"
      :top="contextMenu?.y ?? 0"
      :left="contextMenu?.x ?? 0"
      :padded="false"
      @close="contextMenu = null"
    >
      <template v-if="contextMenu">
        <UiTermMenuItem @click="onMenuHide">
          Скрыть
        </UiTermMenuItem>
        <template v-if="isNumericColumn(contextMenu.key)">
          <UiTermMenuItem @click="onMenuOpenFilter('>=')">
            Фильтр ≥
          </UiTermMenuItem>
          <UiTermMenuItem
            v-if="contextMenu.key === 'change' || contextMenu.key === 'correlation'"
            @click="onMenuOpenFilter('<=')"
          >
            Фильтр ≤
          </UiTermMenuItem>
          <UiTermMenuItem
            v-if="hasFilter(contextMenu.key)"
            danger
            @click="onMenuClearFilter"
          >
            Сбросить фильтр
          </UiTermMenuItem>
        </template>
        <UiTermMenuItem
          v-if="hasColumnsOverride"
          @click="onMenuResetColumns"
        >
          Столбцы как в сайдбаре
        </UiTermMenuItem>
      </template>
    </UiTermPopover>

    <UiTermPopover
      :open="addColMenuOpen && hiddenColumns.length > 0"
      :top="addColRect.top"
      :left="addColRect.left"
      :padded="false"
      @close="addColMenuOpen = false"
    >
      <UiTermMenuItem
        v-for="col in hiddenColumns"
        :key="col.key"
        @click="onAddColumn(col.key)"
      >
        {{ SIDEBAR_COLUMN_LABELS[col.key] }}
      </UiTermMenuItem>
    </UiTermPopover>

    <SidebarFilterPopup
      v-if="filterPopup"
      :column-key="filterPopup.key"
      :op="filterPopup.op"
      :initial-value="filterPopup.initialValue"
      :x="filterPopup.x"
      :y="filterPopup.y"
      @apply="onFilterApply"
      @close="onFilterClose"
    />
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-symbol-list-view {
    width: 100%;
    height: 100%;
    display: flex;
    overflow: hidden;
  }

  & .ws-symbol-list-view__table {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  & .ws-symbol-list-view__head {
    display: flex;
    align-items: stretch;
    flex-shrink: 0;
    border-bottom: 1px solid var(--grid-separator-color);
    background: var(--app-surface);
  }

  & .ws-symbol-list-view__col-wrap {
    display: flex;
    flex: 1;
    min-width: 0;
    cursor: pointer;
    user-select: none;
    border-right: 1px dashed transparent;
    transition: background-color 80ms ease;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 0.03);
    }
  }

  & .ws-symbol-list-view__col-wrap_dragging {
    opacity: 0.5;
  }

  & .ws-symbol-list-view__col-wrap_drag-over {
    border-right-color: var(--app-accent);
    background: rgba(245, 158, 11, 0.08);
  }

  & .ws-symbol-list-view__col {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    justify-content: center;
    gap: 2px;
    padding: 4px 8px;
    color: var(--app-muted);
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    flex: 1;
    min-width: 0;
    white-space: nowrap;
    line-height: 1.1;
  }

  & .ws-symbol-list-view__col_active {
    color: var(--app-accent);
  }

  & .ws-symbol-list-view__col_numeric {
    align-items: flex-end;
  }

  & .ws-symbol-list-view__col-top {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }

  & .ws-symbol-list-view__arrow {
    font-size: 10px;
    color: inherit;
    opacity: 0;
    transition: opacity 120ms ease;
  }

  & .ws-symbol-list-view__col-wrap:hover .ws-symbol-list-view__arrow {
    opacity: 0.6;
  }

  & .ws-symbol-list-view__col_active .ws-symbol-list-view__arrow {
    opacity: 1;
  }

  & .ws-symbol-list-view__filter-indicator {
    font-size: 9px;
    font-weight: 500;
    color: color-mix(in srgb, var(--app-muted), transparent 30%);
    text-transform: none;
    letter-spacing: 0;
    min-height: 10px;
  }

  & .ws-symbol-list-view__filter-indicator_active {
    color: var(--app-accent);
  }

  & .ws-symbol-list-view__col_fav {
    flex: 0 0 28px;
    padding: 6px 4px;
    justify-content: center;
    align-items: center;
    flex-direction: row;
    border: none;
    background: transparent;
    cursor: pointer;
    position: relative;

    & > svg {
      width: 12px;
      height: 12px;
    }
  }

  & .ws-symbol-list-view__add-col-btn {
    width: 24px;
    flex-shrink: 0;
    padding: 0;
    border: none;
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    position: relative;

    & > svg {
      width: 12px;
      height: 12px;
    }

    &:hover {
      color: var(--app-text);
      background: rgb(var(--app-overlay-rgb) / 0.06);
    }
  }

  & .ws-symbol-list-view__add-col-btn_active {
    color: var(--app-accent);
  }

  & .ws-symbol-list-view__body {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  & .ws-symbol-list-view__row {
    display: flex;
    align-items: stretch;
    width: 100%;
    padding: 0;
    border: none;
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    font: inherit;
    border-bottom: 1px solid color-mix(in srgb, var(--grid-separator-color), transparent 60%);
    text-align: left;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 0.04);
    }
  }

  & .ws-symbol-list-view__row_selected {
    background: color-mix(in srgb, var(--app-accent), transparent 88%);
    box-shadow: inset 2px 0 0 var(--app-accent);

    &:hover {
      background: color-mix(in srgb, var(--app-accent), transparent 82%);
    }
  }

  & .ws-symbol-list-view__cell {
    display: inline-flex;
    align-items: center;
    padding: 4px 6px;
    flex: 1;
    min-width: 0;
    font-family: 'PT Sans Narrow', var(--app-font-family);
    font-size: 15px;
    line-height: 1.2;
    color: var(--app-muted);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  & .ws-symbol-list-view__cell_symbol {
    font-weight: 500;
    color: var(--app-text);
  }

  & .ws-symbol-list-view__cell_numeric {
    justify-content: flex-end;
  }

  & .ws-symbol-list-view__cell_up {
    color: var(--app-success);
  }

  & .ws-symbol-list-view__cell_down {
    color: var(--app-danger);
  }

  & .ws-symbol-list-view__cell_fav {
    flex: 0 0 28px;
    justify-content: center;
    padding: 6px 4px;
    cursor: pointer;
    color: color-mix(in srgb, var(--app-muted), transparent 30%);

    & > svg {
      width: 12px;
      height: 12px;
    }

    &:hover {
      color: var(--app-text);
    }
  }

  & .ws-symbol-list-view__cell_fav_active {
    color: var(--app-accent);
  }

  & .ws-symbol-list-view__empty {
    padding: 24px;
    text-align: center;
    color: var(--app-muted);
    font-size: 12px;
  }
}
</style>
