<script setup lang="ts">
import type { SeriesMarker, Time } from 'lightweight-charts'
import { inject, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import {
  createCandlesChartController,
  type CandlesChartImpulseBoxInput,
  type CandlesChartCandleInput,
  type CandlesChartDensityInput,
  type CandlesChartLevelInput,
  type CandlesChartOverlayRect,
} from '@/shared/lib/charts/controller'
import type { AnchorHit, ChartDrawing, PendingTrendLine, RulerState } from '@/shared/lib/charts/drawings'
import type { FundingMarkerInput } from '@/shared/ui/candles-chart/model/fundingMarker'
import type { TwapMarkerEntry, TwapSliceMarkerReference } from '@/shared/ui/candles-chart/model/twapSliceMarker'
import type { AlgoSeriesEntry } from '@/shared/ui/candles-chart/model/algoSeriesMarker'
import type { PaneIndicator } from '@/shared/lib/charts/candles'

interface Props {
  candles: CandlesChartCandleInput[]
  levels?: CandlesChartLevelInput[]
  densities?: CandlesChartDensityInput[]
  markers?: SeriesMarker<Time>[]
  impulseBoxes?: CandlesChartImpulseBoxInput[]
  impulseBoxIntervalSeconds?: number
  tickSize?: string | null
  variant?: 'full' | 'compact' | 'mini'
  secondsVisible?: boolean
  showPaneControls?: boolean
  fitNonce?: number
  instrumentKey?: string
  drawings?: ChartDrawing[]
  serverTrendLines?: ChartDrawing[]
  drawingMode?: 'horizontal_level' | 'trend_line' | 'alert' | 'ruler' | null
  pendingTrendLine?: PendingTrendLine | null
  selectedDrawingId?: string | null
  magnetMode?: 'off' | 'weak'
  showVolume?: boolean
  candleCountdownText?: string | null
  fundingMarker?: FundingMarkerInput | null
  twapEntries?: TwapMarkerEntry[]
  twapSliceReference?: TwapSliceMarkerReference | null
  algoEntries?: AlgoSeriesEntry[]
  leftOverlayRects?: CandlesChartOverlayRect[]
}

interface LogicalRangeChangePayload {
  from: number
  to: number
  barsCount: number
}

const emit = defineEmits<{
  (event: 'logical-range-change', payload: LogicalRangeChangePayload): void
  (event: 'chart-click', payload: { logical: number | null; time: number | null; price: number | null }): void
  (event: 'drawing-right-click', drawingId: string): void
  (event: 'chart-right-click', payload: { logical: number | null; time: number | null; price: number | null }): void
  (event: 'cancel-pending-drawing'): void
  (event: 'drawing-select', drawingId: string | null): void
  (event: 'drawing-click-action', payload: { drawingId: string; x: number; y: number }): void
  (event: 'anchor-drag-move', payload: { drawingId: string; anchor: 'start' | 'end'; time: number | null; price: number | null }): void
  (event: 'anchor-drag-end', payload: { drawingId: string }): void
  (event: 'ruler-done'): void
  (event: 'hovered-volume-usd', volumeUsd: number | null): void
  (event: 'price-scale-width', width: number): void
  (event: 'indicator-remove', indicator: PaneIndicator): void
}>()

const props = withDefaults(defineProps<Props>(), {
  levels: () => [],
  densities: () => [],
  markers: () => [],
  impulseBoxes: () => [],
  impulseBoxIntervalSeconds: 60,
  tickSize: null,
  variant: 'full',
  secondsVisible: false,
  showPaneControls: true,
  fitNonce: 0,
  instrumentKey: '',
  drawings: () => [],
  drawingMode: null,
  pendingTrendLine: null,
  selectedDrawingId: null,
  magnetMode: 'off',
  showVolume: false,
  candleCountdownText: null,
  fundingMarker: null,
  twapEntries: () => [],
  twapSliceReference: null,
  algoEntries: () => [],
  leftOverlayRects: () => [],
})

const root = ref<HTMLElement | null>(null)
let chartController: ReturnType<typeof createCandlesChartController> | null = null
let unsubscribeLogicalRange: (() => void) | null = null
let unsubscribeClick: (() => void) | null = null
let unsubscribeHoveredVolume: (() => void) | null = null
let priceScaleWidthObserver: ResizeObserver | null = null
let lastEmittedPriceScaleWidth = -1
let priceScaleRaf = 0

const emitPriceScaleWidth = (): void => {
  if (!chartController) return
  const width = chartController.getPriceScaleWidth()
  if (width === lastEmittedPriceScaleWidth) return
  lastEmittedPriceScaleWidth = width
  emit('price-scale-width', width)
}

const schedulePriceScaleEmit = (): void => {
  if (priceScaleRaf !== 0) return
  priceScaleRaf = requestAnimationFrame(() => {
    priceScaleRaf = 0
    emitPriceScaleWidth()
  })
}

const bindLogicalRangeListener = (): void => {
  if (!chartController || unsubscribeLogicalRange) {
    return
  }
  unsubscribeLogicalRange = chartController.subscribeVisibleLogicalRangeChange((range) => {
    if (!range) {
      return
    }
    emit('logical-range-change', {
      from: range.from,
      to: range.to,
      barsCount: chartController?.getLoadedCandlesCount() ?? 0,
    })
  })
}

let suppressNextClick = false

const bindClickListener = (): void => {
  if (!chartController || unsubscribeClick) return
  unsubscribeClick = chartController.subscribeClick((params) => {
    if (suppressNextClick) {
      suppressNextClick = false
      return
    }
    emit('chart-click', params)
  })
}

const bindHoveredVolumeListener = (): void => {
  if (!chartController || unsubscribeHoveredVolume) return
  unsubscribeHoveredVolume = chartController.subscribeHoveredCandleVolumeUsd((value) => {
    emit('hovered-volume-usd', value)
  })
}

const onContextMenu = (e: MouseEvent): void => {
  e.preventDefault()
  if (!chartController || isFromTouch()) return
  if (rulerPhase) {
    dismissRuler()
    return
  }
  if (props.pendingTrendLine) {
    emit('cancel-pending-drawing')
    return
  }
  if (e.shiftKey) {
    const hitId = chartController.hitTestDrawingAtCursor()
    if (hitId) {
      emit('drawing-right-click', hitId)
    }
    return
  }
  const coords = chartController.getCursorPriceAndLogical()
  emit('chart-right-click', coords)
}

const syncDrawings = (): void => {
  chartController?.setDrawings([...(props.drawings ?? []), ...(props.serverTrendLines ?? [])])
}

const syncPendingTrendLine = (): void => {
  chartController?.setPendingTrendLine(props.pendingTrendLine ?? null)
}

const syncSelectedDrawingId = (): void => {
  chartController?.setSelectedDrawingId(props.selectedDrawingId ?? null)
}

const syncMagnetMode = (): void => {
  chartController?.setMagnetMode(props.magnetMode ?? 'off')
}

let dragState: AnchorHit | null = null
const alertHover = ref(false)

const onMouseMove = (): void => {
  if (isFromTouch()) return
  if (dragState || props.drawingMode || !chartController) {
    if (alertHover.value) alertHover.value = false
    return
  }
  const hit = chartController.hitTestDrawingAnchorAtCursor()
  const isAlert = hit !== null && props.drawings.some((d) => d.id === hit.drawingId && d.type === 'alert')
  if (alertHover.value !== isAlert) alertHover.value = isAlert
}

const onMouseLeave = (): void => {
  if (alertHover.value) alertHover.value = false
}

let rulerPhase: 'measuring' | 'pinned' | null = null
let rulerStartData: { price: number; logical: number } | null = null
let rulerSource: 'shift' | 'mmb' | 'button' | null = null

const buildRuler = (coords: { price: number | null; logical: number | null }): RulerState | null => {
  if (!rulerStartData || !chartController) return null
  if (coords.price === null || coords.logical === null) return null
  return {
    startPrice: rulerStartData.price,
    startLogical: rulerStartData.logical,
    endPrice: coords.price,
    endLogical: coords.logical,
    barIntervalSeconds: chartController.getBarIntervalSeconds(),
  }
}

const onRulerMove = (): void => {
  if (rulerPhase !== 'measuring' || !chartController) return
  chartController.setRuler(buildRuler(chartController.getCursorPriceAndLogical()))
}

const pinRuler = (): void => {
  rulerPhase = 'pinned'
  if (chartController) chartController.setChartInteraction(true)
  document.removeEventListener('mousemove', onRulerMove)
  document.removeEventListener('mouseup', onMmbUp)
  if (rulerSource === 'button') emit('ruler-done')
}

const dismissRuler = (): void => {
  if (chartController) {
    chartController.setRuler(null)
    chartController.setChartInteraction(true)
  }
  rulerPhase = null
  rulerStartData = null
  rulerSource = null
  document.removeEventListener('mousemove', onRulerMove)
  document.removeEventListener('mouseup', onMmbUp)
}

const beginMeasuring = (e: MouseEvent, source: 'shift' | 'mmb' | 'button'): void => {
  if (!chartController) return
  const coords = chartController.getCursorPriceAndLogical()
  if (coords.price === null || coords.logical === null) return
  e.preventDefault()
  chartController.setChartInteraction(false)
  rulerStartData = { price: coords.price, logical: coords.logical }
  rulerPhase = 'measuring'
  rulerSource = source
  document.addEventListener('mousemove', onRulerMove)
  if (source === 'mmb') {
    document.addEventListener('mouseup', onMmbUp)
  }
}

const onMmbUp = (e: MouseEvent): void => {
  if (e.button !== 1) return
  if (rulerPhase === 'measuring') pinRuler()
}

const onMouseDown = (e: MouseEvent): void => {
  if (isFromTouch()) return
  if (e.button === 0 && rulerPhase === 'pinned') {
    dismissRuler()
    suppressNextClick = true
    return
  }
  if (e.button === 0 && rulerPhase === 'measuring' && (rulerSource === 'shift' || rulerSource === 'button')) {
    pinRuler()
    suppressNextClick = true
    return
  }
  if (e.button === 1 && chartController) {
    if (rulerPhase) dismissRuler()
    beginMeasuring(e, 'mmb')
    return
  }
  if (e.button === 0 && e.shiftKey && chartController) {
    if (rulerPhase) dismissRuler()
    beginMeasuring(e, 'shift')
    suppressNextClick = true
    return
  }
  if (e.button === 0 && props.drawingMode === 'ruler' && chartController) {
    if (rulerPhase) dismissRuler()
    beginMeasuring(e, 'button')
    suppressNextClick = true
    return
  }
  if (e.button !== 0 || !chartController || props.drawingMode) return

  const anchorHit = chartController.hitTestDrawingAnchorAtCursor()
  if (anchorHit) {
    e.preventDefault()
    dragState = anchorHit
    chartController.setChartInteraction(false)
    document.addEventListener('mousemove', onDragMove)
    document.addEventListener('mouseup', onDragEnd)
    return
  }

  const lineHit = chartController.hitTestDrawingAtCursor()
  if (lineHit) {
    emit('drawing-select', lineHit)
    emit('drawing-click-action', { drawingId: lineHit, x: e.clientX, y: e.clientY })
  } else if (props.selectedDrawingId) {
    emit('drawing-select', null)
  }
}

const onDragMove = (): void => {
  if (!dragState || !chartController) return
  const coords = chartController.getCursorPriceAndLogical()
  emit('anchor-drag-move', { ...dragState, time: coords.time, price: coords.price })
}

const onDragEnd = (): void => {
  if (!chartController) return
  chartController.setChartInteraction(true)
  const draggedId = dragState?.drawingId ?? null
  dragState = null
  document.removeEventListener('mousemove', onDragMove)
  document.removeEventListener('mouseup', onDragEnd)
  if (draggedId !== null) {
    emit('anchor-drag-end', { drawingId: draggedId })
  }
}

const TOUCH_HIT_PX = 16
const TOUCH_TAP_SLOP_PX = 8
const TOUCH_MOUSE_GUARD_MS = 800

interface TouchDrag {
  pointerId: number
  hit: AnchorHit
  keepTime: number | null
  startX: number
  startY: number
  moved: boolean
}

interface TouchTap {
  pointerId: number
  startX: number
  startY: number
  drawingId: string | null
}

interface TouchTrend {
  pointerId: number
  startX: number
  startY: number
  start: { logical: number | null; time: number | null; price: number | null }
  started: boolean
}

let touchDrag: TouchDrag | null = null
let touchTrend: TouchTrend | null = null
let touchTap: TouchTap | null = null
let touchRulerPointerId: number | null = null
let isTouchActive = false
let lastTouchAt = 0

const isFromTouch = (): boolean => {
  return isTouchActive || performance.now() - lastTouchAt < TOUCH_MOUSE_GUARD_MS
}

const toLocalPoint = (e: PointerEvent): { x: number; y: number } | null => {
  const el = root.value
  if (!el) return null
  const rect = el.getBoundingClientRect()
  return { x: e.clientX - rect.left, y: e.clientY - rect.top }
}

const isBeyondTapSlop = (e: PointerEvent, startX: number, startY: number): boolean =>
  Math.hypot(e.clientX - startX, e.clientY - startY) > TOUCH_TAP_SLOP_PX

const emitDrawingTap = (drawingId: string, e: PointerEvent): void => {
  emit('drawing-select', drawingId)
  emit('drawing-click-action', { drawingId, x: e.clientX, y: e.clientY })
}

const beginTouchDrag = (e: PointerEvent, hit: AnchorHit, keepTime: number | null): void => {
  if (!chartController) return
  chartController.setChartInteraction(false)
  touchDrag = { pointerId: e.pointerId, hit, keepTime, startX: e.clientX, startY: e.clientY, moved: false }
  dragState = hit
  root.value?.setPointerCapture(e.pointerId)
}

const beginTouchRuler = (e: PointerEvent, x: number, y: number): void => {
  if (!chartController) return
  const coords = chartController.getPriceAndLogicalAt(x, y)
  if (coords.price === null || coords.logical === null) return
  chartController.setChartInteraction(false)
  rulerStartData = { price: coords.price, logical: coords.logical }
  rulerPhase = 'measuring'
  rulerSource = 'button'
  touchRulerPointerId = e.pointerId
  root.value?.setPointerCapture(e.pointerId)
}

const beginTouchTrend = (e: PointerEvent, x: number, y: number): void => {
  if (!chartController) return
  chartController.setChartInteraction(false)
  touchTrend = {
    pointerId: e.pointerId,
    startX: e.clientX,
    startY: e.clientY,
    start: chartController.getPriceAndLogicalAt(x, y),
    started: false,
  }
  root.value?.setPointerCapture(e.pointerId)
}

const onPointerDown = (e: PointerEvent): void => {
  if (e.pointerType !== 'touch' || !chartController) return
  isTouchActive = true
  const point = toLocalPoint(e)
  if (!point) return
  if (rulerPhase === 'pinned') {
    dismissRuler()
    return
  }
  if (props.drawingMode === 'ruler') {
    beginTouchRuler(e, point.x, point.y)
    return
  }
  if (props.drawingMode === 'trend_line' && !props.pendingTrendLine) {
    beginTouchTrend(e, point.x, point.y)
    return
  }
  if (props.drawingMode) return
  const anchorHit = chartController.hitTestDrawingAnchorAt(point.x, point.y, TOUCH_HIT_PX)
  if (anchorHit) {
    beginTouchDrag(e, anchorHit, null)
    return
  }
  const lineHit = chartController.hitTestDrawingAt(point.x, point.y, TOUCH_HIT_PX)
  const target = lineHit !== null ? props.drawings.find((d) => d.id === lineHit) : undefined
  if (target?.type === 'horizontal_level') {
    beginTouchDrag(e, { drawingId: target.id, anchor: 'start' }, target.startTime)
    return
  }
  if (target?.type === 'alert') {
    beginTouchDrag(e, { drawingId: target.id, anchor: 'start' }, null)
    return
  }
  touchTap = { pointerId: e.pointerId, startX: e.clientX, startY: e.clientY, drawingId: lineHit }
}

const onPointerMove = (e: PointerEvent): void => {
  if (e.pointerType !== 'touch' || !chartController) return
  const point = toLocalPoint(e)
  if (!point) return
  if (touchDrag && touchDrag.pointerId === e.pointerId) {
    if (!touchDrag.moved && !isBeyondTapSlop(e, touchDrag.startX, touchDrag.startY)) return
    touchDrag.moved = true
    const coords = chartController.getPriceAndLogicalAt(point.x, point.y)
    emit('anchor-drag-move', { ...touchDrag.hit, time: touchDrag.keepTime ?? coords.time, price: coords.price })
    return
  }
  if (touchRulerPointerId === e.pointerId && rulerPhase === 'measuring') {
    chartController.setRuler(buildRuler(chartController.getPriceAndLogicalAt(point.x, point.y)))
    return
  }
  if (touchTrend && touchTrend.pointerId === e.pointerId) {
    if (!touchTrend.started) {
      if (!isBeyondTapSlop(e, touchTrend.startX, touchTrend.startY)) return
      touchTrend.started = true
      emit('chart-click', touchTrend.start)
    }
    chartController.setCursorPoint(point.x, point.y)
    return
  }
  if (touchTap && touchTap.pointerId === e.pointerId && isBeyondTapSlop(e, touchTap.startX, touchTap.startY)) {
    touchTap = null
  }
}

const onTouchMove = (e: TouchEvent): void => {
  if (touchDrag || touchTrend || touchRulerPointerId !== null) e.preventDefault()
}

const finishTouch = (e: PointerEvent, isCancel: boolean): void => {
  if (e.pointerType !== 'touch') return
  isTouchActive = false
  lastTouchAt = performance.now()
  if (touchDrag && touchDrag.pointerId === e.pointerId) {
    const drag = touchDrag
    touchDrag = null
    dragState = null
    chartController?.setChartInteraction(true)
    if (drag.moved) emit('anchor-drag-end', { drawingId: drag.hit.drawingId })
    else if (!isCancel) emitDrawingTap(drag.hit.drawingId, e)
    return
  }
  if (touchTrend && touchTrend.pointerId === e.pointerId) {
    const trend = touchTrend
    touchTrend = null
    chartController?.setChartInteraction(true)
    if (!trend.started || !chartController) return
    const point = toLocalPoint(e)
    if (isCancel || !point) {
      emit('cancel-pending-drawing')
      return
    }
    emit('chart-click', chartController.getPriceAndLogicalAt(point.x, point.y))
    return
  }
  if (touchRulerPointerId === e.pointerId) {
    touchRulerPointerId = null
    if (rulerPhase !== 'measuring') return
    if (isCancel) dismissRuler()
    else pinRuler()
    return
  }
  const tap = touchTap
  touchTap = null
  if (isCancel || !tap || tap.pointerId !== e.pointerId) return
  if (tap.drawingId) emitDrawingTap(tap.drawingId, e)
  else if (props.selectedDrawingId) emit('drawing-select', null)
}

const ensureChart = (): void => {
  if (chartController || !root.value) {
    return
  }
  chartController = createCandlesChartController({
    root: root.value,
    variant: props.variant,
    secondsVisible: props.secondsVisible,
    showPaneControls: props.showPaneControls,
  })
  bindLogicalRangeListener()
  bindClickListener()
  bindHoveredVolumeListener()
  if (root.value) {
    priceScaleWidthObserver = new ResizeObserver(() => {
      emitPriceScaleWidth()
      syncLeftOverlayRects()
    })
    priceScaleWidthObserver.observe(root.value)
  }
  emitPriceScaleWidth()
}

const syncLevels = (): void => {
  if (!chartController) {
    return
  }
  if (props.levels.length === 0 || props.candles.length === 0) {
    chartController.setLevels([])
    return
  }
  chartController.setLevels(props.levels)
}

const syncDensities = (): void => {
  chartController?.setDensities(props.densities)
}

const isSameBar = (
  a: CandlesChartCandleInput | undefined,
  b: CandlesChartCandleInput | undefined,
): boolean => {
  if (a === b) return true
  if (a === undefined || b === undefined) return false
  return a.time === b.time
    && a.open === b.open
    && a.high === b.high
    && a.low === b.low
    && a.close === b.close
    && a.volume === b.volume
}

const syncCandles = (next: CandlesChartCandleInput[], prev: CandlesChartCandleInput[]): void => {
  ensureChart()
  if (!chartController) {
    return
  }
  const nextFirst = next[0]
  const prevFirst = prev[0]
  const nextLast = next[next.length - 1]
  const prevLast = prev[prev.length - 1]
  const earlierBarsUnchanged =
    next.length === prev.length
      ? isSameBar(next[next.length - 2], prev[prev.length - 2])
      : isSameBar(next[prev.length - 1], prev[prev.length - 1])
  const isIncrementalTailUpdate =
    nextFirst !== undefined
    && prevFirst !== undefined
    && nextLast !== undefined
    && prevLast !== undefined
    && next.length >= prev.length
    && next.length - prev.length <= 1
    && nextLast.time >= prevLast.time
    && nextFirst.time === prevFirst.time
    && earlierBarsUnchanged
  if (
    isIncrementalTailUpdate
    && nextLast
  ) {
    chartController.updateCandle(nextLast)
    if (next.length !== prev.length || nextLast.time !== prevLast?.time) {
      syncMarkers()
    }
  } else {
    chartController.setCandles(next)
    syncLevels()
    syncDensities()
    syncMarkers()
  }
  schedulePriceScaleEmit()
}

const markersOnOwnBars = (): SeriesMarker<Time>[] => {
  if (props.markers.length === 0) return props.markers
  const times = props.candles.map((candle) => candle.time)
  if (times.length === 0) return []
  const barSeconds = props.impulseBoxIntervalSeconds > 0 ? props.impulseBoxIntervalSeconds : 60
  const byBar = new Map<number, SeriesMarker<Time>>()

  for (const marker of props.markers) {
    const eventTime = Number(marker.time)
    if (!Number.isFinite(eventTime)) continue
    let low = 0
    let high = times.length - 1
    let found = -1
    while (low <= high) {
      const mid = (low + high) >> 1
      if (times[mid] <= eventTime) {
        found = mid
        low = mid + 1
      } else {
        high = mid - 1
      }
    }
    if (found < 0) continue
    const barTime = times[found]
    if (eventTime - barTime >= barSeconds) continue
    byBar.set(barTime, barTime === eventTime ? marker : { ...marker, time: barTime as Time })
  }

  return Array.from(byBar.values()).sort((left, right) => Number(left.time) - Number(right.time))
}

const syncMarkers = (): void => {
  chartController?.setMarkers(markersOnOwnBars())
}

const syncImpulseBoxes = (): void => {
  chartController?.setImpulseBoxes(props.impulseBoxes, props.impulseBoxIntervalSeconds)
}

const syncCandleCountdownText = (): void => {
  chartController?.setCandleCountdownText(props.candleCountdownText ?? null)
}

const chartShowTradingSessions = inject<Ref<boolean>>('chartShowTradingSessions', ref(false))

const syncTradingSessions = (): void => {
  chartController?.setTradingSessionsVisible(chartShowTradingSessions.value)
}

const syncFundingMarker = (): void => {
  chartController?.setFundingMarker(props.fundingMarker ?? null)
}

const syncTwapEntries = (): void => {
  chartController?.setTwapEntries(props.twapEntries ?? [])
}

const syncTwapSliceReference = (): void => {
  chartController?.setTwapSliceReference(props.twapSliceReference ?? null)
}

const syncAlgoEntries = (): void => {
  chartController?.setAlgoEntries(props.algoEntries ?? [])
}

const syncAlgoReference = (): void => {
  chartController?.setAlgoReference(props.twapSliceReference ?? null)
}

const syncTickSize = (): void => {
  chartController?.applyPriceFormatByTickSize(props.tickSize)
  schedulePriceScaleEmit()
}

const syncLeftOverlayRects = (): void => {
  if (!chartController) {
    return
  }
  const rects = props.leftOverlayRects ?? []
  const container = root.value
  if (rects.length === 0 || !container) {
    chartController.setLeftOverlayRects([])
    return
  }
  const base = container.getBoundingClientRect()
  chartController.setLeftOverlayRects(rects.map((rect) => ({
    left: rect.left - base.left,
    top: rect.top - base.top,
    right: rect.right - base.left,
    bottom: rect.bottom - base.top,
  })))
}

const fitContent = (): void => {
  chartController?.fitContent()
}

onMounted(() => {
  ensureChart()
  if (!chartController) {
    return
  }
  chartController.setCandles(props.candles)
  syncLevels()
  syncDensities()
  syncMarkers()
  syncImpulseBoxes()
  syncTickSize()
  syncDrawings()
  syncPendingTrendLine()
  syncSelectedDrawingId()
  syncMagnetMode()
  chartController.setOnIndicatorRemove((indicator) => {
    emit('indicator-remove', indicator)
  })
  syncShowVolume()
  syncTradingSessions()
  syncCandleCountdownText()
  syncFundingMarker()
  syncTwapEntries()
  syncTwapSliceReference()
  syncAlgoEntries()
  syncAlgoReference()
  syncLeftOverlayRects()
})

const syncShowVolume = (): void => {
  chartController?.setVolumeVisible(props.showVolume)
}

watch(
  () => props.candles,
  (next, prev) => {
    syncCandles(next, prev)
  },
)

watch(
  () => props.levels,
  () => {
    syncLevels()
  },
)

watch(
  () => props.densities,
  () => {
    syncDensities()
  },
)

watch(
  [() => props.markers, () => props.impulseBoxIntervalSeconds],
  () => {
    syncMarkers()
  },
)

watch(
  () => props.impulseBoxes,
  () => {
    syncImpulseBoxes()
  },
)

watch(
  () => props.impulseBoxIntervalSeconds,
  () => {
    syncImpulseBoxes()
  },
)

watch(
  () => props.tickSize,
  () => {
    syncTickSize()
  },
)

watch(
  () => props.leftOverlayRects,
  () => {
    syncLeftOverlayRects()
  },
)

watch(
  () => props.fitNonce,
  () => {
    fitContent()
  },
)

watch(
  () => props.instrumentKey,
  (next, prev) => {
    if (!next || next === prev) return
    chartController?.resetPriceScale()
  },
)

watch(
  () => props.drawings,
  () => {
    syncDrawings()
  },
)

watch(
  () => props.serverTrendLines,
  () => {
    syncDrawings()
  },
)

watch(
  () => props.pendingTrendLine,
  () => {
    syncPendingTrendLine()
  },
)

watch(chartShowTradingSessions, syncTradingSessions)

watch(
  () => props.showVolume,
  () => {
    syncShowVolume()
  },
)

watch(
  () => props.selectedDrawingId,
  () => {
    syncSelectedDrawingId()
  },
)

watch(
  () => props.magnetMode,
  () => {
    syncMagnetMode()
  },
)

watch(
  () => props.candleCountdownText,
  () => {
    syncCandleCountdownText()
  },
)

watch(
  () => props.fundingMarker,
  () => {
    syncFundingMarker()
  },
)

watch(
  () => props.twapEntries,
  () => {
    syncTwapEntries()
  },
)

watch(
  () => props.twapSliceReference,
  () => {
    syncTwapSliceReference()
    syncAlgoReference()
  },
)

watch(
  () => props.algoEntries,
  () => {
    syncAlgoEntries()
  },
)

onBeforeUnmount(() => {
  if (priceScaleRaf !== 0) {
    cancelAnimationFrame(priceScaleRaf)
    priceScaleRaf = 0
  }
  document.removeEventListener('mousemove', onDragMove)
  document.removeEventListener('mouseup', onDragEnd)
  document.removeEventListener('mousemove', onRulerMove)
  document.removeEventListener('mouseup', onMmbUp)
  if (unsubscribeClick) {
    unsubscribeClick()
    unsubscribeClick = null
  }
  if (unsubscribeLogicalRange) {
    unsubscribeLogicalRange()
    unsubscribeLogicalRange = null
  }
  if (unsubscribeHoveredVolume) {
    unsubscribeHoveredVolume()
    unsubscribeHoveredVolume = null
  }
  if (priceScaleWidthObserver) {
    priceScaleWidthObserver.disconnect()
    priceScaleWidthObserver = null
  }
  chartController?.destroy()
  chartController = null
})
</script>

<template>
  <div
    ref="root"
    class="candles-chart-viewport"
    :class="{
      'candles-chart-viewport_drawing': props.drawingMode,
      'candles-chart-viewport_grabbing': dragState,
      'candles-chart-viewport_alert-hover': alertHover,
    }"
    @contextmenu="onContextMenu"
    @mousedown="onMouseDown"
    @mousemove="onMouseMove"
    @mouseleave="onMouseLeave"
    @pointerdown="onPointerDown"
    @pointermove="onPointerMove"
    @pointerup="finishTouch($event, false)"
    @pointercancel="finishTouch($event, true)"
    @touchmove="onTouchMove"
  />
</template>

<style scoped lang="scss">
.candles-chart-viewport {
  width: 100%;
  height: 100%;
}

.candles-chart-viewport_drawing {
  cursor: crosshair;
}

.candles-chart-viewport_grabbing {
  cursor: grabbing;
}

.candles-chart-viewport_alert-hover {
  cursor: ns-resize;
}
</style>
