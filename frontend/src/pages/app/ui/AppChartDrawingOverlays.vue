<script setup lang="ts">
import { computed } from 'vue'
import { apiClient, type Exchange, type TrendAlertDirection } from '@/shared/api'
import type { ChartDrawing, TrendLineDrawing } from '@/shared/lib/charts/drawings'
import type { ChartDrawingsApi } from '../model/useChartDrawings'
import { exchangeToApi } from '../model/useChartDrawings'
import AppDrawingContextMenu from './AppDrawingContextMenu.vue'
import AppTrendAlertModal from './AppTrendAlertModal.vue'

const props = withDefaults(defineProps<{
  drawingsApi: ChartDrawingsApi
  symbol: string
  exchange?: Exchange
  exchangeLabel: string
  serverTrendLines?: ChartDrawing[]
}>(), {
  exchange: undefined,
  serverTrendLines: () => [],
})

const isServerId = (id: string): boolean => id.startsWith('server_trend_')

const findTrend = (id: string): TrendLineDrawing | null => {
  const user = props.drawingsApi.drawings.value.find((d) => d.id === id)
  if (user && user.type === 'trend_line') return user
  const server = props.serverTrendLines.find((d) => d.id === id)
  return server && server.type === 'trend_line' ? server : null
}

const findMenuDrawing = (id: string): ChartDrawing | null => {
  const user = props.drawingsApi.drawings.value.find((d) => d.id === id)
  if (user && (user.type === 'trend_line' || user.type === 'horizontal_level' || user.type === 'alert')) return user
  return findTrend(id)
}

const menuState = computed(() => props.drawingsApi.trendContextMenu.value)

const menuTarget = computed<ChartDrawing | null>(() =>
  menuState.value ? findMenuDrawing(menuState.value.drawingId) : null,
)

const menuKind = computed<'trend' | 'level' | 'alert'>(() => {
  if (menuTarget.value?.type === 'horizontal_level') return 'level'
  if (menuTarget.value?.type === 'alert') return 'alert'
  return 'trend'
})

const menuIsServer = computed(() => !!menuState.value && isServerId(menuState.value.drawingId))

const modalTarget = computed<TrendLineDrawing | null>(() => {
  const modal = props.drawingsApi.trendAlertModal.value
  return modal ? findTrend(modal.drawingId) : null
})

const onSave = async (payload: { drawingId: string; direction: TrendAlertDirection }): Promise<void> => {
  if (!isServerId(payload.drawingId)) {
    props.drawingsApi.saveTrendAlert(payload.drawingId, payload.direction)
    return
  }
  const line = findTrend(payload.drawingId)
  if (line && props.exchange) {
    const { exchange, market } = exchangeToApi(props.exchange)
    try {
      await apiClient.createTrendAlert({
        exchange,
        market,
        symbol: props.symbol,
        t1: line.startTime,
        p1: line.startPrice,
        t2: line.endTime,
        p2: line.endPrice,
        direction: payload.direction,
      })
    } catch (e) {
      console.error('create server trend alert failed', e)
    }
  }
  props.drawingsApi.closeTrendAlertModal()
}
</script>

<template>
  <Teleport to="body">
    <AppDrawingContextMenu
      v-if="menuState && menuTarget"
      :drawing-id="menuTarget.id"
      :x="menuState.x"
      :y="menuState.y"
      :kind="menuKind"
      :is-server="menuIsServer"
      :has-alert="menuTarget.type === 'trend_line' && !!menuTarget.backendAlertId"
      :color="menuTarget.color"
      :extend-left="menuTarget.type === 'trend_line' && menuTarget.extendLeft === true"
      :extend-right="menuTarget.type === 'trend_line' && menuTarget.extendRight !== false"
      @delete="props.drawingsApi.handleDrawingRightClick"
      @open-alert="props.drawingsApi.openTrendAlertModal"
      @set-color="props.drawingsApi.setDrawingColor($event.drawingId, $event.color)"
      @set-extend-left="props.drawingsApi.setDrawingExtendLeft($event.drawingId, $event.value)"
      @set-extend-right="props.drawingsApi.setDrawingExtendRight($event.drawingId, $event.value)"
      @close="props.drawingsApi.closeTrendContextMenu"
    />
    <AppTrendAlertModal
      v-if="modalTarget"
      :drawing-id="modalTarget.id"
      :symbol="props.symbol"
      :exchange-label="props.exchangeLabel"
      :initial-direction="modalTarget.alertDirection ?? null"
      :has-alert="!!modalTarget.backendAlertId"
      @save="onSave"
      @remove="props.drawingsApi.removeTrendAlert"
      @close="props.drawingsApi.closeTrendAlertModal"
    />
  </Teleport>
</template>
