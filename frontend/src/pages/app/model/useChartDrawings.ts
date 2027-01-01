import { computed, inject, onBeforeUnmount, ref, toRef, watch, type ComputedRef, type InjectionKey, type Ref } from 'vue'
import { readLegacyRaw, syncedReactive } from '@/shared/settings'
import { apiClient } from '@/shared/api'
import type { Exchange } from '@/shared/api'
import {
  ACTIVE_ALERTS_KEY,
  ACTIVE_TREND_ALERTS_KEY,
  type ActiveAlertsAPI,
  type ActiveTrendAlertsAPI,
} from '@/shared/composables'
import {
  ALERT_COLOR,
  type ChartDrawing,
  type TrendAlertDirection,
  type TrendLineDrawing,
} from '@/shared/lib/charts/drawings'
import { drawingsRevision, readDrawings, writeDrawings } from '@/shared/lib/charts/drawingStorage'
import { realtimeWsClient } from '@/shared/ws'

export type DrawingMode = 'horizontal_level' | 'trend_line' | 'alert' | 'ruler' | null
export type MagnetMode = 'off' | 'weak'

export const DRAWING_COLORS = [
  '#ffffff',
  '#f59e0b',
  '#f97316',
  '#ef4444',
  '#22c55e',
  '#3b82f6',
  '#a855f7',
  '#06b6d4',
]

const COLOR_STORAGE_KEY = 'chart-drawing-color'
const MAGNET_STORAGE_KEY = 'chart-magnet-mode'
const EXTEND_STORAGE_KEY = 'chart-drawing-extend-right'
const EXTEND_LEFT_STORAGE_KEY = 'chart-drawing-extend-left'

interface DrawingTools {
  color: string
  magnet: MagnetMode
  extendRight: boolean
  extendLeft: boolean
}

const writeLegacyKey = (key: string, value: string): void => {
  try {
    localStorage.setItem(key, value)
  } catch {
    return
  }
}

const parseDrawingTools = (raw: unknown): DrawingTools => {
  const source = typeof raw === 'object' && raw !== null ? (raw as Partial<Record<keyof DrawingTools, unknown>>) : {}
  return {
    color: typeof source.color === 'string' && source.color ? source.color : DRAWING_COLORS[0]!,
    magnet: source.magnet === 'weak' ? 'weak' : 'off',
    extendRight: source.extendRight === true,
    extendLeft: source.extendLeft === true,
  }
}

const drawingTools = syncedReactive<DrawingTools>({
  name: 'drawingTools',
  parse: parseDrawingTools,
  readLegacy: () => {
    const color = readLegacyRaw(COLOR_STORAGE_KEY)
    const magnet = readLegacyRaw(MAGNET_STORAGE_KEY)
    const extendRight = readLegacyRaw(EXTEND_STORAGE_KEY)
    const extendLeft = readLegacyRaw(EXTEND_LEFT_STORAGE_KEY)
    if (color === null && magnet === null && extendRight === null && extendLeft === null) return undefined
    return { color: color ?? DRAWING_COLORS[0]!, magnet: magnet ?? 'off', extendRight: extendRight === '1', extendLeft: extendLeft === '1' }
  },
  writeLegacy: (tools) => {
    writeLegacyKey(COLOR_STORAGE_KEY, tools.color)
    writeLegacyKey(MAGNET_STORAGE_KEY, tools.magnet)
    writeLegacyKey(EXTEND_STORAGE_KEY, tools.extendRight ? '1' : '0')
    writeLegacyKey(EXTEND_LEFT_STORAGE_KEY, tools.extendLeft ? '1' : '0')
  },
})

export const exchangeToApi = (ex: Exchange): { exchange: string; market: string } => {
  switch (ex) {
    case 'binance_futures':
      return { exchange: 'binance', market: 'futures' }
    case 'bybit_futures':
      return { exchange: 'bybit', market: 'linear' }
    case 'okx_swap':
      return { exchange: 'okx', market: 'swap' }
    case 'binance_spot':
      return { exchange: 'binance', market: 'spot' }
    case 'bybit_spot':
      return { exchange: 'bybit', market: 'spot' }
    case 'okx_spot':
      return { exchange: 'okx', market: 'spot' }
    case 'gate_futures':
      return { exchange: 'gate', market: 'futures' }
    case 'gate_spot':
      return { exchange: 'gate', market: 'spot' }
    case 'aster_futures':
      return { exchange: 'aster', market: 'futures' }
    case 'aster_spot':
      return { exchange: 'aster', market: 'spot' }
    case 'bitget_futures':
      return { exchange: 'bitget', market: 'futures' }
    case 'bitget_spot':
      return { exchange: 'bitget', market: 'spot' }
    case 'kucoin_futures':
      return { exchange: 'kucoin', market: 'futures' }
    case 'kucoin_spot':
      return { exchange: 'kucoin', market: 'spot' }
    case 'hyperliquid_futures':
      return { exchange: 'hyperliquid', market: 'futures' }
  }
}

