<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, watch } from 'vue'
import type { Exchange } from '@/shared/api'
import { isSpotExchange } from '@/shared/lib/exchange'
import { useIsMobile, useSymbolBlacklist } from '@/shared/composables'
import { UiTermMenuItem, UiTermPopover } from '@/shared/ui/terminal'
import { WATCHLIST_GROUP_COLORS, type WatchlistGroup } from '@/shared/composables/useWatchlist'
import WatchGroupPicker from '@/shared/ui/watch-group-picker/ui/WatchGroupPicker.vue'
import { formatVolumeShort, formatSignedPercent, formatNatr, formatRange5m, formatCorrelation, formatTradesCount } from '../model/format'
import type { SidebarSymbolItem, SidebarSortKey } from '../model/useAppSidebar'
import type { SidebarColumn, SidebarColumnKey } from '../model/useSidebarColumns'
import { SIDEBAR_COLUMN_LABELS, SIDEBAR_COLUMN_HEADER_LABELS, SIDEBAR_COLUMN_WIDTH, isSidebarColumnAllowedForExchange, computeSidebarWidth } from '../model/useSidebarColumns'
import { useSidebarWeights, DEFAULT_SIDEBAR_WEIGHT_COLOR, type WeightedColumnKey } from '../model/useSidebarWeights'
import type {
  SidebarColumnFilter,
  SidebarFilterOp,
  SidebarNumericColumnKey,
} from '../model/useSidebarFilters'
import SidebarFilterBar from './SidebarFilterBar.vue'

interface Props {
  symbols: SidebarSymbolItem[]
  isCollapsed: boolean
  isCovered?: boolean
  exchange: Exchange
  activeMarketKeys: ReadonlySet<string>
  sortKey: SidebarSortKey
  sortOrder: 'asc' | 'desc'
  columns: SidebarColumn[]
  visibleColumns: SidebarColumn[]
  filters: Partial<Record<SidebarNumericColumnKey, SidebarColumnFilter>>
  getExchangeLogo: (value: Exchange) => string
  getExchangeLabel: (value: Exchange) => string
  getChangeClass: (value: number) => string
  watchGroup: (marketKey: string) => WatchlistGroup | null
  isWatchlistOnly: boolean
  watchlistGroup: WatchlistGroup | null
  watchlistTotalCount: number
  allCount: number
}

const props = defineProps<Props>()

const isMobile = useIsMobile()

const SIDEBAR_ROW_HEIGHT = 29
const SIDEBAR_OVERSCAN = 10

const scrollRef = ref<HTMLElement | null>(null)
const scrollTop = ref(0)
const viewportHeight = ref(0)
let scrollFrame: number | null = null

const onScroll = (): void => {
  if (scrollFrame !== null) return
  scrollFrame = requestAnimationFrame(() => {
    scrollFrame = null
    scrollTop.value = scrollRef.value?.scrollTop ?? 0
  })
}

const resizeObserver = new ResizeObserver((entries) => {
  const entry = entries[0]
  if (entry) viewportHeight.value = entry.contentRect.height
})

watch(scrollRef, (el, prev) => {
  if (prev) resizeObserver.unobserve(prev)
  if (el) {
    resizeObserver.observe(el)
    scrollTop.value = el.scrollTop
  }
})

const visibleRange = computed<{ start: number; end: number }>(() => {
  const total = props.symbols.length
  const start = Math.max(0, Math.floor(scrollTop.value / SIDEBAR_ROW_HEIGHT) - SIDEBAR_OVERSCAN)
  const end = Math.min(total, Math.ceil((scrollTop.value + viewportHeight.value) / SIDEBAR_ROW_HEIGHT) + SIDEBAR_OVERSCAN)
  return { start, end }
})

const visibleRows = computed<SidebarSymbolItem[]>(() =>
  props.symbols.slice(visibleRange.value.start, visibleRange.value.end),
)

const topSpacerHeight = computed<number>(() => visibleRange.value.start * SIDEBAR_ROW_HEIGHT)

const bottomSpacerHeight = computed<number>(() =>
  (props.symbols.length - visibleRange.value.end) * SIDEBAR_ROW_HEIGHT,
)

const displayColumns = computed<SidebarColumn[]>(() =>
  props.columns.filter((c) => isSidebarColumnAllowedForExchange(c.key, props.exchange)),
)

