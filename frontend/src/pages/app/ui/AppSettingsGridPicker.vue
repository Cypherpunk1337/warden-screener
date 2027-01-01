<script setup lang="ts">
import { computed, ref } from 'vue'
import { GRID_MIN_CELLS, type GridSize } from '../model/state'

interface Props {
  modelValue: GridSize
  maxDim: number
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:modelValue': [value: GridSize]
}>()

const hoverCol = ref<number | null>(null)
const hoverRow = ref<number | null>(null)

const selected = computed(() => {
  const [colsRaw, rowsRaw] = props.modelValue.split('x')
  const cols = Number(colsRaw)
  const rows = Number(rowsRaw)
  return {
    cols: Number.isFinite(cols) ? cols : 0,
    rows: Number.isFinite(rows) ? rows : 0,
  }
})

const dims = computed(() => Array.from({ length: props.maxDim }, (_, i) => i + 1))

const captionCols = computed(() => hoverCol.value ?? selected.value.cols)
const captionRows = computed(() => hoverRow.value ?? selected.value.rows)
const captionCount = computed(() => captionCols.value * captionRows.value)

const isDisabled = (col: number, row: number): boolean => col * row < GRID_MIN_CELLS

const isInsideHover = (col: number, row: number): boolean =>
  hoverCol.value !== null && hoverRow.value !== null && col <= hoverCol.value && row <= hoverRow.value

const isInsideSelected = (col: number, row: number): boolean =>
  col <= selected.value.cols && row <= selected.value.rows

const onLeave = (): void => {
  hoverCol.value = null
  hoverRow.value = null
}

const onEnter = (col: number, row: number): void => {
  if (isDisabled(col, row)) {
    onLeave()
    return
  }
  hoverCol.value = col
  hoverRow.value = row
}

const onSelect = (col: number, row: number, event: MouseEvent): void => {
  if (isDisabled(col, row)) {
    return
  }
  emit('update:modelValue', `${col}x${row}`)
  const target = event.currentTarget
  if (target instanceof HTMLElement) {
    target.blur()
  }
}
</script>

<template>
  <div class="app-settings-grid-picker">
    <div
      class="app-settings-grid-picker__board"
      :style="{ gridTemplateColumns: `repeat(${props.maxDim}, 1fr)` }"
      @mouseleave="onLeave"
    >
      <template
        v-for="row in dims"
        :key="`row-${row}`"
      >
        <button
          v-for="col in dims"
          :key="`${col}x${row}`"
          type="button"
          class="app-settings-grid-picker__cell"
          :class="{
            'app-settings-grid-picker__cell_hover': isInsideHover(col, row),
            'app-settings-grid-picker__cell_selected': hoverCol === null && isInsideSelected(col, row),
            'app-settings-grid-picker__cell_disabled': isDisabled(col, row),
          }"
          :aria-disabled="isDisabled(col, row)"
          :aria-label="`Выбрать сетку ${col}×${row}`"
          @mouseenter="onEnter(col, row)"
          @click="onSelect(col, row, $event)"
        />
      </template>
    </div>
    <div class="app-settings-grid-picker__caption">
      <span class="app-settings-grid-picker__caption-size">{{ captionCols }} × {{ captionRows }}</span>
      <span class="app-settings-grid-picker__caption-count">{{ captionCount }} {{ captionCount === 1 ? 'карточка' : (captionCount >= 2 && captionCount <= 4 ? 'карточки' : 'карточек') }}</span>
    </div>
  </div>
</template>

<style lang="scss">
.app-settings-grid-picker {
  display: flex;
  flex-direction: column;
  gap: 8px;
  align-items: flex-start;

  &__board {
    display: grid;
    gap: 3px;
    padding: 4px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
  }

  &__cell {
    width: 22px;
    height: 22px;
    padding: 0;
    border: 1px solid var(--grid-separator-color);
    border-radius: 2px;
    background: var(--app-surface);
    cursor: pointer;
    outline: none;
    transition: background-color 0.08s ease, border-color 0.08s ease;

    &:hover {
      border-color: color-mix(in srgb, var(--app-accent), white 22%);
    }
  }

  &__cell_disabled {
    cursor: default;
  }

  &__cell_selected {
    background: color-mix(in srgb, var(--app-accent), transparent 55%);
    border-color: var(--app-accent);
  }

  &__cell_hover {
    background: color-mix(in srgb, var(--app-accent), transparent 30%);
    border-color: var(--app-accent);
  }

  &__caption {
    display: inline-flex;
    align-items: baseline;
    gap: 8px;
    font-size: 12px;
    color: var(--app-text);
  }

  &__caption-size {
    font-weight: 600;
  }

  &__caption-count {
    color: var(--app-muted);
  }
}
</style>
