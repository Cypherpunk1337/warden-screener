<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useIsMobile } from '@/shared/composables/useIsMobile'

export type SidePanelTabId = 'twap' | 'tape'

export interface SidePanelTab {
  id: SidePanelTabId
  label: string
}

interface Props {
  tabs: SidePanelTab[]
  activeTab: SidePanelTabId
  storageKey: string
  initialWidth: number
  minWidth: number
  twapFiltersOpen?: boolean
  twapFiltersActive?: boolean
  tapeSettingsOpen?: boolean
  tapeSettingsActive?: boolean
}

const props = defineProps<Props>()

const isMobile = useIsMobile()

const emit = defineEmits<{
  'update:activeTab': [id: SidePanelTabId]
  closeTab: [id: SidePanelTabId]
  reorderTabs: [order: SidePanelTabId[]]
  tabAction: [tabId: SidePanelTabId, action: 'toggle-filters' | 'toggle-settings']
}>()

const STORAGE_PREFIX = 'chart-side-panel-width:'

const loadStoredWidth = (): number => {
  if (typeof window === 'undefined') return props.initialWidth
  const raw = window.localStorage.getItem(`${STORAGE_PREFIX}${props.storageKey}`)
  if (!raw) return props.initialWidth
  const value = Number(raw)
  return Number.isFinite(value) && value > 0 ? value : props.initialWidth
}

const computeMaxWidth = (): number => {
  if (typeof window === 'undefined') return props.initialWidth * 2
  return Math.floor(window.innerWidth * 0.6)
}

const clampWidth = (value: number): number => {
  const max = computeMaxWidth()
  return Math.max(props.minWidth, Math.min(max, value))
}

const width = ref(clampWidth(loadStoredWidth()))

const isResizing = ref(false)
let resizeStartX = 0
let resizeStartWidth = 0
let resizePointerId: number | null = null
let resizeHandleEl: HTMLElement | null = null

const onResizePointerDown = (event: PointerEvent): void => {
  if (event.button !== 0) return
  resizeStartX = event.clientX
  resizeStartWidth = width.value
  resizePointerId = event.pointerId
  resizeHandleEl = event.currentTarget as HTMLElement
  resizeHandleEl.setPointerCapture(event.pointerId)
  isResizing.value = true
  event.preventDefault()
}

const onResizePointerMove = (event: PointerEvent): void => {
  if (!isResizing.value || resizePointerId !== event.pointerId) return
  const delta = resizeStartX - event.clientX
  width.value = clampWidth(resizeStartWidth + delta)
}

const onResizePointerUp = (event: PointerEvent): void => {
  if (resizePointerId !== event.pointerId) return
  isResizing.value = false
  if (resizeHandleEl) {
    try {
      resizeHandleEl.releasePointerCapture(event.pointerId)
    } catch {
      // ignore
    }
  }
  resizeHandleEl = null
  resizePointerId = null
  if (typeof window !== 'undefined') {
    window.localStorage.setItem(`${STORAGE_PREFIX}${props.storageKey}`, String(Math.round(width.value)))
  }
}

const onWindowResize = (): void => {
  width.value = clampWidth(width.value)
}

if (typeof window !== 'undefined') {
  window.addEventListener('resize', onWindowResize)
}

onBeforeUnmount(() => {
  if (typeof window !== 'undefined') {
    window.removeEventListener('resize', onWindowResize)
  }
})

const onTabClick = (id: SidePanelTabId): void => {
  if (id !== props.activeTab) emit('update:activeTab', id)
}

const onTabClose = (event: MouseEvent, id: SidePanelTabId): void => {
  event.stopPropagation()
  emit('closeTab', id)
}

const draggedTabId = ref<SidePanelTabId | null>(null)
const dropTargetTabId = ref<SidePanelTabId | null>(null)

const onTabDragStart = (event: DragEvent, id: SidePanelTabId): void => {
  draggedTabId.value = id
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', id)
  }
}

const onTabDragOver = (event: DragEvent, overId: SidePanelTabId): void => {
  if (!draggedTabId.value || draggedTabId.value === overId) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
  if (dropTargetTabId.value !== overId) dropTargetTabId.value = overId
}

const onTabDrop = (event: DragEvent, dropOnId: SidePanelTabId): void => {
  event.preventDefault()
  const src = draggedTabId.value
  draggedTabId.value = null
  dropTargetTabId.value = null
  if (!src || src === dropOnId) return
  const order = props.tabs.map((t) => t.id)
  const fromIdx = order.indexOf(src)
  const toIdx = order.indexOf(dropOnId)
  if (fromIdx === -1 || toIdx === -1) return
  order.splice(fromIdx, 1)
  order.splice(toIdx, 0, src)
  emit('reorderTabs', order)
}

const onTabDragEnd = (): void => {
  draggedTabId.value = null
  dropTargetTabId.value = null
}
</script>