const toggleableColumns = computed<SidebarColumn[]>(() => displayColumns.value.filter((c) => c.key !== 'symbol'))

const filterKeys = computed<SidebarNumericColumnKey[]>(() =>
  displayColumns.value.map((column) => column.key).filter((key): key is SidebarNumericColumnKey => key !== 'symbol'))

const filterBarRef = ref<{ openEditorAt: (x: number, y: number, key: SidebarNumericColumnKey | null) => void } | null>(null)

const displayVisibleColumns = computed<SidebarColumn[]>(() =>
  props.visibleColumns.filter((c) => isSidebarColumnAllowedForExchange(c.key, props.exchange)),
)

const emit = defineEmits<{
  select: [symbol: string, exchange: Exchange]
  toggleCollapse: []
  setWatchGroup: [marketKey: string, group: WatchlistGroup | null]
  toggleSort: [key: SidebarSortKey]
  moveColumn: [from: SidebarColumnKey, to: SidebarColumnKey]
  setColumnVisible: [key: SidebarColumnKey, visible: boolean]
  setColumnFilter: [key: SidebarNumericColumnKey, op: SidebarFilterOp, value: number]
  clearColumnFilter: [key: SidebarNumericColumnKey]
  watchlistFilterSelect: [scope: WatchlistGroup | 'all' | null]
}>()

const sidebarWidth = computed<number>(() =>
  computeSidebarWidth(props.visibleColumns, props.exchange),
)

const getChangeClassSafe = (value: number | null): string => {
  if (value === null) return ''
  return props.getChangeClass(value)
}

const headerArrow = (key: SidebarColumnKey): '↓' | '↑' => {
  if (props.sortKey !== key) return '↓'
  const isDefault = key === 'symbol' ? props.sortOrder === 'asc' : props.sortOrder === 'desc'
  return isDefault ? '↓' : '↑'
}

const isNumericColumn = (key: SidebarColumnKey): key is SidebarNumericColumnKey => key !== 'symbol'

const formatCell = (key: SidebarColumnKey, item: SidebarSymbolItem): string => {
  switch (key) {
    case 'symbol':
      return item.baseAsset
    case 'volume':
      return item.volumeUsd !== null ? formatVolumeShort(item.volumeUsd) : '\u2014'
    case 'change':
      return item.change24hPercent !== null ? formatSignedPercent(item.change24hPercent) : '\u2014'
    case 'natr':
      return formatNatr(item.natr)
    case 'natr1m30':
      return formatNatr(item.natr1m30)
    case 'natr5m14':
      return formatNatr(item.natr5m14)
    case 'range5m':
      return formatRange5m(item.range5m)
    case 'correlation':
      return formatCorrelation(item.correlation)
    case 'tradesCount':
      return formatTradesCount(item.tradeCount24h)
    case 'setup':
      if (item.setupTouches === null) return '—'
      return item.setupDistancePercent !== null
        ? `${item.setupTouches} · ${item.setupDistancePercent.toFixed(1)}%`
        : String(item.setupTouches)
  }
}

const { isEmphasized, colors: weightColors, isWeightKey, weightsSignature } = useSidebarWeights()

const valueOfWeightedKey = (key: WeightedColumnKey, item: SidebarSymbolItem): number | null => {
  switch (key) {
    case 'volume':
      return item.volumeUsd
    case 'natr':
      return item.natr
    case 'natr1m30':
      return item.natr1m30
    case 'natr5m14':
      return item.natr5m14
    case 'range5m':
      return item.range5m
    case 'correlation':
      return item.correlation
    case 'tradesCount':
      return item.tradeCount24h ?? null
    case 'setup':
      return item.setupTouches
  }
}

const cellValueClass = (key: SidebarColumnKey, item: SidebarSymbolItem): string => {
  if (key === 'change') return getChangeClassSafe(item.change24hPercent)
  return ''
}

const cellValueStyle = (key: SidebarColumnKey, item: SidebarSymbolItem): Record<string, string> => {
  if (!isWeightKey(key)) return {}
  const value = valueOfWeightedKey(key, item)
  if (!isEmphasized(key, value)) return {}
  return {
    fontWeight: '700',
    color: weightColors[key] ?? DEFAULT_SIDEBAR_WEIGHT_COLOR,
  }
}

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
  emit('moveColumn', from, key)
}

