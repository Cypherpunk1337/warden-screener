<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, provide, ref, toRef } from 'vue'
import { useHotkeys } from '@/shared/composables/useHotkeys'
import { EXCHANGE_LABELS } from '@/shared/lib/exchange'
import type { ChartDrawing } from '@/shared/lib/charts/drawings'
import { ChartDrawingsKey, useChartDrawings } from '../model/useChartDrawings'
import { useWorkspaceChartIdentity } from '../model/workspace/useWorkspaceChartIdentity'
import type { WidgetInstance } from '../model/useWorkspaces'
import AppWorkspaceChartHeader from './AppWorkspaceChartHeader.vue'
import AppWorkspaceChartWidget from './AppWorkspaceChartWidget.vue'
import AppChartDrawingOverlays from './AppChartDrawingOverlays.vue'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  remove: []
  'update:config': [patch: Record<string, unknown>]
  'start-link': []
  duplicate: []
}>()

const widgetRef = toRef(props, 'widget')
const { exchange, symbol, tickSize } = useWorkspaceChartIdentity(widgetRef)

const serverTrendLines = ref<ChartDrawing[]>([])
const onServerTrendLines = (lines: ChartDrawing[]): void => {
  serverTrendLines.value = lines
}

const drawingStorageKey = computed(() => `${exchange.value}:${symbol.value}`)
const drawings = useChartDrawings(drawingStorageKey, {
  exchange,
  symbol,
  tickSize,
})
provide(ChartDrawingsKey, drawings)

const { activeChartKey } = useHotkeys()
const chartKey = computed(() => `ws:${props.widget.id}`)
provide('wsChartKey', chartKey)

const isActiveChart = (): boolean => activeChartKey.value === chartKey.value

const onKeyDown = (e: KeyboardEvent): void => {
  if (!isActiveChart()) return
  if (e.key === 'Escape') {
    if (drawings.drawingMode.value) drawings.cancelDrawing()
    if (drawings.selectedDrawingId.value) drawings.selectDrawing(null)
  }
  if ((e.key === 'Delete' || e.key === 'Backspace') && drawings.selectedDrawingId.value) {
    const tag = (e.target as HTMLElement | null)?.tagName
    if (tag === 'INPUT' || tag === 'TEXTAREA') return
    e.preventDefault()
    drawings.handleDrawingRightClick(drawings.selectedDrawingId.value)
  }
  if (e.key === 'Meta' || e.key === 'Control') {
    drawings.setMagnetOverride(true)
  }
}

const onKeyUp = (e: KeyboardEvent): void => {
  if ((e.key === 'Meta' || e.key === 'Control') && isActiveChart()) {
    drawings.setMagnetOverride(false)
  }
}

const onHotkeyAction = (e: Event): void => {
  if (!isActiveChart()) return
  const action = (e as CustomEvent).detail
  if (action === 'horizontal_level') drawings.setDrawingMode('horizontal_level')
  else if (action === 'trend_line') drawings.setDrawingMode('trend_line')
  else if (action === 'alert') drawings.setDrawingMode('alert')
}

onMounted(() => {
  document.addEventListener('keydown', onKeyDown)
  document.addEventListener('keyup', onKeyUp)
  window.addEventListener('warden-hotkey', onHotkeyAction)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeyDown)
  document.removeEventListener('keyup', onKeyUp)
  window.removeEventListener('warden-hotkey', onHotkeyAction)
})
</script>

<template>
  <Teleport
    :to="`#ws-chart-header-mount-${widget.id}`"
    defer
  >
    <AppWorkspaceChartHeader
      :widget="widget"
      @remove="emit('remove')"
      @update:config="(patch) => emit('update:config', patch)"
      @start-link="emit('start-link')"
      @duplicate="emit('duplicate')"
    />
  </Teleport>
  <Teleport
    :to="`#ws-widget-mount-${widget.id}`"
    defer
  >
    <AppWorkspaceChartWidget
      :widget="widget"
      @update:config="(patch) => emit('update:config', patch)"
      @update:server-trend-lines="onServerTrendLines"
    />
  </Teleport>
  <AppChartDrawingOverlays
    :drawings-api="drawings"
    :symbol="symbol"
    :exchange="exchange"
    :exchange-label="EXCHANGE_LABELS[exchange]"
    :server-trend-lines="serverTrendLines"
  />
</template>
