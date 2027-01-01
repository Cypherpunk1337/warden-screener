<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import {
  DRAWING_COLORS,
  type ChartDrawingsApi,
} from '../model/useChartDrawings'

const props = defineProps<{
  drawingsApi: ChartDrawingsApi
}>()

const isColorPickerOpen = ref(false)
const colorWrapRef = ref<HTMLElement | null>(null)

const toggleColorPicker = (): void => {
  isColorPickerOpen.value = !isColorPickerOpen.value
}

const selectColor = (color: string): void => {
  props.drawingsApi.setActiveColor(color)
  isColorPickerOpen.value = false
}

const onDocumentClick = (event: MouseEvent): void => {
  if (!isColorPickerOpen.value) return
  const target = event.target as Node | null
  if (!target) return
  if (colorWrapRef.value && colorWrapRef.value.contains(target)) return
  isColorPickerOpen.value = false
}

onMounted(() => {
  document.addEventListener('mousedown', onDocumentClick)
})

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onDocumentClick)
})
</script>

<template>
  <div class="ws-chart-drawings-toolbar">
    <button
      type="button"
      class="ws-chart-drawings-toolbar__btn"
      :class="{ 'ws-chart-drawings-toolbar__btn_active': drawingsApi.drawingMode.value === 'horizontal_level' }"
      data-tooltip="Горизонтальный уровень"
      @click="drawingsApi.setDrawingMode('horizontal_level')"
    >
      <svg
        viewBox="0 0 20 20"
        fill="none"
        aria-hidden="true"
      ><line
        x1="2"
        y1="10"
        x2="18"
        y2="10"
        stroke="currentColor"
        stroke-width="1.5"
      /></svg>
    </button>
    <button
      type="button"
      class="ws-chart-drawings-toolbar__btn"
      :class="{ 'ws-chart-drawings-toolbar__btn_active': drawingsApi.drawingMode.value === 'trend_line' }"
      data-tooltip="Трендовая линия"
      @click="drawingsApi.setDrawingMode('trend_line')"
    >
      <svg
        viewBox="0 0 20 20"
        fill="none"
        aria-hidden="true"
      ><line
        x1="3"
        y1="17"
        x2="17"
        y2="3"
        stroke="currentColor"
        stroke-width="1.5"
      /></svg>
    </button>
    <button
      type="button"
      class="ws-chart-drawings-toolbar__btn"
      :class="{ 'ws-chart-drawings-toolbar__btn_active': drawingsApi.drawingMode.value === 'alert' }"
      data-tooltip="Ценовой алерт"
      @click="drawingsApi.setDrawingMode('alert')"
    >
      <svg
        viewBox="0 0 20 20"
        fill="none"
        aria-hidden="true"
      >
        <path
          d="M10 3a3.5 3.5 0 0 0-3.5 3.5v2.1c0 .8-.25 1.6-.72 2.24L4.5 13h11l-1.28-2.16A3.7 3.7 0 0 1 13.5 8.6V6.5A3.5 3.5 0 0 0 10 3Z"
          stroke="currentColor"
          stroke-width="1.3"
          stroke-linejoin="round"
        />
        <path
          d="M8.5 15a1.5 1.5 0 0 0 3 0"
          stroke="currentColor"
          stroke-width="1.3"
          stroke-linecap="round"
        />
      </svg>
    </button>
    <button
      type="button"
      class="ws-chart-drawings-toolbar__btn"
      :class="{ 'ws-chart-drawings-toolbar__btn_active': drawingsApi.drawingMode.value === 'ruler' }"
      data-tooltip="Линейка"
      @click="drawingsApi.setDrawingMode('ruler')"
    >
      <svg
        viewBox="0 0 24 24"
        fill="none"
        aria-hidden="true"
      ><path
        d="M3 17l4 4L21 7l-4-4L3 17z"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-linejoin="round"
      /></svg>
    </button>
    <div
      ref="colorWrapRef"
      class="ws-chart-drawings-toolbar__color-wrap"
    >
      <button
        type="button"
        class="ws-chart-drawings-toolbar__btn"
        data-tooltip="Цвет линии"
        @click="toggleColorPicker"
      >
        <span
          class="ws-chart-drawings-toolbar__color-dot"
          :style="{ background: drawingsApi.activeColor.value }"
        />
      </button>
      <div
        v-if="isColorPickerOpen"
        class="ws-chart-drawings-toolbar__color-picker"
      >
        <button
          v-for="color in DRAWING_COLORS"
          :key="color"
          type="button"
          class="ws-chart-drawings-toolbar__color-swatch"
          :class="{ 'ws-chart-drawings-toolbar__color-swatch_active': color === drawingsApi.activeColor.value }"
          :style="{ background: color }"
          :aria-label="`Цвет ${color}`"
          @click="selectColor(color)"
        />
      </div>
    </div>
    <button
      type="button"
      class="ws-chart-drawings-toolbar__btn"
      :class="{ 'ws-chart-drawings-toolbar__btn_active': drawingsApi.effectiveMagnetMode.value === 'weak' }"
      :data-tooltip="drawingsApi.effectiveMagnetMode.value === 'weak' ? 'Магнит: вкл' : 'Магнит: выкл'"
      @click="drawingsApi.toggleMagnetMode"
    >
      <svg
        viewBox="0 0 256 256"
        fill="currentColor"
        aria-hidden="true"
      ><path d="M200,44H160a12,12,0,0,0-12,12v88a20,20,0,0,1-40,0V56A12,12,0,0,0,96,44H56A12,12,0,0,0,44,56v88a84,84,0,0,0,84,84c.21,0,.43,0,.64,0C174.6,227.66,212,189.53,212,143V56A12,12,0,0,0,200,44Zm-40,8h40a4,4,0,0,1,4,4V92H156V56A4,4,0,0,1,160,52ZM56,52H96a4,4,0,0,1,4,4V92H52V56A4,4,0,0,1,56,52Zm72.58,168A76,76,0,0,1,52,144V100h48v44a28,28,0,0,0,56,0V100h48v43C204,185.15,170.17,219.69,128.58,220Z" /></svg>
    </button>
    <button
      v-if="drawingsApi.drawings.value.length > 0"
      type="button"
      class="ws-chart-drawings-toolbar__btn ws-chart-drawings-toolbar__btn_danger"
      data-tooltip="Очистить"
      @click="drawingsApi.clearDrawings"
    >
      <svg
        viewBox="0 0 20 20"
        fill="currentColor"
        aria-hidden="true"
      ><path
        fill-rule="evenodd"
        d="M8.75 1A2.75 2.75 0 0 0 6 3.75v.443c-.795.077-1.584.176-2.365.298a.75.75 0 1 0 .23 1.482l.149-.022.841 10.518A2.75 2.75 0 0 0 7.596 19h4.807a2.75 2.75 0 0 0 2.742-2.53l.841-10.519.149.023a.75.75 0 0 0 .23-1.482A41.03 41.03 0 0 0 14 4.193V3.75A2.75 2.75 0 0 0 11.25 1h-2.5ZM10 4c.84 0 1.673.025 2.5.075V3.75c0-.69-.56-1.25-1.25-1.25h-2.5c-.69 0-1.25.56-1.25 1.25v.325C8.327 4.025 9.16 4 10 4ZM8.58 7.72a.75.75 0 0 0-1.5.06l.3 7.5a.75.75 0 1 0 1.5-.06l-.3-7.5Zm4.34.06a.75.75 0 1 0-1.5-.06l-.3 7.5a.75.75 0 1 0 1.5.06l.3-7.5Z"
        clip-rule="evenodd"
      /></svg>
    </button>
  </div>