const onDragEnd = (): void => {
  draggingKey.value = null
  dragOverKey.value = null
}

const menuOpen = ref(false)
const menuRef = ref<HTMLElement | null>(null)
const menuButtonRef = ref<HTMLElement | null>(null)

const toggleMenu = (): void => {
  menuOpen.value = !menuOpen.value
}

const onToggleVisibility = (key: SidebarColumnKey, current: boolean): void => {
  emit('setColumnVisible', key, !current)
}

const contextMenu = ref<{ key: SidebarColumnKey; x: number; y: number } | null>(null)

const { isBlacklisted, addToBlacklist, removeFromBlacklist } = useSymbolBlacklist()

const rowContextMenu = ref<{ symbol: string; x: number; y: number } | null>(null)

const onHeaderContextMenu = (e: MouseEvent, key: SidebarColumnKey): void => {
  e.preventDefault()
  if (key === 'symbol') return
  menuOpen.value = false
  rowContextMenu.value = null
  contextMenu.value = { key, x: e.clientX, y: e.clientY }
}

const onRowContextMenu = (e: MouseEvent, symbol: string): void => {
  e.preventDefault()
  menuOpen.value = false
  contextMenu.value = null
  rowContextMenu.value = { symbol, x: e.clientX, y: e.clientY }
}

const onRowMenuClick = (e: MouseEvent, symbol: string): void => {
  const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
  menuOpen.value = false
  contextMenu.value = null
  rowContextMenu.value = { symbol, x: rect.left, y: rect.bottom + 4 }
}

const onToggleBlacklistFromContext = (): void => {
  if (!rowContextMenu.value) return
  const symbol = rowContextMenu.value.symbol
  if (isBlacklisted(symbol)) {
    removeFromBlacklist(symbol)
  } else {
    addToBlacklist(symbol)
  }
  rowContextMenu.value = null
}

const onHideFromContext = (): void => {
  if (!contextMenu.value) return
  emit('setColumnVisible', contextMenu.value.key, false)
  contextMenu.value = null
}

const openFilterEditorFromContext = (): void => {
  if (!contextMenu.value) return
  const { key, x, y } = contextMenu.value
  contextMenu.value = null
  if (isNumericColumn(key)) filterBarRef.value?.openEditorAt(x, y, key)
}

const onClearFilterFromContext = (): void => {
  if (!contextMenu.value) return
  const key = contextMenu.value.key
  if (isNumericColumn(key)) emit('clearColumnFilter', key)
  contextMenu.value = null
}

const hasFilter = (key: SidebarColumnKey): boolean =>
  isNumericColumn(key) && props.filters[key] !== undefined

const onDocumentClick = (e: MouseEvent): void => {
  const target = e.target as Node | null
  if (menuOpen.value && target) {
    if (!menuRef.value?.contains(target) && !menuButtonRef.value?.contains(target)) {
      menuOpen.value = false
    }
  }
}

onMounted(() => {
  document.addEventListener('click', onDocumentClick)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentClick)
  resizeObserver.disconnect()
  if (scrollFrame !== null) cancelAnimationFrame(scrollFrame)
})

const onRowClick = (e: MouseEvent, item: SidebarSymbolItem): void => {
  const target = e.target as HTMLElement | null
  if (target?.closest('.app-sidebar__fav-btn')) return
  emit('select', item.symbol, item.exchange)
}

const favPicker = ref<{ key: string; x: number; y: number } | null>(null)

const rowGroup = (key: string): WatchlistGroup | null => props.watchGroup(key)

const rowGroupStyle = (key: string): { color: string } | undefined => {
  const group = rowGroup(key)
  return group ? { color: WATCHLIST_GROUP_COLORS[group] } : undefined
}

const onFavClick = (e: MouseEvent, key: string): void => {
  if (favPicker.value?.key === key) {
    favPicker.value = null
    return
  }
  const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
  favPicker.value = { key, x: rect.left, y: rect.bottom + 4 }
}

const onFavPickerSelect = (group: WatchlistGroup | null): void => {
  if (favPicker.value) {
    emit('setWatchGroup', favPicker.value.key, group)
  }
  favPicker.value = null
}
</script>

