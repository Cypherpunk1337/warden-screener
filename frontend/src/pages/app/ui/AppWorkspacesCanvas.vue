<script setup lang="ts">
import { computed, inject, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { GridStack, type GridStackOptions, type GridItemHTMLElement } from 'gridstack'
import 'gridstack/dist/gridstack.min.css'
import { useHotkeys } from '@/shared/composables/useHotkeys'
import { UiTermMenuItem, UiTermPopover } from '@/shared/ui/terminal'
import { newId, WORKSPACE_GRID_COLUMNS, type WidgetInstance, type WidgetType } from '../model/useWorkspaces'
import {
  applyLink,
  clearLink,
  getWidgetOutput,
  linkCandidateIds,
  propagateSymbol,
} from '../model/workspace/widgetLinking'
import {
  DensityWorkspaceContextKey,
  type DensityOpenPayload,
} from '../model/density/workspaceContext'
import AppWorkspaceChartSlot from './AppWorkspaceChartSlot.vue'
import AppWorkspaceSymbolListSlot from './AppWorkspaceSymbolListSlot.vue'
import AppWorkspaceTwapAllWidget from './AppWorkspaceTwapAllWidget.vue'
import AppWorkspaceTwapAllHeader from './AppWorkspaceTwapAllHeader.vue'
import AppWorkspaceTwapSymbolWidget from './AppWorkspaceTwapSymbolWidget.vue'
import AppWorkspaceTwapSymbolHeader from './AppWorkspaceTwapSymbolHeader.vue'
import AppWorkspaceDensitiesWidget from './AppWorkspaceDensitiesWidget.vue'
import AppWorkspaceDensitiesHeader from './AppWorkspaceDensitiesHeader.vue'
import AppWorkspaceTradesTapeWidget from './AppWorkspaceTradesTapeWidget.vue'
import AppWorkspaceTradesTapeHeader from './AppWorkspaceTradesTapeHeader.vue'
import AppWorkspaceEventFeedWidget from './AppWorkspaceEventFeedWidget.vue'
import AppWorkspaceEventFeedHeader from './AppWorkspaceEventFeedHeader.vue'
import AppWorkspaceOrderBookWidget from './AppWorkspaceOrderBookWidget.vue'
import AppWorkspaceOrderBookHeader from './AppWorkspaceOrderBookHeader.vue'
import AppWorkspaceFundingWidget from './AppWorkspaceFundingWidget.vue'
import AppWorkspaceFundingHeader from './AppWorkspaceFundingHeader.vue'

interface Props {
  workspaceId: string
  layout: WidgetInstance[]
  isActive: boolean
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:layout': [layout: WidgetInstance[]]
}>()

const rootRef = ref<HTMLDivElement | null>(null)
const hostRef = ref<HTMLDivElement | null>(null)
const grid = shallowRef<GridStack | null>(null)
const isGridReady = ref(false)

let suppress = false
let itemMeta = new Map<string, WidgetInstance>()

const GRID_COLUMNS = WORKSPACE_GRID_COLUMNS
const AUTO_SCROLL_EDGE = 40
const AUTO_SCROLL_MAX_SPEED = 14

let autoScrollRaf: number | null = null
let dragPointerX = 0
let dragPointerY = 0

const X_MARK_SVG = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 18L18 6M6 6l12 12" /></svg>'

const escapeHtml = (s: string): string =>
  s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

const renderContent = (item: WidgetInstance): string => {
  if (item.type === 'placeholder') {
    return [
      '<div class="ws-placeholder ws-drag-handle">',
      `  <button type="button" class="ws-placeholder__remove" data-widget-id="${item.id}" data-ws-tooltip="Удалить виджет" data-ws-tooltip-placement="bottom-end" aria-label="Удалить виджет">${X_MARK_SVG}</button>`,
      '  <div class="ws-placeholder__title">Placeholder</div>',
      `  <div class="ws-placeholder__hint">${item.id.slice(0, 8)}</div>`,
      '</div>',
    ].join('')
  }
  if (item.type === 'chart') {
    return [
      '<div class="ws-chart">',
      `  <header class="ws-chart__header ws-drag-handle"><div id="ws-chart-header-mount-${item.id}" class="ws-chart__header-mount"></div></header>`,
      `  <div id="ws-widget-mount-${item.id}" class="ws-chart__body"></div>`,
      '</div>',
    ].join('')
  }
  if (item.type === 'symbol_list') {
    return [
      '<div class="ws-symbol-list">',
      `  <header class="ws-symbol-list__header ws-drag-handle"><div id="ws-symbol-list-header-mount-${item.id}" class="ws-symbol-list__header-mount"></div></header>`,
      `  <div id="ws-symbol-list-body-mount-${item.id}" class="ws-symbol-list__body"></div>`,
      '</div>',
    ].join('')
  }
  if (item.type === 'twap_all') {
    return [
      '<div class="ws-twap-all">',
      `  <header class="ws-twap-all__header ws-drag-handle"><div id="ws-twap-all-header-mount-${item.id}" class="ws-twap-all__header-mount"></div></header>`,
      `  <div id="ws-twap-all-body-mount-${item.id}" class="ws-twap-all__body"></div>`,
      '</div>',
    ].join('')
  }
  if (item.type === 'twap_symbol') {
    return [
      '<div class="ws-twap-symbol">',
      `  <header class="ws-twap-symbol__header ws-drag-handle"><div id="ws-twap-symbol-header-mount-${item.id}" class="ws-twap-symbol__header-mount"></div></header>`,
      `  <div id="ws-twap-symbol-body-mount-${item.id}" class="ws-twap-symbol__body"></div>`,
      '</div>',
    ].join('')
  }
  if (item.type === 'densities') {
    return [
      '<div class="ws-densities">',
      `  <header class="ws-densities__header ws-drag-handle"><div id="ws-densities-header-mount-${item.id}" class="ws-densities__header-mount"></div></header>`,
      `  <div id="ws-densities-body-mount-${item.id}" class="ws-densities__body"></div>`,
      '</div>',
    ].join('')
  }
  if (item.type === 'trades_tape') {
    return [
      '<div class="ws-trades-tape-shell">',
      `  <header class="ws-trades-tape-shell__header ws-drag-handle"><div id="ws-trades-tape-header-mount-${item.id}" class="ws-trades-tape-shell__header-mount"></div></header>`,
      `  <div id="ws-trades-tape-body-mount-${item.id}" class="ws-trades-tape-shell__body"></div>`,
      '</div>',
    ].join('')
  }
  if (item.type === 'event_feed') {
    return [
      '<div class="ws-event-feed-shell">',
      `  <header class="ws-event-feed-shell__header ws-drag-handle"><div id="ws-event-feed-header-mount-${item.id}" class="ws-event-feed-shell__header-mount"></div></header>`,
      `  <div id="ws-event-feed-body-mount-${item.id}" class="ws-event-feed-shell__body"></div>`,
      '</div>',
    ].join('')
  }
  if (item.type === 'order_book') {
    return [
      '<div class="ws-orderbook-shell">',
      `  <header class="ws-orderbook-shell__header ws-drag-handle"><div id="ws-orderbook-header-mount-${item.id}" class="ws-orderbook-shell__header-mount"></div></header>`,
      `  <div id="ws-orderbook-body-mount-${item.id}" class="ws-orderbook-shell__body"></div>`,
      '</div>',
    ].join('')
  }
  if (item.type === 'funding') {
    return [
      '<div class="ws-funding-shell">',
      `  <header class="ws-funding-shell__header ws-drag-handle"><div id="ws-funding-header-mount-${item.id}" class="ws-funding-shell__header-mount"></div></header>`,
      `  <div id="ws-funding-body-mount-${item.id}" class="ws-funding-shell__body"></div>`,
      '</div>',
    ].join('')
  }
  return `<div class="ws-placeholder ws-drag-handle"><div class="ws-placeholder__title">Unknown: ${item.type}</div></div>`
}

const chartWidgets = computed<WidgetInstance[]>(() =>
  props.layout.filter((w) => w.type === 'chart')
)

const symbolListWidgets = computed<WidgetInstance[]>(() =>
  props.layout.filter((w) => w.type === 'symbol_list')
)

const twapAllWidgets = computed<WidgetInstance[]>(() =>
  props.layout.filter((w) => w.type === 'twap_all')
)

const twapSymbolWidgets = computed<WidgetInstance[]>(() =>
  props.layout.filter((w) => w.type === 'twap_symbol')
)

const densitiesWidgets = computed<WidgetInstance[]>(() =>
  props.layout.filter((w) => w.type === 'densities')
)

const tradesTapeWidgets = computed<WidgetInstance[]>(() =>
  props.layout.filter((w) => w.type === 'trades_tape')
)

const eventFeedWidgets = computed<WidgetInstance[]>(() =>
  props.layout.filter((w) => w.type === 'event_feed')
)

const orderBookWidgets = computed<WidgetInstance[]>(() =>
  props.layout.filter((w) => w.type === 'order_book')
)

const fundingWidgets = computed<WidgetInstance[]>(() =>
  props.layout.filter((w) => w.type === 'funding')
)

const emitLayout = (): void => {
  if (!grid.value) return
  const updated: WidgetInstance[] = []
  for (const node of grid.value.engine.nodes) {
    const id = node.id as string | undefined
    if (!id) continue
    const meta = itemMeta.get(id)
    if (!meta) continue
    updated.push({
      ...meta,
      x: node.x ?? meta.x,
      y: node.y ?? meta.y,
      w: node.w ?? meta.w,
      h: node.h ?? meta.h,
    })
  }
  emit('update:layout', updated)
}

const setOthersLocked = (dragged: GridItemHTMLElement | null, locked: boolean): void => {
  if (!grid.value) return
  for (const n of grid.value.engine.nodes) {
    if (dragged && n.el === dragged) continue
    n.locked = locked
  }
}

type Rect = { x: number; y: number; w: number; h: number }
type DockSide = 'top' | 'bottom' | 'left' | 'right'

let previewEl: HTMLDivElement | null = null
let previewPos: { x: number; y: number } | null = null
let dockEl: HTMLDivElement | null = null
let dockArrows: Record<DockSide, HTMLDivElement> | null = null
let dockTarget: { bId: string | number | undefined; a: Rect; b: Rect } | null = null
let draggedEl: GridItemHTMLElement | null = null
let draggedId: string | number | undefined
let draggedW = 1
let draggedH = 1
let dragGrabX = 0
let dragGrabY = 0

const showPreview = (): void => {
  if (!grid.value || previewEl) return
  const el = document.createElement('div')
  el.className = 'ws-drag-preview'
  grid.value.el.appendChild(el)
  previewEl = el
}

const setPreviewRect = (rect: Rect, cellW: number, cellH: number): void => {
  if (!previewEl) return
  previewEl.style.left = `${rect.x * cellW}px`
  previewEl.style.top = `${rect.y * cellH}px`
  previewEl.style.width = `${rect.w * cellW}px`
  previewEl.style.height = `${rect.h * cellH}px`
}

const DOCK_SIDES: DockSide[] = ['top', 'bottom', 'left', 'right']

const showDock = (): void => {
  if (!grid.value || dockEl) return
  const el = document.createElement('div')
  el.className = 'ws-dock'
  const arrows = {} as Record<DockSide, HTMLDivElement>
  for (const side of DOCK_SIDES) {
    const arrow = document.createElement('div')
    arrow.className = `ws-dock__arrow ws-dock__arrow--${side}`
    el.appendChild(arrow)
    arrows[side] = arrow
  }
  grid.value.el.appendChild(el)
  dockEl = el
  dockArrows = arrows
}

const positionDock = (rect: Rect, cellW: number, cellH: number): void => {
  if (!dockEl) return
  dockEl.style.left = `${rect.x * cellW}px`
  dockEl.style.top = `${rect.y * cellH}px`
  dockEl.style.width = `${rect.w * cellW}px`
  dockEl.style.height = `${rect.h * cellH}px`
}

const updateDockArrows = (available: Set<DockSide>, active: DockSide | null): void => {
  if (!dockArrows) return
  for (const side of DOCK_SIDES) {
    const arrow = dockArrows[side]
    arrow.style.display = available.has(side) ? 'flex' : 'none'
    arrow.classList.toggle('ws-dock__arrow--active', side === active)
  }
}

const hideDock = (): void => {
  if (dockEl) {
    dockEl.remove()
    dockEl = null
  }
  dockArrows = null
}

const findFreeSlot = (x: number, y: number, w: number, h: number): { x: number; y: number } => {
  if (!grid.value) return { x, y }
  const others = grid.value.engine.nodes.filter(
    (n) => n.id !== draggedId && n.x != null && n.y != null && n.w != null && n.h != null,
  )
  let cy = y
  for (let guard = 0; guard < 500; guard++) {
    let bottom = -1
    for (const n of others) {
      const nx = n.x as number
      const ny = n.y as number
      const nw = n.w as number
      const nh = n.h as number
      if (x < nx + nw && x + w > nx && cy < ny + nh && cy + h > ny) {
        bottom = Math.max(bottom, ny + nh)
      }
    }
    if (bottom < 0) break
    cy = bottom
  }
  return { x, y: cy }
}

const nodeUnderCenter = (cx: number, cy: number) => {
  if (!grid.value) return undefined
  return grid.value.engine.nodes.find(
    (n) =>
      n.id !== draggedId
      && n.x != null && n.y != null && n.w != null && n.h != null
      && cx >= n.x && cx < n.x + n.w && cy >= n.y && cy < n.y + n.h,
  )
}

const DOCK_ARM_PX = 90
const DOCK_INNER_PX = 22
const MIN_SPLIT_CELLS = 2

const hitArrow = (b: Rect, cx: number, cy: number, cellW: number, cellH: number): DockSide | null => {
  const ox = (cx - (b.x + b.w / 2)) * cellW
  const oy = (cy - (b.y + b.h / 2)) * cellH
  const reach = Math.max(Math.abs(ox), Math.abs(oy))
  if (reach > DOCK_ARM_PX || reach < DOCK_INNER_PX) return null
  return Math.abs(ox) >= Math.abs(oy) ? (ox < 0 ? 'left' : 'right') : (oy < 0 ? 'top' : 'bottom')
}

const sideRects = (b: Rect, side: DockSide): { a: Rect; b: Rect } | null => {
  if (side === 'left' || side === 'right') {
    const half = Math.floor(b.w / 2)
    if (half < MIN_SPLIT_CELLS || b.w - half < MIN_SPLIT_CELLS) return null
    const a: Rect = side === 'left'
      ? { x: b.x, y: b.y, w: half, h: b.h }
      : { x: b.x + (b.w - half), y: b.y, w: half, h: b.h }
    const nb: Rect = side === 'left'
      ? { x: b.x + half, y: b.y, w: b.w - half, h: b.h }
      : { x: b.x, y: b.y, w: b.w - half, h: b.h }
    return { a, b: nb }
  }
  const half = Math.floor(b.h / 2)
  if (half < MIN_SPLIT_CELLS || b.h - half < MIN_SPLIT_CELLS) return null
  const a: Rect = side === 'top'
    ? { x: b.x, y: b.y, w: b.w, h: half }
    : { x: b.x, y: b.y + (b.h - half), w: b.w, h: half }
  const nb: Rect = side === 'top'
    ? { x: b.x, y: b.y + half, w: b.w, h: b.h - half }
    : { x: b.x, y: b.y, w: b.w, h: b.h - half }
  return { a, b: nb }
}

const updatePreview = (): void => {
  if (!grid.value || !previewEl || !draggedEl) return
  const cellW = grid.value.cellWidth()
  const cellH = grid.value.getCellHeight(true)
  if (!cellW || !cellH) return
  const gridRect = grid.value.el.getBoundingClientRect()
  const leftPx = dragPointerX - dragGrabX - gridRect.left
  const topPx = dragPointerY - dragGrabY - gridRect.top
  const rawX = Math.max(0, Math.min(Math.round(leftPx / cellW), GRID_COLUMNS - draggedW))
  const rawY = Math.max(0, Math.round(topPx / cellH))
  const cursorX = (dragPointerX - gridRect.left) / cellW
  const cursorY = (dragPointerY - gridRect.top) / cellH
  const fallback = (): void => {
    dockTarget = null
    hideDock()
    const slot = findFreeSlot(rawX, rawY, draggedW, draggedH)
    previewPos = slot
    setPreviewRect({ x: slot.x, y: slot.y, w: draggedW, h: draggedH }, cellW, cellH)
  }
  const over = nodeUnderCenter(cursorX, cursorY)
  if (!over) {
    fallback()
    return
  }
  const b = { x: over.x as number, y: over.y as number, w: over.w as number, h: over.h as number }
  const available = new Set(DOCK_SIDES.filter((s) => sideRects(b, s) !== null))
  if (available.size === 0) {
    fallback()
    return
  }
  showDock()
  positionDock(b, cellW, cellH)
  const side = hitArrow(b, cursorX, cursorY, cellW, cellH)
  const rects = side && available.has(side) ? sideRects(b, side) : null
  updateDockArrows(available, rects ? side : null)
  if (rects) {
    dockTarget = { bId: over.id, a: rects.a, b: rects.b }
    previewPos = null
    setPreviewRect(rects.a, cellW, cellH)
  } else {
    dockTarget = null
    const slot = findFreeSlot(rawX, rawY, draggedW, draggedH)
    previewPos = slot
    setPreviewRect({ x: slot.x, y: slot.y, w: draggedW, h: draggedH }, cellW, cellH)
  }
}

const hidePreview = (): void => {
  if (previewEl) {
    previewEl.remove()
    previewEl = null
  }
  hideDock()
  previewPos = null
  dockTarget = null
  draggedEl = null
  draggedId = undefined
}

const ensureBottomBuffer = (): void => {
  const g = grid.value
  const host = hostRef.value
  if (!g || !host) return
  const cellHeight = g.getCellHeight(true)
  if (!cellHeight) return
  const viewportRows = Math.max(1, Math.ceil(host.clientHeight / cellHeight))
  g.updateOptions({ minRow: g.engine.getRow() + viewportRows })
}

const mountWidgets = (): void => {
  if (!grid.value) return
  itemMeta = new Map(props.layout.map((w) => [w.id, w]))
  suppress = true
  grid.value.removeAll(true, false)
  grid.value.load(
    props.layout.map((item) => {
      const def = widgetDefaults(item.type)
      return {
        id: item.id,
        x: item.x,
        y: item.y,
        w: item.w,
        h: item.h,
        minW: def.minW,
        minH: def.minH,
        content: renderContent(item),
      }
    }),
    true,
  )
  suppress = false
  ensureBottomBuffer()
  syncActiveWidgetClass()
}

const widgetDefaults = (type: WidgetType): { w: number; h: number; minW: number; minH: number } => {
  if (type === 'chart') return { w: 24, h: 16, minW: 6, minH: 6 }
  if (type === 'symbol_list') return { w: 12, h: 20, minW: 6, minH: 6 }
  if (type === 'twap_all') return { w: 14, h: 20, minW: 6, minH: 6 }
  if (type === 'twap_symbol') return { w: 14, h: 20, minW: 6, minH: 6 }
  if (type === 'densities') return { w: 18, h: 22, minW: 6, minH: 6 }
  if (type === 'trades_tape') return { w: 14, h: 22, minW: 6, minH: 6 }
  if (type === 'event_feed') return { w: 16, h: 22, minW: 6, minH: 6 }
  if (type === 'order_book') return { w: 10, h: 26, minW: 5, minH: 10 }
  if (type === 'funding') return { w: 14, h: 24, minW: 8, minH: 10 }
  return { w: 16, h: 12, minW: 6, minH: 6 }
}

const addWidgetOfType = (type: WidgetType, initialConfig: Record<string, unknown> = {}): void => {
  if (!grid.value) return
  const def = widgetDefaults(type)
  const item: WidgetInstance = {
    id: newId(),
    type,
    x: 0,
    y: 0,
    w: def.w,
    h: def.h,
    config: initialConfig,
    linkedTo: null,
  }
  itemMeta.set(item.id, item)
  suppress = true
  grid.value.addWidget({
    id: item.id,
    w: item.w,
    h: item.h,
    autoPosition: true,
    minW: def.minW,
    minH: def.minH,
    content: renderContent(item),
  })
  suppress = false
  emitLayout()
  ensureBottomBuffer()
}

const removeWidget = (id: string): void => {
  if (!grid.value) return
  const node = grid.value.engine.nodes.find((n) => n.id === id)
  if (!node || !node.el) return
  suppress = true
  grid.value.removeWidget(node.el, true, false)
  suppress = false
  itemMeta.delete(id)
  emitLayout()
  ensureBottomBuffer()
}

const rectsOverlap = (
  a: { x: number; y: number; w: number; h: number },
  b: { x: number; y: number; w: number; h: number },
): boolean =>
  a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y

const isAreaFree = (x: number, y: number, w: number, h: number): boolean => {
  if (!grid.value) return false
  for (const node of grid.value.engine.nodes) {
    if (node.x == null || node.y == null || node.w == null || node.h == null) continue
    if (rectsOverlap({ x, y, w, h }, { x: node.x, y: node.y, w: node.w, h: node.h })) return false
  }
  return true
}

const duplicateWidget = (id: string): void => {
  if (!grid.value) return
  const source = itemMeta.get(id)
  if (!source) return
  const def = widgetDefaults(source.type)
  const clone: WidgetInstance = {
    id: newId(),
    type: source.type,
    x: source.x,
    y: source.y,
    w: source.w,
    h: source.h,
    config: JSON.parse(JSON.stringify(source.config)) as Record<string, unknown>,
    linkedTo: source.linkedTo,
  }
  const rightX = source.x + source.w
  const placeRight =
    rightX + source.w <= GRID_COLUMNS && isAreaFree(rightX, source.y, source.w, source.h)
  itemMeta.set(clone.id, clone)
  suppress = true
  if (placeRight) {
    clone.x = rightX
    grid.value.addWidget({
      id: clone.id,
      x: rightX,
      y: source.y,
      w: clone.w,
      h: clone.h,
      minW: def.minW,
      minH: def.minH,
      content: renderContent(clone),
    })
  } else {
    grid.value.addWidget({
      id: clone.id,
      w: clone.w,
      h: clone.h,
      autoPosition: true,
      minW: def.minW,
      minH: def.minH,
      content: renderContent(clone),
    })
  }
  suppress = false
  emitLayout()
  ensureBottomBuffer()
}

const updateWidgetConfig = (id: string, patch: Record<string, unknown>): void => {
  const existing = itemMeta.get(id)
  if (!existing) return
  const prevOutput = getWidgetOutput(existing)
  let next: WidgetInstance = { ...existing, config: { ...existing.config, ...patch } }
  if ('baseAsset' in patch && existing.linkedTo !== null) {
    next = { ...next, linkedTo: null }
  }
  let updated = props.layout.map((w) => (w.id === id ? next : w))
  const nextOutput = getWidgetOutput(next)
  if (nextOutput && nextOutput !== prevOutput) {
    updated = propagateSymbol(updated, id, nextOutput)
  }
  itemMeta = new Map(updated.map((w) => [w.id, w]))
  emit('update:layout', updated)
}

const onSymbolListSelect = (id: string, baseAsset: string): void => {
  updateWidgetConfig(id, { selectedBaseAsset: baseAsset })
}

const onHostClick = (event: MouseEvent): void => {
  const target = event.target as HTMLElement | null
  if (!target) return
  const btn = target.closest('.ws-placeholder__remove') as HTMLElement | null
  if (!btn) return
  const id = btn.dataset.widgetId
  if (!id) return
  event.stopPropagation()
  removeWidget(id)
}

const contextMenu = ref<{ x: number; y: number } | null>(null)
const pickerOpen = ref(false)

const closeMenu = (): void => {
  contextMenu.value = null
}

const closePicker = (): void => {
  pickerOpen.value = false
}

const openPickerFromMenu = (): void => {
  closeMenu()
  pickerOpen.value = true
}

const onMenuSelectChart = (): void => {
  closePicker()
  addWidgetOfType('chart')
}

const onMenuSelectSymbolList = (): void => {
  closePicker()
  addWidgetOfType('symbol_list')
}

const onMenuSelectTwapAll = (): void => {
  closePicker()
  addWidgetOfType('twap_all')
}

const onMenuSelectTwapSymbol = (): void => {
  closePicker()
  addWidgetOfType('twap_symbol')
}

const densityCtx = inject(DensityWorkspaceContextKey)

const onMenuSelectDensities = (): void => {
  closePicker()
  const seed = densityCtx ? JSON.parse(JSON.stringify(densityCtx.globalSettings.value)) : {}
  addWidgetOfType('densities', { densitySettings: seed })
}

const onMenuSelectTradesTape = (): void => {
  closePicker()
  addWidgetOfType('trades_tape')
}

const onMenuSelectEventFeed = (): void => {
  closePicker()
  addWidgetOfType('event_feed')
}

const onMenuSelectOrderBook = (): void => {
  closePicker()
  addWidgetOfType('order_book', { baseAsset: 'BTC', exchange: 'binance_futures' })
}

const onMenuSelectFunding = (): void => {
  closePicker()
  addWidgetOfType('funding')
}

const addChartFromDensity = (payload: DensityOpenPayload): void => {
  const target = densityCtx?.resolveChartTarget(payload)
  if (!target) return
  addWidgetOfType('chart', { exchange: target.exchange, baseAsset: payload.baseAsset })
}

const { setActiveChart } = useHotkeys()

interface LinkOverlay {
  id: string
  label: string
  baseAsset: string | null
  isCurrentMaster: boolean
  left: number
  top: number
  width: number
  height: number
}

const WIDGET_TYPE_LABEL: Record<WidgetType, string> = {
  chart: 'График',
  symbol_list: 'Список',
  twap_all: 'TWAP',
  twap_symbol: 'TWAP',
  densities: 'Плотности',
  trades_tape: 'Лента',
  event_feed: 'События',
  order_book: 'Стакан',
  funding: 'Фандинг',
  placeholder: '—',
}

const linkPickingId = ref<string | null>(null)
const linkOverlays = ref<LinkOverlay[]>([])

const typeOrdinalLabel = (target: WidgetInstance): string => {
  const sameType = props.layout.filter((w) => w.type === target.type)
  const base = WIDGET_TYPE_LABEL[target.type]
  if (sameType.length <= 1) return base
  const idx = sameType.findIndex((w) => w.id === target.id)
  return `${base} #${idx + 1}`
}

const computeLinkOverlays = (): void => {
  const followerId = linkPickingId.value
  const root = rootRef.value
  if (!followerId || !grid.value || !root) {
    linkOverlays.value = []
    return
  }
  const rootRect = root.getBoundingClientRect()
  const follower = props.layout.find((w) => w.id === followerId)
  const currentMaster = follower?.linkedTo ?? null
  const candidates = new Set(linkCandidateIds(props.layout, followerId))
  const overlays: LinkOverlay[] = []
  for (const node of grid.value.engine.nodes) {
    const id = node.id as string | undefined
    if (!id || !candidates.has(id) || !node.el) continue
    const meta = itemMeta.get(id)
    if (!meta) continue
    const r = node.el.getBoundingClientRect()
    overlays.push({
      id,
      label: typeOrdinalLabel(meta),
      baseAsset: getWidgetOutput(meta),
      isCurrentMaster: id === currentMaster,
      left: r.left - rootRect.left,
      top: r.top - rootRect.top,
      width: r.width,
      height: r.height,
    })
  }
  linkOverlays.value = overlays
}

const startLinkPicking = (followerId: string): void => {
  linkPickingId.value = followerId
  void nextTick(() => computeLinkOverlays())
}

const cancelLinkPicking = (): void => {
  linkPickingId.value = null
  linkOverlays.value = []
}

const onPickMaster = (masterId: string): void => {
  const followerId = linkPickingId.value
  if (!followerId) return
  const follower = props.layout.find((w) => w.id === followerId)
  const updated = follower?.linkedTo === masterId
    ? clearLink(props.layout, followerId)
    : applyLink(props.layout, followerId, masterId)
  itemMeta = new Map(updated.map((w) => [w.id, w]))
  emit('update:layout', updated)
  cancelLinkPicking()
}

const activeWidgetId = ref<string | null>(null)

const widgetIdFromEvent = (event: Event): string | null => {
  const target = event.target as HTMLElement | null
  const itemEl = target?.closest('.grid-stack-item')
  return itemEl?.getAttribute('gs-id') ?? null
}

const syncActiveWidgetClass = (): void => {
  const host = hostRef.value
  if (!host) return
  host.querySelectorAll('.grid-stack-item.ws-widget-active').forEach((el) => {
    el.classList.remove('ws-widget-active')
  })
  if (!activeWidgetId.value) return
  host.querySelector(`.grid-stack-item[gs-id="${activeWidgetId.value}"]`)?.classList.add('ws-widget-active')
}

const onHostPointerdownCapture = (event: PointerEvent): void => {
  const next = widgetIdFromEvent(event)
  if (next === activeWidgetId.value) return
  activeWidgetId.value = next
  syncActiveWidgetClass()
}

const onHostWheelCapture = (event: WheelEvent): void => {
  const widgetId = widgetIdFromEvent(event)
  if (!widgetId || widgetId === activeWidgetId.value) return
  event.preventDefault()
  event.stopPropagation()
  const host = hostRef.value
  if (host) host.scrollTop += event.deltaY
}

const onHostScroll = (): void => {
  if (linkPickingId.value) computeLinkOverlays()
}

const onLinkLayerWheel = (event: WheelEvent): void => {
  const host = hostRef.value
  if (!host) return
  host.scrollTop += event.deltaY
}

const onWinResize = (): void => {
  if (!props.isActive) return
  void nextTick(ensureBottomBuffer)
  if (linkPickingId.value) computeLinkOverlays()
}

const onCanvasContextMenu = (event: MouseEvent): void => {
  if (linkPickingId.value) {
    event.preventDefault()
    return
  }
  const target = event.target as HTMLElement | null
  if (target && target.closest('.grid-stack-item')) return
  event.preventDefault()
  contextMenu.value = { x: event.clientX, y: event.clientY }
}

const onDocMousedown = (event: MouseEvent): void => {
  if (!props.isActive) return
  const target = event.target as HTMLElement | null
  if (!target || !target.closest('.ws-chart, .ws-chart-dropdown, .ws-chart-settings-backdrop')) {
    setActiveChart(null)
  }
  if (activeWidgetId.value && (!target || !target.closest('.grid-stack-item, .ws-chart-dropdown, .ws-chart-settings-backdrop'))) {
    activeWidgetId.value = null
    syncActiveWidgetClass()
  }
  if (!contextMenu.value) return
  if (target && target.closest('.ui-term-popover')) return
  closeMenu()
}

const onDocKeydown = (event: KeyboardEvent): void => {
  if (!props.isActive) return
  if (event.key === 'Escape') {
    if (linkPickingId.value) {
      cancelLinkPicking()
      return
    }
    if (contextMenu.value) closeMenu()
    if (pickerOpen.value) closePicker()
  }
}

const onDragPointerMove = (event: MouseEvent): void => {
  dragPointerX = event.clientX
  dragPointerY = event.clientY
  updatePreview()
}

const autoScrollTick = (): void => {
  const host = hostRef.value
  if (!host) {
    autoScrollRaf = null
    return
  }
  const rect = host.getBoundingClientRect()
  const topDist = dragPointerY - rect.top
  const bottomDist = rect.bottom - dragPointerY
  let delta = 0
  if (bottomDist < AUTO_SCROLL_EDGE) {
    delta = AUTO_SCROLL_MAX_SPEED * (1 - Math.max(0, bottomDist) / AUTO_SCROLL_EDGE)
  } else if (topDist < AUTO_SCROLL_EDGE) {
    delta = -AUTO_SCROLL_MAX_SPEED * (1 - Math.max(0, topDist) / AUTO_SCROLL_EDGE)
  }
  if (delta !== 0) {
    const before = host.scrollTop
    host.scrollTop += delta
    if (host.scrollTop !== before) {
      document.dispatchEvent(
        new MouseEvent('mousemove', {
          clientX: dragPointerX,
          clientY: dragPointerY,
          bubbles: true,
        }),
      )
    }
  }
  autoScrollRaf = requestAnimationFrame(autoScrollTick)
}

const startDragAutoScroll = (): void => {
  document.addEventListener('mousemove', onDragPointerMove, true)
  if (autoScrollRaf === null) autoScrollRaf = requestAnimationFrame(autoScrollTick)
}

const stopDragAutoScroll = (): void => {
  document.removeEventListener('mousemove', onDragPointerMove, true)
  if (autoScrollRaf !== null) {
    cancelAnimationFrame(autoScrollRaf)
    autoScrollRaf = null
  }
}

GridStack.renderCB = (el, w) => {
  el.innerHTML = (w.content as string | undefined) ?? ''
}

const initGrid = (): void => {
  if (grid.value) return
  const host = hostRef.value
  if (!host) return
  try {
    const gridDiv = document.createElement('div')
    gridDiv.className = 'grid-stack'
    host.appendChild(gridDiv)
    const options: GridStackOptions = {
      column: GRID_COLUMNS,
      cellHeight: 'auto',
      margin: 0,
      float: true,
      minRow: 1,
      handle: '.ws-drag-handle',
      resizable: { handles: 'n,ne,e,se,s,sw,w,nw' },
      draggable: { scroll: false },
    }
    grid.value = GridStack.init(options, gridDiv)
    mountWidgets()
    grid.value.on('dragstart resizestart', (event: Event, el: GridItemHTMLElement) => {
      hostRef.value?.classList.add('ws-interacting')
      if (event.type === 'dragstart') {
        hostRef.value?.classList.add('ws-dragging')
        draggedEl = el
        const dragNode = grid.value?.engine.nodes.find((n) => n.el === el)
        draggedId = dragNode?.id
        draggedW = dragNode?.w ?? 1
        draggedH = dragNode?.h ?? 1
        const rect = el.getBoundingClientRect()
        const pointer = event as MouseEvent
        dragPointerX = typeof pointer.clientX === 'number' ? pointer.clientX : rect.left
        dragPointerY = typeof pointer.clientY === 'number' ? pointer.clientY : rect.top
        dragGrabX = dragPointerX - rect.left
        dragGrabY = dragPointerY - rect.top
        setOthersLocked(el, true)
        showPreview()
        updatePreview()
        startDragAutoScroll()
      }
    })
    grid.value.on('dragstop resizestop', (event: Event, el: GridItemHTMLElement) => {
      hostRef.value?.classList.remove('ws-interacting')
      if (event.type === 'dragstop') {
        const g = grid.value
        if (!g) return
        hostRef.value?.classList.remove('ws-dragging')
        stopDragAutoScroll()
        const dock = dockTarget
        const target = previewPos
        hidePreview()
        setOthersLocked(null, false)
        if (dock) {
          const bNode = g.engine.nodes.find((n) => n.id === dock.bId)
          suppress = true
          if (bNode?.el) g.update(bNode.el, dock.b)
          g.update(el, dock.a)
          suppress = false
        } else if (target) {
          suppress = true
          g.update(el, { x: target.x, y: target.y })
          suppress = false
        }
      }
      if (suppress) return
      emitLayout()
      ensureBottomBuffer()
    })
    void nextTick().then(() => {
      isGridReady.value = true
      ensureBottomBuffer()
    })
  } catch (err) {
    console.error('[AppWorkspacesCanvas] gridstack init failed', err)
  }
}

onMounted(() => {
  if (props.isActive) initGrid()
})

const layoutIdsKey = (list: Iterable<WidgetInstance>): string =>
  [...list].map((w) => w.id).sort().join(',')

watch(
  () => props.layout,
  (next) => {
    if (!grid.value) return
    if (layoutIdsKey(next) === layoutIdsKey(itemMeta.values())) return
    mountWidgets()
  },
)

watch(
  () => props.isActive,
  (active) => {
    if (active) {
      if (!grid.value) void nextTick(initGrid)
    } else {
      setActiveChart(null)
    }
  },
)

onMounted(() => {
  document.addEventListener('keydown', onDocKeydown)
  document.addEventListener('mousedown', onDocMousedown)
  window.addEventListener('resize', onWinResize)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onDocKeydown)
  document.removeEventListener('mousedown', onDocMousedown)
  window.removeEventListener('resize', onWinResize)
  stopDragAutoScroll()
  hidePreview()
  isGridReady.value = false
  if (!grid.value) return
  try {
    grid.value.destroy(false)
  } catch (err) {
    console.error('[AppWorkspacesCanvas] gridstack destroy failed', err)
  }
  grid.value = null
})
</script>