<template>
  <div
    class="chart-side-panel"
    :class="{ 'chart-side-panel_resizing': isResizing, 'chart-side-panel_stacked': isMobile }"
    :style="isMobile ? undefined : { flexBasis: width + 'px', width: width + 'px' }"
  >
    <div
      v-if="!isMobile"
      class="chart-side-panel__resize"
      @pointerdown="onResizePointerDown"
      @pointermove="onResizePointerMove"
      @pointerup="onResizePointerUp"
      @pointercancel="onResizePointerUp"
    />
    <div class="chart-side-panel__tabs">
      <div
        v-for="tab in props.tabs"
        :key="tab.id"
        class="chart-side-panel__tab"
        :class="{
          'chart-side-panel__tab_active': tab.id === props.activeTab,
          'chart-side-panel__tab_dragging': draggedTabId === tab.id,
          'chart-side-panel__tab_drop-target': dropTargetTabId === tab.id && draggedTabId !== tab.id,
          [`chart-side-panel__tab_${tab.id}`]: true,
        }"
        draggable="true"
        @click="onTabClick(tab.id)"
        @dragstart="(e) => onTabDragStart(e, tab.id)"
        @dragover="(e) => onTabDragOver(e, tab.id)"
        @drop="(e) => onTabDrop(e, tab.id)"
        @dragend="onTabDragEnd"
      >
        <span class="chart-side-panel__tab-icon" aria-hidden="true">
          <svg
            v-if="tab.id === 'twap'"
            viewBox="0 0 16 16"
            fill="none"
          >
            <path
              d="M2 11.5 5 8l2.5 1.5L10 5l4 4.5"
              stroke="currentColor"
              stroke-width="1.4"
              stroke-linecap="round"
              stroke-linejoin="round"
            />
          </svg>
          <svg
            v-else
            viewBox="0 0 16 16"
            fill="none"
          >
            <path
              d="M2.5 4h11M2.5 8h11M2.5 12h7"
              stroke="currentColor"
              stroke-width="1.4"
              stroke-linecap="round"
            />
          </svg>
        </span>
        <span class="chart-side-panel__tab-label">{{ tab.label }}</span>
        <button
          v-if="tab.id === 'twap'"
          type="button"
          class="chart-side-panel__tab-action"
          :class="{
            'chart-side-panel__tab-action_open': props.twapFiltersOpen,
            'chart-side-panel__tab-action_on': props.twapFiltersActive,
          }"
          draggable="false"
          aria-label="Фильтры TWAP"
          @click.stop="emit('tabAction', tab.id, 'toggle-filters')"
          @dragstart.stop.prevent
        >
          <svg viewBox="0 0 24 24" fill="none" aria-hidden="true">
            <circle
              cx="12"
              cy="12"
              r="3"
              stroke="currentColor"
              stroke-width="1.6"
            />
            <path
              d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1A1.7 1.7 0 0 0 4.6 9a1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9A1.7 1.7 0 0 0 10 3.1V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1Z"
              stroke="currentColor"
              stroke-width="1.6"
              stroke-linecap="round"
              stroke-linejoin="round"
            />
          </svg>
          <span
            v-if="props.twapFiltersActive"
            class="chart-side-panel__tab-action-dot"
            aria-hidden="true"
          />
        </button>
        <button
          v-if="tab.id === 'tape'"
          type="button"
          class="chart-side-panel__tab-action"
          :class="{
            'chart-side-panel__tab-action_open': props.tapeSettingsOpen,
            'chart-side-panel__tab-action_on': props.tapeSettingsActive,
          }"
          draggable="false"
          aria-label="Настройки ленты"
          @click.stop="emit('tabAction', tab.id, 'toggle-settings')"
          @dragstart.stop.prevent
        >
          <svg viewBox="0 0 24 24" fill="none" aria-hidden="true">
            <circle
              cx="12"
              cy="12"
              r="3"
              stroke="currentColor"
              stroke-width="1.6"
            />
            <path
              d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1A1.7 1.7 0 0 0 4.6 9a1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9A1.7 1.7 0 0 0 10 3.1V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1Z"
              stroke="currentColor"
              stroke-width="1.6"
              stroke-linecap="round"
              stroke-linejoin="round"
            />
          </svg>
          <span
            v-if="props.tapeSettingsActive"
            class="chart-side-panel__tab-action-dot"
            aria-hidden="true"
          />
        </button>
        <button
          type="button"
          class="chart-side-panel__tab-close"
          draggable="false"
          :aria-label="`Закрыть ${tab.label}`"
          @click="(e) => onTabClose(e, tab.id)"
          @dragstart.stop.prevent
        >
          <svg viewBox="0 0 12 12" fill="none" aria-hidden="true">
            <path
              d="M3 3l6 6M9 3l-6 6"
              stroke="currentColor"
              stroke-width="1.4"
              stroke-linecap="round"
            />
          </svg>
        </button>
      </div>
    </div>
    <div class="chart-side-panel__body">
      <div
        v-show="props.activeTab === 'twap'"
        class="chart-side-panel__pane"
      >
        <slot name="twap" />
      </div>
      <div
        v-show="props.activeTab === 'tape'"
        class="chart-side-panel__pane"
      >
        <slot name="tape" />
      </div>
    </div>
  </div>
</template>