</template>

<style lang="scss" scoped>
.ws-chart-drawings-toolbar {
  display: inline-flex;
  align-items: center;
  gap: 2px;
}

.ws-chart-drawings-toolbar__btn {
  width: 24px;
  height: 24px;
  padding: 0;
  border: 1px solid var(--grid-separator-color);
  background: var(--app-surface);
  color: var(--app-text);
  cursor: pointer;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  position: relative;
  transition: background-color 0.15s;

  & > svg {
    width: 14px;
    height: 14px;
    opacity: 0.85;
    transition: opacity 0.15s;
  }

  &:hover {
    background: var(--app-surface-strong);

    & > svg {
      opacity: 1;
    }
  }

  &::after {
    content: attr(data-tooltip);
    position: absolute;
    top: 50%;
    left: calc(100% + 6px);
    transform: translateY(-50%);
    padding: 3px 6px;
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong, #2a2a2e);
    border: 1px solid var(--app-border, #333);
    color: var(--app-text, #e2e8f0);
    font-size: 11px;
    white-space: nowrap;
    pointer-events: none;
    opacity: 0;
    z-index: 30;
    transition: opacity 0.1s ease;
  }

  &:hover:not(:focus)::after {
    opacity: 1;
  }
}

.ws-chart-drawings-toolbar__btn_active {
  color: var(--app-accent);
  border-color: var(--app-accent);
  background: color-mix(in srgb, var(--app-accent), transparent 60%);

  & > svg {
    opacity: 1;
  }

  &:hover {
    color: var(--app-accent);
    background: color-mix(in srgb, var(--app-accent), transparent 52%);
  }
}

.ws-chart-drawings-toolbar__btn_danger {
  color: var(--app-negative, #ef4444);

  &:hover {
    color: var(--app-negative, #ef4444);
    background: color-mix(in srgb, var(--app-negative, #ef4444), transparent 85%);
  }
}

.ws-chart-drawings-toolbar__color-wrap {
  position: relative;
  display: inline-flex;
}

.ws-chart-drawings-toolbar__color-dot {
  width: 15px;
  height: 15px;
  border-radius: 50%;
  display: inline-block;
}

.ws-chart-drawings-toolbar__color-picker {
  position: absolute;
  top: 50%;
  left: calc(100% + 6px);
  transform: translateY(-50%);
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 4px;
  padding: 6px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: 8px;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.45);
  z-index: 20;
}

.ws-chart-drawings-toolbar__color-swatch {
  width: 18px;
  height: 18px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 4px;
  cursor: pointer;
}

.ws-chart-drawings-toolbar__color-swatch_active {
  border-color: white;
  outline: 1px solid var(--app-accent);
  outline-offset: 1px;
}
</style>