<template>
  <div
    ref="rootRef"
    class="app-workspaces-canvas"
  >
    <div
      ref="hostRef"
      class="app-workspaces-canvas__grid-host custom-scrollbar"
      @click="onHostClick"
      @contextmenu="onCanvasContextMenu"
      @scroll="onHostScroll"
      @pointerdown.capture="onHostPointerdownCapture"
      @wheel.capture="onHostWheelCapture"
    ></div>
    <template v-if="isGridReady">
      <AppWorkspaceChartSlot
        v-for="item in chartWidgets"
        :key="item.id"
        :widget="item"
        @remove="removeWidget(item.id)"
        @update:config="(patch) => updateWidgetConfig(item.id, patch)"
        @start-link="startLinkPicking(item.id)"
        @duplicate="duplicateWidget(item.id)"
      />
      <AppWorkspaceSymbolListSlot
        v-for="item in symbolListWidgets"
        :key="item.id"
        :widget="item"
        @remove="removeWidget(item.id)"
        @update:config="(patch) => updateWidgetConfig(item.id, patch)"
        @select-symbol="(baseAsset) => onSymbolListSelect(item.id, baseAsset)"
      />
      <template
        v-for="item in twapAllWidgets"
        :key="item.id"
      >
        <Teleport
          :to="`#ws-twap-all-header-mount-${item.id}`"
          defer
        >
          <AppWorkspaceTwapAllHeader
            :widget="item"
            @remove="removeWidget(item.id)"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
          />
        </Teleport>
        <Teleport
          :to="`#ws-twap-all-body-mount-${item.id}`"
          defer
        >
          <AppWorkspaceTwapAllWidget
            :widget="item"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
            @open-chart="addChartFromDensity"
            @open-tigertrade="(p) => densityCtx?.openTigerTrade(p)"
            @open-vataga="(p) => densityCtx?.openVataga(p)"
          />
        </Teleport>
      </template>
      <template
        v-for="item in twapSymbolWidgets"
        :key="item.id"
      >
        <Teleport
          :to="`#ws-twap-symbol-header-mount-${item.id}`"
          defer
        >
          <AppWorkspaceTwapSymbolHeader
            :widget="item"
            @remove="removeWidget(item.id)"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
            @start-link="startLinkPicking(item.id)"
            @open-tigertrade="(p) => densityCtx?.openTigerTrade(p)"
            @open-vataga="(p) => densityCtx?.openVataga(p)"
          />
        </Teleport>
        <Teleport
          :to="`#ws-twap-symbol-body-mount-${item.id}`"
          defer
        >
          <AppWorkspaceTwapSymbolWidget :widget="item" />
        </Teleport>
      </template>
      <template
        v-for="item in densitiesWidgets"
        :key="item.id"
      >
        <Teleport
          :to="`#ws-densities-header-mount-${item.id}`"
          defer
        >
          <AppWorkspaceDensitiesHeader
            :widget="item"
            @remove="removeWidget(item.id)"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
          />
        </Teleport>
        <Teleport
          :to="`#ws-densities-body-mount-${item.id}`"
          defer
        >
          <AppWorkspaceDensitiesWidget
            :widget="item"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
            @open-chart="addChartFromDensity"
            @open-tigertrade="(p) => densityCtx?.openTigerTrade(p)"
            @open-vataga="(p) => densityCtx?.openVataga(p)"
          />
        </Teleport>
      </template>
      <template
        v-for="item in tradesTapeWidgets"
        :key="item.id"
      >
        <Teleport
          :to="`#ws-trades-tape-header-mount-${item.id}`"
          defer
        >
          <AppWorkspaceTradesTapeHeader
            :widget="item"
            @remove="removeWidget(item.id)"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
            @start-link="startLinkPicking(item.id)"
          />
        </Teleport>
        <Teleport
          :to="`#ws-trades-tape-body-mount-${item.id}`"
          defer
        >
          <AppWorkspaceTradesTapeWidget
            :widget="item"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
          />
        </Teleport>
      </template>
      <template
        v-for="item in eventFeedWidgets"
        :key="item.id"
      >
        <Teleport
          :to="`#ws-event-feed-header-mount-${item.id}`"
          defer
        >
          <AppWorkspaceEventFeedHeader
            :widget="item"
            @remove="removeWidget(item.id)"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
            @start-link="startLinkPicking(item.id)"
          />
        </Teleport>
        <Teleport
          :to="`#ws-event-feed-body-mount-${item.id}`"
          defer
        >
          <AppWorkspaceEventFeedWidget
            :widget="item"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
            @open-chart="addChartFromDensity"
            @open-tigertrade="(p) => densityCtx?.openTigerTrade(p)"
            @open-vataga="(p) => densityCtx?.openVataga(p)"
          />
        </Teleport>
      </template>
      <template
        v-for="item in orderBookWidgets"
        :key="item.id"
      >
        <Teleport
          :to="`#ws-orderbook-header-mount-${item.id}`"
          defer
        >
          <AppWorkspaceOrderBookHeader
            :widget="item"
            @remove="removeWidget(item.id)"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
            @start-link="startLinkPicking(item.id)"
            @duplicate="duplicateWidget(item.id)"
          />
        </Teleport>
        <Teleport
          :to="`#ws-orderbook-body-mount-${item.id}`"
          defer
        >
          <AppWorkspaceOrderBookWidget
            :widget="item"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
          />
        </Teleport>
      </template>
      <template
        v-for="item in fundingWidgets"
        :key="item.id"
      >
        <Teleport
          :to="`#ws-funding-header-mount-${item.id}`"
          defer
        >
          <AppWorkspaceFundingHeader
            :widget="item"
            @remove="removeWidget(item.id)"
            @update:config="(patch) => updateWidgetConfig(item.id, patch)"
          />
        </Teleport>
        <Teleport
          :to="`#ws-funding-body-mount-${item.id}`"
          defer
        >
          <AppWorkspaceFundingWidget
            :widget="item"
            @open-chart="addChartFromDensity"
            @open-tigertrade="(p) => densityCtx?.openTigerTrade(p)"
            @open-vataga="(p) => densityCtx?.openVataga(p)"
          />
        </Teleport>
      </template>
    </template>
    <div
      v-if="layout.length === 0"
      class="app-workspaces-canvas__empty"
    >
      <div class="app-workspaces-canvas__empty-hint">
        <svg
          class="app-workspaces-canvas__empty-icon"
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.6"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        ><path d="M12 4.5v15m7.5-7.5h-15" /></svg>
        <span>Правый клик по полю — добавить виджет</span>
      </div>
    </div>

    <div
      v-if="linkPickingId"
      class="ws-link-layer"
      @click="cancelLinkPicking"
      @wheel.prevent="onLinkLayerWheel"
    >
      <div class="ws-link-layer__hint">
        Выберите виджет-мастер · Esc — отмена
      </div>
      <button
        v-for="ov in linkOverlays"
        :key="ov.id"
        type="button"
        class="ws-link-candidate"
        :class="{ 'ws-link-candidate_current': ov.isCurrentMaster }"
        :style="{
          left: `${ov.left}px`,
          top: `${ov.top}px`,
          width: `${ov.width}px`,
          height: `${ov.height}px`,
        }"
        @click.stop="onPickMaster(ov.id)"
      >
        <span class="ws-link-candidate__badge">
          <svg
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          ><path d="M10 13a5 5 0 0 0 7.07 0l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" /><path d="M14 11a5 5 0 0 0-7.07 0l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" /></svg>
          <span class="ws-link-candidate__text">{{ ov.label }}<template v-if="ov.baseAsset"> · {{ ov.baseAsset }}</template></span>
          <span
            v-if="ov.isCurrentMaster"
            class="ws-link-candidate__unlink"
          >Отвязать</span>
        </span>
      </button>
    </div>

    <UiTermPopover
      class="ws-add-widget-menu"
      :open="contextMenu !== null"
      :top="contextMenu?.y ?? 0"
      :left="contextMenu?.x ?? 0"
      :padded="false"
      @close="closeMenu"
    >
      <UiTermMenuItem @click="openPickerFromMenu">
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        ><path d="M12 4.5v15m7.5-7.5h-15" /></svg>
        <span>Добавить виджет</span>
      </UiTermMenuItem>
    </UiTermPopover>

    <Teleport to="body">
      <Transition name="modal">
        <div
          v-if="pickerOpen"
          class="ws-widget-picker-backdrop"
          @click.self="closePicker"
        >
          <div class="ws-widget-picker">
            <header class="ws-widget-picker__head">
              <h2 class="ws-widget-picker__title">Добавить виджет</h2>
              <button
                type="button"
                class="ws-widget-picker__close"
                aria-label="Закрыть"
                @click="closePicker"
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
            <div class="ws-widget-picker__grid">
              <button
                type="button"
                class="ws-widget-card"
                @click="onMenuSelectChart"
              >
                <span class="ws-widget-card__icon">
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M3 3v18h18" />
                    <path d="M7 15l4-6 4 3 5-8" />
                  </svg>
                </span>
                <span class="ws-widget-card__title">График</span>
                <span class="ws-widget-card__desc">Свечной график с настройками</span>
              </button>
              <button
                type="button"
                class="ws-widget-card"
                @click="onMenuSelectSymbolList"
              >
                <span class="ws-widget-card__icon">
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M4 6h16M4 12h16M4 18h10" />
                  </svg>
                </span>
                <span class="ws-widget-card__title">Список монет</span>
                <span class="ws-widget-card__desc">Метрики по символам с сортировкой и watchlist</span>
              </button>
              <button
                type="button"
                class="ws-widget-card"
                @click="onMenuSelectTwapAll"
              >
                <span class="ws-widget-card__icon">
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M3 12h4l3 8 4-16 3 8h4" />
                  </svg>
                </span>
                <span class="ws-widget-card__title">Все TWAP</span>
                <span class="ws-widget-card__desc">Активные TWAP-сделки и лента событий</span>
              </button>
              <button
                type="button"
                class="ws-widget-card"
                @click="onMenuSelectTwapSymbol"
              >
                <span class="ws-widget-card__icon">
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M3 12h4l3 8 4-16 3 8h4" />
                    <circle cx="12" cy="20" r="1.5" fill="currentColor" stroke="none" />
                  </svg>
                </span>
                <span class="ws-widget-card__title">TWAP по монете</span>
                <span class="ws-widget-card__desc">Активные и история TWAP конкретной монеты</span>
              </button>
              <button
                type="button"
                class="ws-widget-card"
                @click="onMenuSelectDensities"
              >
                <span class="ws-widget-card__icon">
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M4 6h9M4 10h6M4 14h7M4 18h5" />
                    <path d="M20 6h-4M20 10h-6M20 14h-5M20 18h-7" />
                  </svg>
                </span>
                <span class="ws-widget-card__title">Плотности</span>
                <span class="ws-widget-card__desc">Плотности в стакане по биржам</span>
              </button>
              <button
                type="button"
                class="ws-widget-card"
                @click="onMenuSelectTradesTape"
              >
                <span class="ws-widget-card__icon">
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M4 7h10M4 12h16M4 17h7" />
                    <path d="M18 6l2 1-2 1" />
                  </svg>
                </span>
                <span class="ws-widget-card__title">Лента сделок</span>
                <span class="ws-widget-card__desc">Поток сделок по монете (Binance Futures)</span>
              </button>
              <button
                type="button"
                class="ws-widget-card"
                @click="onMenuSelectEventFeed"
              >
                <span class="ws-widget-card__icon">
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M4 6h16M4 12h16M4 18h16" />
                    <circle cx="7" cy="6" r="1.4" fill="currentColor" stroke="none" />
                    <circle cx="11" cy="12" r="1.4" fill="currentColor" stroke="none" />
                    <circle cx="9" cy="18" r="1.4" fill="currentColor" stroke="none" />
                  </svg>
                </span>
                <span class="ws-widget-card__title">Лента событий</span>
                <span class="ws-widget-card__desc">Плотности, импульсы, уровни и TWAP с фильтром по монете</span>
              </button>
              <button
                type="button"
                class="ws-widget-card"
                @click="onMenuSelectOrderBook"
              >
                <span class="ws-widget-card__icon">
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M4 5h11M4 8h7M4 11h13" />
                    <path d="M4 14h9M4 17h6M4 20h12" />
                  </svg>
                </span>
                <span class="ws-widget-card__title">Стакан</span>
                <span class="ws-widget-card__desc">Биржевой стакан (DOM) с объёмом в $ — Binance, Bybit, OKX</span>
              </button>
              <button
                type="button"
                class="ws-widget-card"
                @click="onMenuSelectFunding"
              >
                <span class="ws-widget-card__icon">
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M12 2v20M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6" />
                  </svg>
                </span>
                <span class="ws-widget-card__title">Фандинг</span>
                <span class="ws-widget-card__desc">Ставки фандинга по всем монетам с обратным отсчётом — Binance, Bybit, OKX</span>
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-workspaces-canvas {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
    overflow: hidden;
    position: relative;
    background: transparent;
  }

  & .app-workspaces-canvas__empty {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    pointer-events: none;
  }

  & .app-workspaces-canvas__empty-hint {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
    color: var(--app-muted);
    font-size: 14px;
  }

  & .app-workspaces-canvas__empty-icon {
    width: 28px;
    height: 28px;
    opacity: 0.5;
  }

  & .app-workspaces-canvas__grid-host {
    flex: 1;
    min-height: 0;
    overflow-x: hidden;
    overflow-y: auto;
    overflow-anchor: none;
    scrollbar-gutter: stable;
    background: transparent;
    position: relative;
  }

  & .app-workspaces-canvas__grid-host .grid-stack-item > .grid-stack-item-content {
    overflow: hidden;
  }

  & .app-workspaces-canvas__grid-host .grid-stack-item.ws-widget-active > .grid-stack-item-content {
    border-radius: 10px;
    outline: 1px solid color-mix(in srgb, var(--app-accent), transparent 45%);
    outline-offset: -1px;
  }

  & .app-workspaces-canvas__grid-host.ws-dragging .grid-stack-placeholder {
    display: none;
  }

  & .app-workspaces-canvas__grid-host .ws-drag-preview {
    position: absolute;
    z-index: 2;
    pointer-events: none;
    box-sizing: border-box;
    border: 2px dashed var(--app-accent);
    background: color-mix(in srgb, var(--app-accent), transparent 88%);
    border-radius: 8px;
  }

  & .app-workspaces-canvas__grid-host .ws-dock {
    position: absolute;
    z-index: 3;
    pointer-events: none;
  }

  & .app-workspaces-canvas__grid-host .ws-dock__arrow {
    position: absolute;
    left: 50%;
    top: 50%;
    width: 38px;
    height: 38px;
    background: color-mix(in srgb, var(--app-surface-strong), transparent 6%);
  }

  & .app-workspaces-canvas__grid-host .ws-dock__arrow--top {
    clip-path: polygon(50% 0, 100% 100%, 0 100%);
    transform: translate(-50%, calc(-50% - 48px));
  }

  & .app-workspaces-canvas__grid-host .ws-dock__arrow--bottom {
    clip-path: polygon(0 0, 100% 0, 50% 100%);
    transform: translate(-50%, calc(-50% + 48px));
  }

  & .app-workspaces-canvas__grid-host .ws-dock__arrow--left {
    clip-path: polygon(0 50%, 100% 0, 100% 100%);
    transform: translate(calc(-50% - 48px), -50%);
  }

  & .app-workspaces-canvas__grid-host .ws-dock__arrow--right {
    clip-path: polygon(0 0, 100% 50%, 0 100%);
    transform: translate(calc(-50% + 48px), -50%);
  }

  & .app-workspaces-canvas__grid-host .ws-dock__arrow--active {
    background: var(--app-accent);
  }

  & .app-workspaces-canvas__grid-host.ws-interacting {
    :is(
      .ws-chart__body,
      .ws-symbol-list__body,
      .ws-twap-all__body,
      .ws-twap-symbol__body,
      .ws-densities__body,
      .ws-trades-tape-shell__body,
      .ws-event-feed-shell__body,
      .ws-orderbook-shell__body,
      .ws-funding-shell__body
    ) {
      visibility: hidden;
    }
  }

  & .grid-stack-item > .ui-resizable-nw,
  & .grid-stack-item > .ui-resizable-ne,
  & .grid-stack-item > .ui-resizable-sw,
  & .grid-stack-item > .ui-resizable-se {
    width: 10px;
    height: 10px;
    background-image: none;
  }

  & .grid-stack-item > .ui-resizable-nw,
  & .grid-stack-item > .ui-resizable-se {
    cursor: nwse-resize;
  }

  & .grid-stack-item > .ui-resizable-ne,
  & .grid-stack-item > .ui-resizable-sw {
    cursor: nesw-resize;
  }

  & .grid-stack-item > .ui-resizable-n,
  & .grid-stack-item > .ui-resizable-s {
    cursor: ns-resize;
  }

  & .grid-stack-item > .ui-resizable-e,
  & .grid-stack-item > .ui-resizable-w {
    cursor: ew-resize;
  }

  & .ws-link-layer {
    position: absolute;
    inset: 0;
    z-index: 60;
    background: color-mix(in srgb, var(--app-backdrop-base), transparent 45%);
    cursor: pointer;
  }

  & .ws-link-layer__hint {
    position: absolute;
    bottom: 16px;
    left: 50%;
    transform: translateX(-50%);
    z-index: 5;
    padding: 8px 14px;
    background: var(--app-surface-strong);
    border: 1px solid var(--app-accent);
    border-radius: 8px;
    color: var(--app-text);
    font-size: 13px;
    font-weight: 600;
    white-space: nowrap;
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45);
    pointer-events: none;
  }

  & .ws-link-candidate {
    position: absolute;
    margin: 0;
    padding: 0;
    border: 2px solid var(--app-accent);
    border-radius: 10px;
    background: rgb(var(--app-overlay-rgb) / 0.06);
    box-shadow: 0 0 0 9999px transparent;
    cursor: pointer;
    overflow: hidden;
    transition: background 100ms ease, border-color 100ms ease;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 0.12);
      border-color: var(--app-accent);
    }
  }

  & .ws-link-candidate_current {
    border-style: dashed;
    border-color: var(--app-danger);

    &:hover {
      border-color: var(--app-danger);
      background: color-mix(in srgb, var(--app-danger), transparent 86%);
    }
  }

  & .ws-link-candidate__badge {
    position: absolute;
    top: 8px;
    left: 8px;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 5px 9px;
    background: var(--app-surface-strong);
    border: 1px solid var(--app-border);
    border-radius: 7px;
    color: var(--app-text);
    font-size: 12px;
    font-weight: 600;
    pointer-events: none;

    & > svg {
      width: 14px;
      height: 14px;
      color: var(--app-accent);
      flex-shrink: 0;
    }
  }

  & .ws-link-candidate__text {
    white-space: nowrap;
  }

  & .ws-link-candidate__unlink {
    margin-left: 6px;
    padding: 3px 8px;
    border: 1px solid var(--app-danger);
    border-radius: 5px;
    background: color-mix(in srgb, var(--app-danger), transparent 86%);
    color: var(--app-danger);
    pointer-events: auto;
    cursor: pointer;
    transition: background 100ms ease, color 100ms ease;

    &:hover {
      background: var(--app-danger);
      color: #fff;
    }
  }

  & .ws-widget-mount {
    width: 100%;
    height: 100%;
    display: flex;
  }

  & .ws-chart,
  & .ws-symbol-list,
  & .ws-twap-all,
  & .ws-twap-symbol,
  & .ws-densities,
  & .ws-trades-tape-shell,
  & .ws-event-feed-shell,
  & .ws-orderbook-shell,
  & .ws-funding-shell,
  & .ws-placeholder {
    user-select: none;
    -webkit-user-select: none;
  }

  & input,
  & textarea {
    user-select: text;
    -webkit-user-select: text;
  }

  & .ws-chart {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--app-surface);
    border: 1px solid var(--grid-separator-color);
    border-radius: 10px;
    overflow: hidden;
    box-sizing: border-box;
  }

  & .ws-chart__header {
    display: flex;
    align-items: stretch;
    min-width: 0;
    overflow: hidden;
    padding: 4px 6px;
    border-bottom: 1px solid var(--grid-separator-color);
    cursor: grab;
    flex-shrink: 0;
    user-select: none;

    &:active {
      cursor: grabbing;
    }
  }

  & .ws-chart__header-mount {
    display: flex;
    width: 100%;
    height: 100%;
  }

  & .ws-chart__body {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
  }

  & .ws-symbol-list {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--app-surface);
    border: 1px solid var(--grid-separator-color);
    border-radius: 10px;
    overflow: hidden;
    box-sizing: border-box;
  }

  & .ws-symbol-list__header {
    display: flex;
    align-items: stretch;
    padding: 4px 6px;
    border-bottom: 1px solid var(--grid-separator-color);
    cursor: grab;
    flex-shrink: 0;
    user-select: none;

    &:active {
      cursor: grabbing;
    }
  }

  & .ws-symbol-list__header-mount {
    display: flex;
    width: 100%;
    height: 100%;
  }

  & .ws-symbol-list__body {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
  }

  & .ws-twap-all {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--app-surface);
    border: 1px solid var(--grid-separator-color);
    border-radius: 10px;
    overflow: hidden;
    box-sizing: border-box;
  }

  & .ws-twap-all__header {
    display: flex;
    align-items: stretch;
    padding: 4px 6px;
    border-bottom: 1px solid var(--grid-separator-color);
    cursor: grab;
    flex-shrink: 0;
    user-select: none;

    &:active {
      cursor: grabbing;
    }
  }

  & .ws-twap-all__header-mount {
    display: flex;
    width: 100%;
    height: 100%;
  }

  & .ws-twap-all__body {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
  }

  & .ws-twap-symbol {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--app-surface);
    border: 1px solid var(--grid-separator-color);
    border-radius: 10px;
    overflow: hidden;
    box-sizing: border-box;
  }

  & .ws-twap-symbol__header {
    display: flex;
    align-items: stretch;
    padding: 4px 6px;
    border-bottom: 1px solid var(--grid-separator-color);
    cursor: grab;
    flex-shrink: 0;
    user-select: none;

    &:active {
      cursor: grabbing;
    }
  }

  & .ws-twap-symbol__header-mount {
    display: flex;
    width: 100%;
    height: 100%;
  }

  & .ws-twap-symbol__body {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
  }

  & .ws-densities {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--app-surface);
    border: 1px solid var(--grid-separator-color);
    border-radius: 10px;
    overflow: hidden;
    box-sizing: border-box;
  }

  & .ws-densities__header {
    display: flex;
    align-items: stretch;
    padding: 4px 6px;
    border-bottom: 1px solid var(--grid-separator-color);
    cursor: grab;
    flex-shrink: 0;
    user-select: none;

    &:active {
      cursor: grabbing;
    }
  }

  & .ws-densities__header-mount {
    display: flex;
    width: 100%;
    height: 100%;
  }

  & .ws-densities__body {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
  }

  & .ws-trades-tape-shell {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--app-surface);
    border: 1px solid var(--grid-separator-color);
    border-radius: 10px;
    overflow: hidden;
    box-sizing: border-box;
  }

  & .ws-trades-tape-shell__header {
    display: flex;
    align-items: stretch;
    padding: 4px 6px;
    border-bottom: 1px solid var(--grid-separator-color);
    cursor: grab;
    flex-shrink: 0;
    user-select: none;

    &:active {
      cursor: grabbing;
    }
  }

  & .ws-trades-tape-shell__header-mount {
    display: flex;
    width: 100%;
    height: 100%;
  }

  & .ws-trades-tape-shell__body {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
  }

  & .ws-event-feed-shell {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--app-surface);
    border: 1px solid var(--grid-separator-color);
    border-radius: 10px;
    overflow: hidden;
    box-sizing: border-box;
  }

  & .ws-event-feed-shell__header {
    display: flex;
    align-items: stretch;
    padding: 4px 6px;
    border-bottom: 1px solid var(--grid-separator-color);
    cursor: grab;
    flex-shrink: 0;
    user-select: none;

    &:active {
      cursor: grabbing;
    }
  }

  & .ws-event-feed-shell__header-mount {
    display: flex;
    width: 100%;
    height: 100%;
  }

  & .ws-event-feed-shell__body {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
  }

  & .ws-orderbook-shell {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--app-surface);
    border: 1px solid var(--grid-separator-color);
    border-radius: 10px;
    overflow: hidden;
    box-sizing: border-box;
  }

  & .ws-orderbook-shell__header {
    display: flex;
    align-items: stretch;
    padding: 4px 6px;
    border-bottom: 1px solid var(--grid-separator-color);
    cursor: grab;
    flex-shrink: 0;
    user-select: none;

    &:active {
      cursor: grabbing;
    }
  }

  & .ws-orderbook-shell__header-mount {
    display: flex;
    width: 100%;
    height: 100%;
  }

  & .ws-orderbook-shell__body {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
  }

  & .ws-funding-shell {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--app-surface);
    border: 1px solid var(--grid-separator-color);
    border-radius: 10px;
    overflow: hidden;
    box-sizing: border-box;
  }

  & .ws-funding-shell__header {
    display: flex;
    align-items: stretch;
    padding: 4px 6px;
    border-bottom: 1px solid var(--grid-separator-color);
    cursor: grab;
    flex-shrink: 0;
    user-select: none;

    &:active {
      cursor: grabbing;
    }
  }

  & .ws-funding-shell__header-mount {
    display: flex;
    width: 100%;
    height: 100%;
  }

  & .ws-funding-shell__body {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
  }

  & .ws-placeholder {
    width: 100%;
    height: 100%;
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 4px;
    background: var(--app-surface);
    border: 1px solid var(--grid-separator-color);
    border-radius: 10px;
    color: var(--app-text);
    font-size: 14px;
    user-select: none;
    box-sizing: border-box;
  }

  & .ws-placeholder__title {
    font-weight: 600;
  }

  & .ws-placeholder__hint {
    color: var(--app-muted);
    font-size: 11px;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  }

  & .ws-placeholder__remove {
    position: absolute;
    top: 6px;
    right: 6px;
    width: 22px;
    height: 22px;
    padding: 0;
    border: none;
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    line-height: 1;
    border-radius: 6px;
    display: inline-flex;
    align-items: center;
    justify-content: center;

    & > svg {
      width: 14px;
      height: 14px;
      display: block;
    }

    &:hover {
      color: var(--app-text);
      background: var(--app-surface-strong);
    }
  }

}