<style lang="scss">
.chart-side-panel {
  position: relative;
  flex: 0 0 auto;
  display: flex;
  flex-direction: column;
  background: var(--app-surface);
  border-left: 1px solid var(--app-border);
  font-size: 12px;
  overflow: hidden;
  min-width: 0;
}

.chart-side-panel_stacked {
  flex: 0 0 45%;
  border-left: 0;
  border-top: 1px solid var(--app-border);
}

.chart-side-panel_resizing {
  user-select: none;
  -webkit-user-select: none;
}

.chart-side-panel__resize {
  position: absolute;
  top: 0;
  bottom: 0;
  left: -3px;
  width: 6px;
  cursor: ew-resize;
  z-index: 5;
  touch-action: none;

  &:hover {
    background: color-mix(in srgb, var(--app-accent), transparent 75%);
  }
}

.chart-side-panel__tabs {
  display: flex;
  align-items: stretch;
  gap: 0;
  flex-shrink: 0;
  background: color-mix(in srgb, var(--app-surface), black 14%);
  border-bottom: 1px solid var(--app-border);
  padding: 0;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;

  &::-webkit-scrollbar { display: none; }
}

.chart-side-panel__tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 10px 0 12px;
  border: none;
  background: transparent;
  color: color-mix(in srgb, var(--app-muted), transparent 15%);
  font-size: 12px;
  cursor: grab;
  user-select: none;
  -webkit-user-select: none;
  white-space: nowrap;
  transition: background 0.12s ease, color 0.12s ease;

  &:active { cursor: grabbing; }

  & + & {
    border-left: 1px solid color-mix(in srgb, var(--app-border), transparent 50%);
  }

  &::after {
    content: '';
    position: absolute;
    left: 8px;
    right: 8px;
    bottom: 0;
    height: 2px;
    background: transparent;
    border-radius: 2px;
    transition: background 0.12s ease;
  }

  &:hover {
    color: var(--app-text);
    background: color-mix(in srgb, var(--app-surface), black 6%);

    .chart-side-panel__tab-close {
      opacity: 1;
    }
  }
}

.chart-side-panel__tab_dragging {
  opacity: 0.5;
}

.chart-side-panel__tab_drop-target {
  background: color-mix(in srgb, var(--app-accent), transparent 80%);

  &::before {
    content: '';
    position: absolute;
    left: 0;
    top: 4px;
    bottom: 4px;
    width: 2px;
    background: var(--app-accent);
    border-radius: 2px;
  }
}

.chart-side-panel__tab_active {
  background: var(--app-surface);
  color: var(--app-text);
  font-weight: 600;

  &::after {
    background: var(--app-accent);
  }

  &:hover {
    background: var(--app-surface);
  }

  .chart-side-panel__tab-icon {
    color: var(--app-accent);
  }

  .chart-side-panel__tab-close {
    opacity: 1;
  }
}

.chart-side-panel__tab-icon {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
  color: color-mix(in srgb, var(--app-muted), transparent 20%);

  svg {
    width: 14px;
    height: 14px;
    display: block;
  }
}

.chart-side-panel__tab-label {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  letter-spacing: 0.02em;
}

.chart-side-panel__tab-close {
  flex-shrink: 0;
  width: 18px;
  height: 18px;
  padding: 0;
  border: none;
  background: transparent;
  color: color-mix(in srgb, var(--app-muted), transparent 25%);
  cursor: pointer;
  border-radius: 4px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-family: inherit;
  opacity: 0;
  transition: opacity 0.12s ease, background 0.12s ease, color 0.12s ease;

  svg {
    width: 10px;
    height: 10px;
    display: block;
  }

  &:hover {
    color: #fff;
    background: var(--app-danger);
    opacity: 1;
  }
}

.chart-side-panel__tab-action {
  position: relative;
  flex-shrink: 0;
  width: 18px;
  height: 18px;
  margin-right: 2px;
  padding: 0;
  border: none;
  background: transparent;
  color: rgb(var(--app-overlay-rgb) / 0.35);
  cursor: pointer;
  border-radius: 4px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-family: inherit;
  opacity: 0;
  transition: opacity 0.12s ease, background 0.12s ease, color 0.12s ease;

  svg {
    width: 11px;
    height: 11px;
    display: block;
  }

  &:hover {
    color: rgb(var(--app-overlay-rgb) / 0.75);
    background: rgb(var(--app-overlay-rgb) / 0.06);
    opacity: 1;
  }

  &_open {
    opacity: 1;
    color: rgb(var(--app-overlay-rgb) / 0.85);
    background: rgb(var(--app-overlay-rgb) / 0.06);
  }

  &_on {
    opacity: 1;
    color: var(--app-accent);
  }
}

.chart-side-panel__tab-action-dot {
  position: absolute;
  top: 2px;
  right: 2px;
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--app-accent);
  pointer-events: none;
}

.chart-side-panel__tab_active .chart-side-panel__tab-action,
.chart-side-panel__tab:hover .chart-side-panel__tab-action {
  opacity: 1;
}

.chart-side-panel__body {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.chart-side-panel__pane {
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
</style>
