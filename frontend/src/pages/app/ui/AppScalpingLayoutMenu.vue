<script setup lang="ts">
import { computed, ref } from 'vue'
import { UiTermButton, UiTermPopover, UiTermSegmented, UiTermSwitch, type UiTermSegment } from '@/shared/ui/terminal'
import { SCALPING_CHARTS_PER_COLUMN_OPTIONS, useScalpingLayout } from '../model/scalping/useScalpingLayout'
import type { ScalpingColumnKey } from '../model/scalping/mock'

const MENU_WIDTH = 260

const { state, columnTitle, setVisible, moveColumn, setChartsPerColumn, reset } = useScalpingLayout()

const triggerRef = ref<HTMLElement | null>(null)
const isOpen = ref(false)
const position = ref<{ top: number; left: number }>({ top: 0, left: 0 })

const toggle = (): void => {
  if (isOpen.value) {
    isOpen.value = false
    return
  }
  const rect = triggerRef.value?.getBoundingClientRect()
  if (rect) position.value = { top: rect.bottom + 4, left: rect.right - MENU_WIDTH }
  isOpen.value = true
}

const chartOptions: UiTermSegment[] = SCALPING_CHARTS_PER_COLUMN_OPTIONS.map((value) => ({ value: String(value), label: String(value) }))

const chartsValue = computed(() => String(state.chartsPerColumn))

const draggingKey = ref<ScalpingColumnKey | null>(null)
const dragOverIndex = ref<number | null>(null)

const onDragStart = (event: DragEvent, key: ScalpingColumnKey): void => {
  draggingKey.value = key
  event.dataTransfer?.setData('text/plain', key)
  if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move'
}

const onDragOver = (event: DragEvent, index: number): void => {
  if (draggingKey.value === null) return
  event.preventDefault()
  dragOverIndex.value = index
}

const onDrop = (index: number): void => {
  if (draggingKey.value !== null) moveColumn(draggingKey.value, index)
  onDragEnd()
}

const onDragEnd = (): void => {
  draggingKey.value = null
  dragOverIndex.value = null
}
</script>

<template>
  <button
    ref="triggerRef"
    type="button"
    class="scalping-layout-menu__trigger"
    :class="{ 'scalping-layout-menu__trigger_open': isOpen }"
    data-testid="scalping-layout-open"
    @click="toggle"
  >
    <svg
      class="scalping-layout-menu__trigger-icon"
      viewBox="0 0 16 16"
      fill="none"
      aria-hidden="true"
    >
      <rect x="1.5" y="1.5" width="5" height="13" rx="1" stroke="currentColor" stroke-width="1.3" />
      <rect x="9.5" y="1.5" width="5" height="5.5" rx="1" stroke="currentColor" stroke-width="1.3" />
      <rect x="9.5" y="9" width="5" height="5.5" rx="1" stroke="currentColor" stroke-width="1.3" />
    </svg>
    <span>Раскладка</span>
  </button>
  <UiTermPopover
    :open="isOpen"
    :top="position.top"
    :left="position.left"
    :width="`${MENU_WIDTH}px`"
    @close="isOpen = false"
  >
    <div
      class="scalping-layout-menu"
      data-testid="scalping-layout-menu"
    >
      <div class="scalping-layout-menu__title">Блоки</div>
      <ul class="scalping-layout-menu__list">
        <li
          v-for="(column, index) in state.columns"
          :key="column.key"
          class="scalping-layout-menu__row"
          :class="{
            'scalping-layout-menu__row_dragging': draggingKey === column.key,
            'scalping-layout-menu__row_over': dragOverIndex === index && draggingKey !== column.key,
          }"
          draggable="true"
          @dragstart="onDragStart($event, column.key)"
          @dragover="onDragOver($event, index)"
          @drop.prevent="onDrop(index)"
          @dragend="onDragEnd"
        >
          <span
            class="scalping-layout-menu__handle"
            aria-hidden="true"
          >⋮⋮</span>
          <UiTermSwitch
            :model-value="column.visible"
            :label="columnTitle(column.key)"
            variant="inline"
            @update:model-value="setVisible(column.key, $event)"
          />
        </li>
      </ul>
      <div class="scalping-layout-menu__title">Графиков под лентой</div>
      <UiTermSegmented
        :model-value="chartsValue"
        :options="chartOptions"
        variant="toggle"
        block
        @update:model-value="setChartsPerColumn(Number($event))"
      />
      <UiTermButton
        size="sm"
        class="scalping-layout-menu__reset"
        @click="reset"
      >
        Сбросить по умолчанию
      </UiTermButton>
    </div>
  </UiTermPopover>
</template>

<style scoped lang="scss">
.scalping-layout-menu__trigger {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 24px;
  padding: 0 10px;
  border: 1px solid transparent;
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-text);
  font: inherit;
  font-size: 14px;
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;

  &:hover {
    background: var(--app-surface-strong);
  }

  & > span {
    position: relative;
    top: -1px;
  }
}

.scalping-layout-menu__trigger_open {
  background: rgb(var(--app-overlay-rgb) / 10%);
}

.scalping-layout-menu__trigger-icon {
  position: relative;
  top: -1px;
  width: 14px;
  height: 14px;
  flex-shrink: 0;
}

.scalping-layout-menu {
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 12px;
}

.scalping-layout-menu__title {
  color: var(--app-muted);
  font-size: 11px;
}

.scalping-layout-menu__list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.scalping-layout-menu__row {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 3px 4px;
  border: 1px solid transparent;
  border-radius: 3px;
  cursor: grab;

  &:hover {
    background: rgb(var(--app-overlay-rgb) / 5%);
  }
}

.scalping-layout-menu__row_dragging {
  opacity: 0.4;
}

.scalping-layout-menu__row_over {
  border-color: rgb(var(--app-overlay-rgb) / 20%);
}

.scalping-layout-menu__handle {
  color: var(--app-muted);
  font-size: 11px;
  letter-spacing: -2px;
  user-select: none;
}

.scalping-layout-menu__reset {
  align-self: flex-start;
}
</style>