<template>
  <Transition name="sidebar">
    <aside
      v-if="!props.isCollapsed"
      class="app-sidebar"
      :class="{ 'app-sidebar_covered': props.isCovered, 'app-sidebar_mobile': isMobile }"
      :style="isMobile ? undefined : { width: sidebarWidth + 'px' }"
    >
    <SidebarFilterBar
      ref="filterBarRef"
      :filters="props.filters"
      :keys="filterKeys"
      :is-watchlist-only="props.isWatchlistOnly"
      :watchlist-group="props.watchlistGroup"
      :watchlist-total-count="props.watchlistTotalCount"
      :all-count="props.allCount"
      @set-filter="(key, op, value) => emit('setColumnFilter', key, op, value)"
      @clear-filter="(key) => emit('clearColumnFilter', key)"
      @watchlist-filter-select="(scope) => emit('watchlistFilterSelect', scope)"
    />
    <div
      ref="scrollRef"
      class="app-sidebar__scroll custom-scrollbar"
      @scroll.passive="onScroll"
    >
      <table
        class="app-sidebar__table"
      >
        <colgroup>
          <col class="app-sidebar__col-fav" />
          <col
            v-for="col in displayVisibleColumns"
            :key="col.key"
            :style="{ width: SIDEBAR_COLUMN_WIDTH[col.key] + 'px' }"
          />
          <col class="app-sidebar__col-add" />
        </colgroup>
        <thead>
          <tr>
            <th class="app-sidebar__th-fav">
              <button
                type="button"
                class="app-sidebar__star-btn"
                :class="{ 'app-sidebar__star-btn_active': props.sortKey === 'watchlist' }"
                @click="emit('toggleSort', 'watchlist')"
              >
                <svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true">
                  <path
                    :fill="props.sortKey === 'watchlist' ? 'currentColor' : 'none'"
                    stroke="currentColor"
                    stroke-width="1.5"
                    d="M11.48 3.499a.562.562 0 0 1 1.04 0l2.125 5.111a.563.563 0 0 0 .475.345l5.518.442c.499.04.701.663.321.988l-4.204 3.602a.563.563 0 0 0-.182.557l1.285 5.385a.562.562 0 0 1-.84.61l-4.725-2.885a.562.562 0 0 0-.586 0L6.982 20.54a.562.562 0 0 1-.84-.61l1.285-5.386a.562.562 0 0 0-.182-.557l-4.204-3.602a.562.562 0 0 1 .321-.988l5.518-.442a.563.563 0 0 0 .475-.345L11.48 3.5Z"
                  />
                </svg>
              </button>
            </th>
            <th
              v-for="col in displayVisibleColumns"
              :key="col.key"
              :class="[
                'app-sidebar__th',
                isNumericColumn(col.key) ? 'app-sidebar__th_num' : 'app-sidebar__th_name',
                {
                  'app-sidebar__th_active': props.sortKey === col.key,
                  'app-sidebar__th_dragging': draggingKey === col.key,
                  'app-sidebar__th_drag-over': dragOverKey === col.key,
                },
              ]"
              draggable="true"
              @click="emit('toggleSort', col.key)"
              @contextmenu="onHeaderContextMenu($event, col.key)"
              @dragstart="onDragStart($event, col.key)"
              @dragover="onDragOver($event, col.key)"
              @dragleave="onDragLeave(col.key)"
              @drop="onDrop($event, col.key)"
              @dragend="onDragEnd"
            >
              <span class="app-sidebar__th-inner">
                <span class="app-sidebar__th-top">
                  <span class="app-sidebar__th-arrow">{{ headerArrow(col.key) }}</span>
                  <span class="app-sidebar__th-label">{{ SIDEBAR_COLUMN_HEADER_LABELS[col.key] }}</span>
                </span>
              </span>
            </th>
            <th class="app-sidebar__th-add">
              <button
                ref="menuButtonRef"
                type="button"
                class="app-sidebar__add-btn"
                :class="{ 'app-sidebar__add-btn_active': menuOpen }"
                @click="toggleMenu"
              >
                <svg width="12" height="12" viewBox="0 0 24 24" aria-hidden="true">
                  <path stroke="currentColor" stroke-width="2" stroke-linecap="round" d="M12 5v14M5 12h14" />
                </svg>
              </button>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-if="topSpacerHeight > 0"
            class="app-sidebar__spacer"
            :style="{ height: topSpacerHeight + 'px' }"
          >
            <td :colspan="displayVisibleColumns.length + 2" />
          </tr>
          <tr
            v-for="item in visibleRows"
            :key="item.key"
            v-memo="[item, props.activeMarketKeys.has(item.key), rowGroup(item.key), displayVisibleColumns, weightsSignature, props.getChangeClass, props.isWatchlistOnly]"
            class="app-sidebar__row"
            :class="{ 'app-sidebar__row_active': props.activeMarketKeys.has(item.key) }"
            @click="onRowClick($event, item)"
            @contextmenu="onRowContextMenu($event, item.symbol)"
          >
            <td class="app-sidebar__td-fav">
              <button
                type="button"
                class="app-sidebar__fav-btn"
                :class="{ 'app-sidebar__fav-btn_active': rowGroup(item.key) !== null }"
                :style="rowGroupStyle(item.key)"
                @click.stop="onFavClick($event, item.key)"
              >
                <svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true">
                  <path
                    :fill="rowGroup(item.key) ? 'currentColor' : 'none'"
                    stroke="currentColor"
                    stroke-width="1.5"
                    d="M11.48 3.499a.562.562 0 0 1 1.04 0l2.125 5.111a.563.563 0 0 0 .475.345l5.518.442c.499.04.701.663.321.988l-4.204 3.602a.563.563 0 0 0-.182.557l1.285 5.385a.562.562 0 0 1-.84.61l-4.725-2.885a.562.562 0 0 0-.586 0L6.982 20.54a.562.562 0 0 1-.84-.61l1.285-5.386a.562.562 0 0 0-.182-.557l-4.204-3.602a.562.562 0 0 1 .321-.988l5.518-.442a.563.563 0 0 0 .475-.345L11.48 3.5Z"
                  />
                </svg>
              </button>
            </td>
            <td
              v-for="col in displayVisibleColumns"
              :key="col.key"
              :class="[
                isNumericColumn(col.key) ? 'app-sidebar__td_num' : 'app-sidebar__td_name',
                cellValueClass(col.key, item),
              ]"
              :style="cellValueStyle(col.key, item)"
              :title="col.key === 'symbol' && props.isWatchlistOnly ? `${item.baseAsset} · ${props.getExchangeLabel(item.exchange)}` : undefined"
            ><template v-if="col.key === 'symbol' && props.isWatchlistOnly"><img
              :src="props.getExchangeLogo(item.exchange)"
              alt=""
              class="app-sidebar__venue-logo"
            ><span class="app-sidebar__market-type">{{ isSpotExchange(item.exchange) ? 'S' : 'F' }}</span></template>{{ formatCell(col.key, item) }}</td>
            <td class="app-sidebar__td-add">
              <button
                type="button"
                class="app-sidebar__row-menu"
                :aria-label="`Действия: ${item.baseAsset}`"
                title="Действия с монетой"
                @click.stop="onRowMenuClick($event, item.symbol)"
              >
                <svg viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
                  <path d="M4 10a1.5 1.5 0 1 1-3 0 1.5 1.5 0 0 1 3 0Zm7.5 0a1.5 1.5 0 1 1-3 0 1.5 1.5 0 0 1 3 0ZM19 10a1.5 1.5 0 1 1-3 0 1.5 1.5 0 0 1 3 0Z" />
                </svg>
              </button>
            </td>
          </tr>
          <tr
            v-if="bottomSpacerHeight > 0"
            class="app-sidebar__spacer"
            :style="{ height: bottomSpacerHeight + 'px' }"
          >
            <td :colspan="displayVisibleColumns.length + 2" />
          </tr>
        </tbody>
      </table>
    </div>

    <UiTermPopover
      :open="contextMenu !== null"
      :top="contextMenu?.y ?? 0"
      :left="contextMenu?.x ?? 0"
      :padded="false"
      @close="contextMenu = null"
    >
      <template v-if="contextMenu">
        <UiTermMenuItem @click="onHideFromContext">
          Скрыть
        </UiTermMenuItem>
        <template v-if="isNumericColumn(contextMenu.key)">
          <UiTermMenuItem @click="openFilterEditorFromContext">
            {{ hasFilter(contextMenu.key) ? 'Изменить фильтр' : 'Фильтр…' }}
          </UiTermMenuItem>
          <UiTermMenuItem
            v-if="hasFilter(contextMenu.key)"
            @click="onClearFilterFromContext"
          >
            Сбросить фильтр
          </UiTermMenuItem>
        </template>
      </template>
    </UiTermPopover>

    <UiTermPopover
      :open="rowContextMenu !== null"
      :top="rowContextMenu?.y ?? 0"
      :left="rowContextMenu?.x ?? 0"
      :padded="false"
      @close="rowContextMenu = null"
    >
      <UiTermMenuItem
        v-if="rowContextMenu"
        @click="onToggleBlacklistFromContext"
      >
        {{ isBlacklisted(rowContextMenu.symbol) ? 'Убрать из чёрного списка' : 'Добавить в чёрный список' }}
      </UiTermMenuItem>
    </UiTermPopover>
    <WatchGroupPicker
      v-if="favPicker"
      :x="favPicker.x"
      :y="favPicker.y"
      :group="rowGroup(favPicker.key)"
      @select="onFavPickerSelect"
      @close="favPicker = null"
    />
    <div
      v-if="menuOpen"
      ref="menuRef"
      class="app-sidebar__columns-menu"
    >
      <div class="app-sidebar__columns-menu-title">Столбцы</div>
      <label
        v-for="col in toggleableColumns"
        :key="col.key"
        class="app-sidebar__columns-menu-row"
      >
        <input
          type="checkbox"
          :checked="col.visible"
          @change="onToggleVisibility(col.key, col.visible)"
        />
        <span>{{ SIDEBAR_COLUMN_LABELS[col.key] }}</span>
      </label>
    </div>
    </aside>
  </Transition>