export interface ChartContext {
  exchange: Ref<Exchange> | ComputedRef<Exchange>
  symbol: Ref<string> | ComputedRef<string>
  tickSize: Ref<string | null> | ComputedRef<string | null>
}

const roundToTickSize = (price: number, tickSize: string | null): number => {
  if (!tickSize) return price
  const size = parseFloat(tickSize)
  if (!isFinite(size) || size <= 0) return price
  const decimals = (tickSize.split('.')[1] ?? '').length
  const rounded = Math.round(price / size) * size
  return parseFloat(rounded.toFixed(decimals))
}

export const useChartDrawings = (
  storageKey: Ref<string> | ComputedRef<string>,
  context: ChartContext,
) => {
  const drawings = ref<ChartDrawing[]>([])
  const drawingMode = ref<DrawingMode>(null)
  const activeColor = toRef(drawingTools, 'color')
  const activeExtendRight = toRef(drawingTools, 'extendRight')
  const activeExtendLeft = toRef(drawingTools, 'extendLeft')
  const pendingTrendLineStart = ref<{ time: number; price: number } | null>(null)
  const selectedDrawingId = ref<string | null>(null)
  const magnetMode = toRef(drawingTools, 'magnet')
  const trendContextMenu = ref<{ drawingId: string; x: number; y: number } | null>(null)
  const trendAlertModal = ref<{ drawingId: string } | null>(null)

  const activeAlertsApi = inject<ActiveAlertsAPI | null>(ACTIVE_ALERTS_KEY, null)
  const activeTrendAlertsApi = inject<ActiveTrendAlertsAPI | null>(ACTIVE_TREND_ALERTS_KEY, null)


  const buildAlertDrawings = (): ChartDrawing[] => {
    if (!activeAlertsApi) return []
    const { exchange, market } = exchangeToApi(context.exchange.value)
    const sym = context.symbol.value
    return activeAlertsApi.alerts.value
      .filter((a) => a.exchange === exchange && a.market === market && a.symbol === sym)
      .map((a): ChartDrawing => ({
        id: a.id,
        type: 'alert',
        alertId: a.id,
        price: a.price,
        color: ALERT_COLOR,
      }))
  }

  let ownRevision = 0

  const persist = (): void => {
    const nonAlerts = drawings.value.filter((d) => d.type !== 'alert')
    writeDrawings(storageKey.value, nonAlerts)
    ownRevision = drawingsRevision(storageKey.value)
  }

  const syncTrendAlertDrawings = (): void => {
    if (!activeTrendAlertsApi) return
    if (!activeTrendAlertsApi.isLoaded.value) return
    const activeIds = new Set(activeTrendAlertsApi.alerts.value.map((a) => a.id))
    let changed = false
    const next = drawings.value.map((d) => {
      if (d.type !== 'trend_line' || !d.backendAlertId) return d
      if (activeIds.has(d.backendAlertId)) return d
      changed = true
      return {
        id: d.id,
        type: 'trend_line' as const,
        startTime: d.startTime,
        startPrice: d.startPrice,
        endTime: d.endTime,
        endPrice: d.endPrice,
        color: d.color,
        extendLeft: d.extendLeft,
        extendRight: d.extendRight,
      }
    })
    if (changed) {
      drawings.value = next
      persist()
    }
  }

  const rebuildDrawings = (): void => {
    const nonAlerts = readDrawings(storageKey.value)
    drawings.value = [...nonAlerts, ...buildAlertDrawings()]
    syncTrendAlertDrawings()
  }

  const mergeAlertDrawings = (): void => {
    const nonAlerts = drawings.value.filter((d) => d.type !== 'alert')
    drawings.value = [...nonAlerts, ...buildAlertDrawings()]
  }

  watch(
    [storageKey, () => context.symbol.value, () => context.exchange.value],
    () => {
      drawingMode.value = null
      pendingTrendLineStart.value = null
      selectedDrawingId.value = null
      trendContextMenu.value = null
      trendAlertModal.value = null
      rebuildDrawings()
    },
    { immediate: true },
  )

  watch(
    () => drawingsRevision(storageKey.value),
    (revision) => {
      if (revision === ownRevision) return
      const selected = selectedDrawingId.value
      rebuildDrawings()
      if (selected !== null && !drawings.value.some((d) => d.id === selected)) selectedDrawingId.value = null
    },
  )

  if (activeAlertsApi) {
    watch(activeAlertsApi.alerts, () => {
      mergeAlertDrawings()
    })
  }

  if (activeTrendAlertsApi) {
    watch(
      [() => activeTrendAlertsApi.isLoaded.value, activeTrendAlertsApi.alerts],
      () => syncTrendAlertDrawings(),
      { deep: true },
    )
  }

  const setDrawingMode = (mode: DrawingMode): void => {
    if (drawingMode.value === mode) {
      drawingMode.value = null
      pendingTrendLineStart.value = null
      return
    }
    drawingMode.value = mode
    pendingTrendLineStart.value = null
  }

  const cancelDrawing = (): void => {
    drawingMode.value = null
    pendingTrendLineStart.value = null
  }

  const setActiveColor = (color: string): void => {
    activeColor.value = color
  }

  const setDrawingColor = (drawingId: string, color: string): void => {
    const target = drawings.value.find((d) => d.id === drawingId)
    if (!target || (target.type !== 'trend_line' && target.type !== 'horizontal_level')) return
    updateDrawingInPlace({ ...target, color })
  }

  const setDrawingExtendRight = (drawingId: string, value: boolean): void => {
    const target = drawings.value.find((d) => d.id === drawingId)
    if (!target || target.type !== 'trend_line') return
    updateDrawingInPlace({ ...target, extendRight: value })
    activeExtendRight.value = value
  }

  const setDrawingExtendLeft = (drawingId: string, value: boolean): void => {
    const target = drawings.value.find((d) => d.id === drawingId)
    if (!target || target.type !== 'trend_line') return
    updateDrawingInPlace({ ...target, extendLeft: value })
    activeExtendLeft.value = value
  }

  const magnetOverride = ref(false)

  const effectiveMagnetMode = computed<MagnetMode>(() =>
    magnetMode.value === 'weak' || magnetOverride.value ? 'weak' : 'off',
  )

  const toggleMagnetMode = (): void => {
    magnetMode.value = magnetMode.value === 'off' ? 'weak' : 'off'
  }

  const setMagnetOverride = (active: boolean): void => {
    magnetOverride.value = active
  }

  const selectDrawing = (id: string | null): void => {
    selectedDrawingId.value = id
    if (id === null) {
      trendContextMenu.value = null
    }
  }

  const handleDrawingClickAction = (payload: { drawingId: string; x: number; y: number }): void => {
    const target = drawings.value.find((d) => d.id === payload.drawingId)
    const isServerTrend = payload.drawingId.startsWith('server_trend_')
    const isMenuTarget = target && (target.type === 'trend_line' || target.type === 'horizontal_level' || target.type === 'alert')
    if (!isServerTrend && !isMenuTarget) {
      trendContextMenu.value = null
      return
    }
    trendContextMenu.value = { drawingId: payload.drawingId, x: payload.x, y: payload.y }
  }

  const closeTrendContextMenu = (): void => {
    trendContextMenu.value = null
  }

  const openTrendAlertModal = (drawingId: string): void => {
    trendContextMenu.value = null
    trendAlertModal.value = { drawingId }
  }

  const closeTrendAlertModal = (): void => {
    trendAlertModal.value = null
  }

  const updateDrawingInPlace = (next: ChartDrawing): void => {
    const idx = drawings.value.findIndex((d) => d.id === next.id)
    if (idx === -1) return
    const list = [...drawings.value]
    list[idx] = next
    drawings.value = list
    persist()
  }

  const saveTrendAlert = async (drawingId: string, direction: TrendAlertDirection): Promise<void> => {
    const target = drawings.value.find((d) => d.id === drawingId)
    if (!target || target.type !== 'trend_line') return
    const { exchange, market } = exchangeToApi(context.exchange.value)
    try {
      if (target.backendAlertId) {
        const updated = await apiClient.updateTrendAlert(target.backendAlertId, {
          t1: target.startTime,
          p1: target.startPrice,
          t2: target.endTime,
          p2: target.endPrice,
          direction,
        })
        updateDrawingInPlace({
          ...target,
          backendAlertId: updated.id,
          alertDirection: updated.direction,
        })
        activeTrendAlertsApi?.add(updated)
      } else {
        const created = await apiClient.createTrendAlert({
          exchange,
          market,
          symbol: context.symbol.value,
          t1: target.startTime,
          p1: target.startPrice,
          t2: target.endTime,
          p2: target.endPrice,
          direction,
        })
        updateDrawingInPlace({
          ...target,
          backendAlertId: created.id,
          alertDirection: created.direction,
        })
        activeTrendAlertsApi?.add(created)
      }
      trendAlertModal.value = null
    } catch (e) {
      console.error('save trend alert failed', e)
    }
  }

  const clearAlertFieldsOnDrawing = (alertId: string): void => {
    const idx = drawings.value.findIndex(
      (d) => d.type === 'trend_line' && d.backendAlertId === alertId,
    )
    if (idx === -1) return
    const target = drawings.value[idx] as TrendLineDrawing
    updateDrawingInPlace({
      id: target.id,
      type: 'trend_line',
      startTime: target.startTime,
      startPrice: target.startPrice,
      endTime: target.endTime,
      endPrice: target.endPrice,
      color: target.color,
      extendLeft: target.extendLeft,
      extendRight: target.extendRight,
    })
  }

  const offWsMessage = realtimeWsClient.onMessage((message) => {
    if (message.type !== 'trend_alert.triggered') return
    const payload = (message as { payload?: { alert_id?: string } }).payload
    const alertId = payload?.alert_id
    if (!alertId) return
    clearAlertFieldsOnDrawing(alertId)
  }, ['trend_alert.triggered'])

  onBeforeUnmount(() => {
    offWsMessage()
  })

  const removeTrendAlert = async (drawingId: string): Promise<void> => {
    const target = drawings.value.find((d) => d.id === drawingId)
    if (!target || target.type !== 'trend_line' || !target.backendAlertId) return
    const alertId = target.backendAlertId
    try {
      await apiClient.deleteTrendAlert(alertId)
    } catch (e) {
      console.error('delete trend alert failed', e)
    }
    activeTrendAlertsApi?.remove(alertId)
    updateDrawingInPlace({
      id: target.id,
      type: target.type,
      startTime: target.startTime,
      startPrice: target.startPrice,
      endTime: target.endTime,
      endPrice: target.endPrice,
      color: target.color,
      extendLeft: target.extendLeft,
      extendRight: target.extendRight,
    })
    trendAlertModal.value = null
  }

  const handleAnchorDragMove = (
    drawingId: string,
    anchor: 'start' | 'end',
    time: number | null,
    price: number | null,
  ): void => {
    if (price === null || time === null) return
    const idx = drawings.value.findIndex((d) => d.id === drawingId)
    if (idx === -1) return

    const drawing = drawings.value[idx]!
    let updated: ChartDrawing

    if (drawing.type === 'horizontal_level') {
      updated = { ...drawing, startTime: time, price }
    } else if (drawing.type === 'alert') {
      updated = { ...drawing, price }
    } else if (drawing.type === 'trend_line') {
      if (anchor === 'start') {
        updated = { ...drawing, startTime: time, startPrice: price }
      } else {
        updated = { ...drawing, endTime: time, endPrice: price }
      }
    } else {
      return
    }

    const next = [...drawings.value]
    next[idx] = updated
    drawings.value = next
  }

  const handleAnchorDragEnd = (drawingId: string): void => {
    const target = drawings.value.find((d) => d.id === drawingId)
    if (target?.type === 'alert') {
      const rounded = roundToTickSize(target.price, context.tickSize.value)
      void apiClient.updateAlert(target.alertId, { price: rounded })
        .then((updated) => {
          activeAlertsApi?.add(updated)
        })
        .catch((e) => {
          console.error('update alert on drag end failed', e)
        })
      return
    }
    persist()
    if (!target || target.type !== 'trend_line' || !target.backendAlertId) return
    const direction: TrendAlertDirection = target.alertDirection ?? 'cross_up'
    void apiClient.updateTrendAlert(target.backendAlertId, {
      t1: target.startTime,
      p1: target.startPrice,
      t2: target.endTime,
      p2: target.endPrice,
      direction,
    }).then((updated) => {
      activeTrendAlertsApi?.add(updated)
    }).catch((e) => {
      console.error('patch trend alert on drag end failed', e)
    })
  }

  const createAlertAt = async (price: number): Promise<void> => {
    if (!activeAlertsApi) return
    const { exchange, market } = exchangeToApi(context.exchange.value)
    const rounded = roundToTickSize(price, context.tickSize.value)
    try {
      const alert = await apiClient.createAlert({
        exchange,
        market,
        symbol: context.symbol.value,
        price: rounded,
      })
      activeAlertsApi.add(alert)
    } catch (e) {
      console.error('create alert failed', e)
    }
  }

  const createHorizontalAt = (time: number, price: number): void => {
    drawings.value = [...drawings.value, {
      id: crypto.randomUUID(),
      type: 'horizontal_level',
      startTime: time,
      price,
      color: activeColor.value,
    }]
    persist()
  }

  const handleChartRightClick = (time: number | null, price: number | null): void => {
    if (time === null || price === null) return
    createHorizontalAt(time, price)
  }

  const handleChartClick = (time: number | null, price: number | null): void => {
    if (!drawingMode.value || price === null) return

    if (drawingMode.value === 'horizontal_level') {
      if (time === null) return
      createHorizontalAt(time, price)
      drawingMode.value = null
    } else if (drawingMode.value === 'trend_line') {
      if (!pendingTrendLineStart.value) {
        if (time === null) return
        pendingTrendLineStart.value = { time, price }
      } else {
        if (time === null) return
        drawings.value = [...drawings.value, {
          id: crypto.randomUUID(),
          type: 'trend_line',
          startTime: pendingTrendLineStart.value.time,
          startPrice: pendingTrendLineStart.value.price,
          endTime: time,
          endPrice: price,
          color: activeColor.value,
          extendLeft: activeExtendLeft.value,
          extendRight: activeExtendRight.value,
        }]
        persist()
        pendingTrendLineStart.value = null
        drawingMode.value = null
      }
    } else if (drawingMode.value === 'alert') {
      drawingMode.value = null
      void createAlertAt(price)
    }
  }

  const handleDrawingRightClick = (drawingId: string): void => {
    const target = drawings.value.find((d) => d.id === drawingId)
    if (!target) return

    if (target.type === 'alert') {
      if (trendContextMenu.value?.drawingId === drawingId) trendContextMenu.value = null
      activeAlertsApi?.remove(target.alertId)
      apiClient.deleteAlert(target.alertId).catch((e) => {
        console.error('delete alert failed', e)
      })
      return
    }

    if (target.type === 'trend_line' && target.backendAlertId) {
      const alertId = target.backendAlertId
      apiClient.deleteTrendAlert(alertId).catch((e) => {
        console.error('delete trend alert failed', e)
      })
      activeTrendAlertsApi?.remove(alertId)
    }

    drawings.value = drawings.value.filter((d) => d.id !== drawingId)
    persist()
    if (trendContextMenu.value?.drawingId === drawingId) {
      trendContextMenu.value = null
    }
    if (trendAlertModal.value?.drawingId === drawingId) {
      trendAlertModal.value = null
    }
  }

  const clearDrawings = (): void => {
    const trendsWithBackend = drawings.value.filter(
      (d): d is TrendLineDrawing => d.type === 'trend_line' && !!d.backendAlertId,
    )
    for (const t of trendsWithBackend) {
      if (!t.backendAlertId) continue
      const alertId = t.backendAlertId
      apiClient.deleteTrendAlert(alertId).catch((e) => {
        console.error('delete trend alert failed', e)
      })
      activeTrendAlertsApi?.remove(alertId)
    }
    const alerts = drawings.value.filter((d) => d.type === 'alert')
    drawings.value = alerts
    persist()
    drawingMode.value = null
    pendingTrendLineStart.value = null
    selectedDrawingId.value = null
    trendContextMenu.value = null
    trendAlertModal.value = null
  }

  const reloadDrawings = (): void => {
    drawingMode.value = null
    pendingTrendLineStart.value = null
    rebuildDrawings()
    void activeAlertsApi?.refresh()
  }

  return {
    drawings,
    drawingMode,
    activeColor,
    activeExtendRight,
    activeExtendLeft,
    pendingTrendLineStart,
    selectedDrawingId,
    magnetMode,
    effectiveMagnetMode,
    trendContextMenu,
    trendAlertModal,
    setDrawingMode,
    cancelDrawing,
    setActiveColor,
    setDrawingColor,
    setDrawingExtendRight,
    setDrawingExtendLeft,
    selectDrawing,
    toggleMagnetMode,
    setMagnetOverride,
    clearDrawings,
    handleChartClick,
    handleChartRightClick,
    handleDrawingRightClick,
    handleDrawingClickAction,
    handleAnchorDragMove,
    handleAnchorDragEnd,
    reloadDrawings,
    closeTrendContextMenu,
    openTrendAlertModal,
    closeTrendAlertModal,
    saveTrendAlert,
    removeTrendAlert,
  }
}

export type ChartDrawingsApi = ReturnType<typeof useChartDrawings>
export const ChartDrawingsKey: InjectionKey<ChartDrawingsApi> = Symbol('chart-drawings')