.ws-add-widget-menu svg {
  color: var(--app-accent);
}

.ws-widget-picker-backdrop {
  position: fixed;
  inset: 0;
  z-index: 230;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: color-mix(in srgb, var(--app-backdrop-base), transparent 30%);
  backdrop-filter: blur(2px);
}

.ws-widget-picker {
  width: 100%;
  max-width: 720px;
  max-height: calc(100vh - 80px);
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: 12px;
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.5);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.ws-widget-picker__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 18px;
  border-bottom: 1px solid var(--app-border);
}

.ws-widget-picker__title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--app-text);
}

.ws-widget-picker__close {
  width: 26px;
  height: 26px;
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
    width: 16px;
    height: 16px;
  }

  &:hover {
    color: var(--app-text);
    background: rgb(var(--app-overlay-rgb) / 0.06);
  }
}

.ws-widget-picker__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 10px;
  padding: 18px;
  overflow-y: auto;
}

.ws-widget-card {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding: 14px;
  background: rgb(var(--app-overlay-rgb) / 0.03);
  border: 1px solid var(--app-border);
  border-radius: 10px;
  cursor: pointer;
  font: inherit;
  text-align: left;
  color: var(--app-text);
  transition: border-color 120ms ease, background 120ms ease, transform 120ms ease;

  &:hover {
    border-color: var(--app-accent);
    background: rgb(var(--app-overlay-rgb) / 0.06);
  }

  &:active {
    transform: scale(0.98);
  }
}

.ws-widget-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  border-radius: 8px;
  background: rgba(245, 158, 11, 0.12);
  color: var(--app-accent);
  margin-bottom: 4px;

  & > svg {
    width: 20px;
    height: 20px;
  }
}

.ws-widget-card__title {
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text);
}

.ws-widget-card__desc {
  font-size: 12px;
  color: var(--app-muted);
  line-height: 1.4;
}
</style>