</template>

<style lang="scss" scoped>
.app-sidebar.sidebar-enter-active,
.app-sidebar.sidebar-leave-active {
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  background: var(--app-surface-solid);
  box-shadow: 8px 0 24px rgb(0 0 0 / 35%);
  transition: transform 0.24s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.24s ease;
  will-change: transform;
}

.app-sidebar.sidebar-enter-from,
.app-sidebar.sidebar-leave-to {
  transform: translateX(-100%);
  opacity: 0.5;
}

.app-sidebar_covered {
  content-visibility: hidden;
}

.app-sidebar.app-sidebar_mobile {
  position: absolute;
  inset: 0;
  z-index: 65;
  margin: 3px;

  & .app-sidebar__scroll {
    overflow-x: auto;
  }

  & .app-sidebar__row-menu {
    opacity: 1;
  }
}

.app-sidebar {
  position: relative;
  z-index: 61;
  display: flex;
  flex-direction: column;
  min-height: 0;
  margin: 3px 0 3px 3px;
  border: 1px solid var(--app-border);
  border-radius: 3px;
  background: var(--app-surface-solid);
  overflow: hidden;
  flex-shrink: 0;

  &__scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    overflow-x: hidden;
  }

  &__table {
    width: 100%;
    border-collapse: collapse;
    table-layout: fixed;
    font-size: 15px;
    color: var(--app-text);
  }

  &__col-fav {
    width: 26px;
  }

  &__col-add {
    width: 36px;
  }

  thead {
    position: sticky;
    top: 0;
    z-index: 2;
    background-color: var(--app-surface-solid);
  }

  thead tr {
    height: 40px;
  }

  thead th {
    border-bottom: 1px solid var(--app-border);
    font-weight: normal;
    padding: 0;
    user-select: none;
  }

  &__th-fav,
  &__th-add {
    position: relative;
    padding: 0;
    text-align: center;
  }

  &__th-add {
    cursor: pointer;
    transition: background-color 0.12s;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  &__th {
    cursor: pointer;
    color: var(--app-muted);
    transition: background-color 0.12s, color 0.12s;

    &:hover {
      color: var(--app-text);
      background: var(--app-surface-strong);
    }

    &_active {
      color: var(--app-text-strong);
      font-weight: 600;
    }

    &_active:hover {
      color: var(--app-text-strong);
    }

    &_dragging {
      opacity: 0.4;
    }

    &_drag-over {
      background: color-mix(in srgb, var(--app-accent), transparent 75%);
    }
  }

  &__th-inner {
    position: relative;
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 1px;
    padding: 0 2px;
    height: 100%;
  }

  &__row-menu {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 20px;
    padding: 0;
    border: none;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    opacity: 0;
    transition: opacity 0.12s ease, background-color 0.12s ease, color 0.12s ease;

    & svg {
      width: 14px;
      height: 14px;
    }

    &:hover {
      background: color-mix(in srgb, var(--app-text), transparent 85%);
      color: var(--app-text);
    }
  }

  &__row:hover &__row-menu {
    opacity: 1;
  }

  &__th-top {
    display: flex;
    align-items: center;
    gap: 2px;
  }

  &__th_name &__th-top {
    justify-content: flex-start;
  }

  &__th_num &__th-top {
    justify-content: flex-end;
  }

  &__th-arrow {
    display: inline-block;
    width: 10px;
    text-align: center;
    font-family: var(--app-font-mono);
    opacity: 0;
    transition: opacity 0.12s;
    flex-shrink: 0;
  }

  &__th:hover &__th-arrow {
    opacity: 0.6;
  }

  &__th_active &__th-arrow {
    opacity: 1;
  }

  &__th-label {
    font-family: 'PT Sans Narrow', var(--app-font-family);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  &__star-btn,
  &__fav-btn {
    width: 20px;
    height: 20px;
    padding: 0;
    border: none;
    background: none;
    color: color-mix(in srgb, var(--app-muted) 50%, transparent);
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: center;

    &:hover {
      color: var(--app-muted);
    }

    &_active {
      color: #f59e0b;
    }
  }

  &__fav-btn {
    color: color-mix(in srgb, var(--app-muted) 35%, transparent);

    &:hover {
      color: var(--app-muted);
    }

    &_active {
      color: #f59e0b;
    }
  }

  &__star-btn {
    margin: 0 auto;
  }

  &__fav-btn {
    margin: 0 auto;
  }

  &__add-btn {
    position: absolute;
    inset: 0;
    padding: 0;
    border: none;
    background: none;
    color: var(--app-muted);
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: center;
    opacity: 0.6;

    &:hover {
      opacity: 1;
      color: var(--app-text);
      background: var(--app-surface-strong);
    }

    &_active {
      opacity: 1;
      color: var(--app-text);
      background: var(--app-surface-strong);
    }
  }

  &__spacer td {
    padding: 0;
  }

  &__row {
    height: 29px;
    cursor: pointer;
    border-left: 2px solid transparent;

    &:hover {
      background: var(--app-surface-strong);
    }

    &_active {
      border-left-color: var(--app-accent);
      background: color-mix(in srgb, var(--app-accent), transparent 88%);
    }
  }

  tbody td {
    padding: 4px 2px;
    line-height: 21px;
    font-family: 'PT Sans Narrow', var(--app-font-family);
    font-variant-numeric: tabular-nums;
    color: var(--app-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  &__td-fav,
  &__td-add {
    padding: 0 !important;
  }

  &__td_name {
    font-weight: 500;
    color: var(--app-text);
    text-align: left;
  }

  &__td_num {
    text-align: right;
  }

  &__venue-logo {
    width: 12px;
    height: 12px;
    margin-right: 3px;
    vertical-align: -1px;
    object-fit: contain;
  }

  &__market-type {
    margin-right: 4px;
    font-size: 10px;
    font-weight: 600;
    color: var(--app-muted);
  }

  &__context-menu {
    position: fixed;
    z-index: 100;
    min-width: 120px;
    background: var(--app-surface);
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-md);
    box-shadow: 0 6px 20px rgba(0, 0, 0, 0.35);
    padding: 4px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  &__context-menu-item {
    padding: 6px 10px;
    border: none;
    background: none;
    color: var(--app-text);
    font-size: 15px;
    text-align: left;
    cursor: pointer;
    border-radius: var(--app-radius-sm);

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  &__columns-menu {
    position: absolute;
    top: 32px;
    right: 4px;
    z-index: 10;
    min-width: 160px;
    background: var(--app-surface);
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-md);
    box-shadow: 0 6px 20px rgba(0, 0, 0, 0.35);
    padding: 4px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  &__columns-menu-title {
    padding: 4px 8px;
    font-size: 15px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--app-muted);
  }

  &__columns-menu-row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 5px 8px;
    font-size: 15px;
    color: var(--app-text);
    border-radius: var(--app-radius-sm);
    cursor: pointer;

    &:hover {
      background: var(--app-surface-strong);
    }

    input {
      cursor: pointer;
    }
  }

}
</style>
