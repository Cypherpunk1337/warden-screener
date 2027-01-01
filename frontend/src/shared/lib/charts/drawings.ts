import {
  LineStyle,
  type IPriceLine,
  type ISeriesPrimitive,
  type IPrimitivePaneRenderer,
  type IPrimitivePaneView,
  type ITimeScaleApi,
  type Logical,
  type SeriesAttachedParameter,
  type Time,
} from 'lightweight-charts'
import type { CanvasRenderingTarget2D } from 'fancy-canvas'
import { isFiniteCoordinate } from '@/shared/ui/candles-chart/model/time'
import { chartFont } from '@/shared/lib/charts/fonts'

export interface HorizontalLevelDrawing {
  id: string
  type: 'horizontal_level'
  startTime: number
  price: number
  color: string
}

export type TrendAlertDirection = 'cross_up' | 'cross_down'

export interface TrendLineDrawing {
  id: string
  type: 'trend_line'
  startTime: number
  startPrice: number
  endTime: number
  endPrice: number
  color: string
  extendLeft?: boolean
  extendRight?: boolean
  touchPoints?: { time: number; price: number }[]
  backendAlertId?: string
  alertDirection?: TrendAlertDirection
}

export interface AlertDrawing {
  id: string
  type: 'alert'
  alertId: string
  price: number
  color: string
}

export type ChartDrawing = HorizontalLevelDrawing | TrendLineDrawing | AlertDrawing

export const ALERT_COLOR = '#f59e0b'

export interface AnchorHit {
  drawingId: string
  anchor: 'start' | 'end'
}

export interface PendingTrendLine {
  startTime: number
  startPrice: number
  color: string
  extendLeft?: boolean
  extendRight?: boolean
}

export interface RulerState {
  startPrice: number
  startLogical: number
  endPrice: number
  endLogical: number
  barIntervalSeconds: number
}

export const logicalToTime = (
  logical: number,
  candleTimes: number[],
  barIntervalSec: number,
): number | null => {
  const n = candleTimes.length
  if (n === 0 || barIntervalSec <= 0) return null
  if (logical <= 0) {
    const first = candleTimes[0]!
    return Math.round(first + logical * barIntervalSec)
  }
  if (logical >= n - 1) {
    const last = candleTimes[n - 1]!
    return Math.round(last + (logical - (n - 1)) * barIntervalSec)
  }
  const lo = Math.floor(logical)
  const hi = lo + 1
  const frac = logical - lo
  const tLo = candleTimes[lo]!
  const tHi = candleTimes[hi]!
  return Math.round(tLo + (tHi - tLo) * frac)
}

export const timeToLogical = (
  time: number,
  candleTimes: number[],
  barIntervalSec: number,
): number | null => {
  const n = candleTimes.length
  if (n === 0 || barIntervalSec <= 0) return null

  const firstTime = candleTimes[0]!
  const lastTime = candleTimes[n - 1]!

  if (time > lastTime) {
    return (n - 1) + (time - lastTime) / barIntervalSec
  }
  if (time < firstTime) {
    return (time - firstTime) / barIntervalSec
  }

  let lo = 0
  let hi = n - 1
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1
    if (candleTimes[mid]! <= time) lo = mid
    else hi = mid - 1
  }
  const baseTime = candleTimes[lo]!
  const nextTime = lo + 1 < n ? candleTimes[lo + 1]! : baseTime + barIntervalSec
  const span = nextTime - baseTime
  const frac = span > 0 ? (time - baseTime) / span : 0
  return lo + frac
}

export const timeToX = (
  timeScale: ITimeScaleApi<Time>,
  candleTimes: number[],
  barIntervalSec: number,
  time: number,
): number | null => {
  const logical = timeToLogical(time, candleTimes, barIntervalSec)
  if (logical === null) return null
  const intL = Math.floor(logical)
  const frac = logical - intL
  const xLeft = timeScale.logicalToCoordinate(intL as Logical)
  if (xLeft === null || !Number.isFinite(Number(xLeft))) return null
  if (frac === 0) return Number(xLeft)
  const xRight = timeScale.logicalToCoordinate((intL + 1) as Logical)
  if (xRight === null || !Number.isFinite(Number(xRight))) return Number(xLeft)
  return Number(xLeft) + frac * (Number(xRight) - Number(xLeft))
}

const formatRulerDuration = (seconds: number): string => {
  if (seconds < 60) return `${seconds}с`
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return `${minutes}м`
  const hours = Math.floor(minutes / 60)
  const remMin = minutes % 60
  if (hours < 24) return remMin > 0 ? `${hours}ч ${remMin}м` : `${hours}ч`
  const days = Math.floor(hours / 24)
  const remHours = hours % 24
  return remHours > 0 ? `${days}д ${remHours}ч` : `${days}д`
}

const formatCompactNumber = (value: number): string => {
  const abs = Math.abs(value)
  if (abs >= 1_000_000_000) return `${(value / 1_000_000_000).toFixed(2)}B`
  if (abs >= 1_000_000) return `${(value / 1_000_000).toFixed(2)}M`
  if (abs >= 1_000) return `${(value / 1_000).toFixed(2)}K`
  return value.toFixed(0)
}

const HIT_TEST_THRESHOLD_PX = 6
const ANCHOR_RADIUS = 4
const ANCHOR_HIT_RADIUS = 8

const pointToSegmentDistance = (px: number, py: number, x1: number, y1: number, x2: number, y2: number): number => {
  const dx = x2 - x1
  const dy = y2 - y1
  const lenSq = dx * dx + dy * dy
  if (lenSq === 0) return Math.sqrt((px - x1) ** 2 + (py - y1) ** 2)
  let t = ((px - x1) * dx + (py - y1) * dy) / lenSq
  t = Math.max(0, Math.min(1, t))
  const cx = x1 + t * dx
  const cy = y1 + t * dy
  return Math.sqrt((px - cx) ** 2 + (py - cy) ** 2)
}

const trendLineDrawPoints = (
  x1: number,
  y1: number,
  x2: number,
  y2: number,
  extendLeft: boolean,
  extendRight: boolean,
  width: number,
): { ax: number; ay: number; bx: number; by: number } => {
  if (Math.abs(x2 - x1) < 0.001) {
    return { ax: x1, ay: y1, bx: x2, by: y2 }
  }
  const slope = (y2 - y1) / (x2 - x1)
  const yAt = (x: number): number => y1 + slope * (x - x1)
  const leftX = extendLeft ? 0 : Math.min(x1, x2)
  const rightX = extendRight ? width : Math.max(x1, x2)
  return { ax: leftX, ay: yAt(leftX), bx: rightX, by: yAt(rightX) }
}

const LEVEL_LABEL_GAP = 3

const distSq = (x1: number, y1: number, x2: number, y2: number): number =>
  (x1 - x2) ** 2 + (y1 - y2) ** 2

class DrawingsRenderer implements IPrimitivePaneRenderer {
  private attached: SeriesAttachedParameter<Time> | null = null
  private drawings: ChartDrawing[] = []
  private candleTimes: number[] = []
  private candleQuoteVolumes: Map<number, number> = new Map()
  private barIntervalSec = 60
  private pendingTrendLine: PendingTrendLine | null = null
  private cursorPoint: { x: number; y: number } | null = null
  private selectedId: string | null = null
  private hoveredId: string | null = null
  private ruler: RulerState | null = null
  private lastWidth = 0
  private priceDecimals = 4

  setAttached(attached: SeriesAttachedParameter<Time> | null): void {
    this.attached = attached
  }

  setDrawings(items: ChartDrawing[]): void {
    this.drawings = items
  }

  setCandleTimes(times: number[]): void {
    this.candleTimes = times
  }

  setBarIntervalSec(seconds: number): void {
    if (seconds > 0) this.barIntervalSec = seconds
  }

  setCandleQuoteVolumes(values: Map<number, number>): void {
    this.candleQuoteVolumes = values
  }

  setPriceDecimals(decimals: number): void {
    this.priceDecimals = decimals
  }

  setPendingTrendLine(pending: PendingTrendLine | null): void {
    this.pendingTrendLine = pending
  }

  setCursorPoint(point: { x: number; y: number } | null): void {
    this.cursorPoint = point
  }

  setSelectedId(id: string | null): void {
    this.selectedId = id
  }

  setHoveredId(id: string | null): void {
    this.hoveredId = id
  }

  setRuler(ruler: RulerState | null): void {
    this.ruler = ruler
  }

  hasRuler(): boolean {
    return this.ruler !== null
  }

  hasPending(): boolean {
    return this.pendingTrendLine !== null
  }

  draw(target: CanvasRenderingTarget2D): void {
    const attached = this.attached
    if (!attached) return

    const hasSomething = this.drawings.length > 0 || (this.pendingTrendLine && this.cursorPoint) || this.ruler
    if (!hasSomething) return

    target.useMediaCoordinateSpace(({ context, mediaSize }: { context: CanvasRenderingContext2D; mediaSize: { width: number; height: number } }) => {
      this.lastWidth = mediaSize.width
      context.save()
      context.lineWidth = 1

      for (const drawing of this.drawings) {
        if (drawing.type === 'horizontal_level') {
          this.drawHorizontalLevel(context, mediaSize, attached, drawing)
        } else if (drawing.type === 'trend_line') {
          this.drawTrendLine(context, mediaSize, attached, drawing)
        }
      }

      if (this.pendingTrendLine && this.cursorPoint) {
        this.drawPendingTrendLine(context, mediaSize, attached)
      }

      if (this.ruler) {
        this.drawRuler(context, attached, this.ruler)
      }

      context.restore()
    })
  }

  private drawAnchor(ctx: CanvasRenderingContext2D, x: number, y: number, color: string): void {
    ctx.beginPath()
    ctx.arc(x, y, ANCHOR_RADIUS, 0, Math.PI * 2)
    ctx.fillStyle = color
    ctx.fill()
    ctx.strokeStyle = '#fff'
    ctx.lineWidth = 1.5
    ctx.stroke()
    ctx.lineWidth = 1
  }

  private drawHorizontalLevel(
    ctx: CanvasRenderingContext2D,
    mediaSize: { width: number; height: number },
    attached: SeriesAttachedParameter<Time>,
    drawing: HorizontalLevelDrawing,
  ): void {
    const y = attached.series.priceToCoordinate(drawing.price)
    if (!isFiniteCoordinate(y)) return

    const rawStartX = timeToX(attached.chart.timeScale(), this.candleTimes, this.barIntervalSec, drawing.startTime)
    const startX = rawStartX !== null ? rawStartX : 0

    ctx.beginPath()
    ctx.strokeStyle = drawing.color
    ctx.setLineDash([])
    ctx.moveTo(startX, y)
    ctx.lineTo(mediaSize.width, y)
    ctx.stroke()

    ctx.font = chartFont(600, 10)
    ctx.textAlign = 'left'
    ctx.textBaseline = 'bottom'
    ctx.fillStyle = drawing.color
    ctx.fillText(drawing.price.toFixed(this.priceDecimals), startX + LEVEL_LABEL_GAP, y - LEVEL_LABEL_GAP)

    if (this.selectedId === drawing.id || this.hoveredId === drawing.id) {
      this.drawAnchor(ctx, startX, y, drawing.color)
    }
  }

  private drawTrendLine(
    ctx: CanvasRenderingContext2D,
    mediaSize: { width: number; height: number },
    attached: SeriesAttachedParameter<Time>,
    drawing: TrendLineDrawing,
  ): void {
    const timeScale = attached.chart.timeScale()
    const x1 = timeToX(timeScale, this.candleTimes, this.barIntervalSec, drawing.startTime)
    const x2 = timeToX(timeScale, this.candleTimes, this.barIntervalSec, drawing.endTime)
    const y1 = attached.series.priceToCoordinate(drawing.startPrice)
    const y2 = attached.series.priceToCoordinate(drawing.endPrice)

    if (!isFiniteCoordinate(x1) || !isFiniteCoordinate(y1) || !isFiniteCoordinate(x2) || !isFiniteCoordinate(y2)) return

    const hasAlert = !!drawing.backendAlertId
    const color = hasAlert ? ALERT_COLOR : drawing.color
    const dash = hasAlert ? [2, 2] : []
    const extendLeft = drawing.extendLeft === true
    const extendRight = drawing.extendRight !== false
    const { ax, ay, bx, by } = trendLineDrawPoints(x1, y1, x2, y2, extendLeft, extendRight, mediaSize.width)

    ctx.beginPath()
    ctx.strokeStyle = color
    ctx.setLineDash(dash)
    ctx.moveTo(ax, ay)
    ctx.lineTo(bx, by)
    ctx.stroke()

    if (drawing.touchPoints && drawing.touchPoints.length > 0) {
      const half = 3
      ctx.setLineDash([])
      ctx.strokeStyle = color
      for (const tp of drawing.touchPoints) {
        const txRaw = timeToX(timeScale, this.candleTimes, this.barIntervalSec, tp.time)
        const tyRaw = attached.series.priceToCoordinate(tp.price)
        if (!isFiniteCoordinate(txRaw) || !isFiniteCoordinate(tyRaw)) continue
        const tx = Number(txRaw)
        const ty = Number(tyRaw)
        ctx.strokeRect(tx - half, ty - half, half * 2, half * 2)
      }
    }

    if (this.selectedId === drawing.id || this.hoveredId === drawing.id) {
      this.drawAnchor(ctx, x1, y1, color)
      this.drawAnchor(ctx, x2, y2, color)
    }
  }

  private drawPendingTrendLine(
    ctx: CanvasRenderingContext2D,
    mediaSize: { width: number; height: number },
    attached: SeriesAttachedParameter<Time>,
  ): void {
    const pending = this.pendingTrendLine!
    const cursor = this.cursorPoint!
    const x1 = timeToX(attached.chart.timeScale(), this.candleTimes, this.barIntervalSec, pending.startTime)
    const y1 = attached.series.priceToCoordinate(pending.startPrice)

    if (!isFiniteCoordinate(x1) || !isFiniteCoordinate(y1)) return

    const extendLeft = pending.extendLeft === true
    const extendRight = pending.extendRight !== false
    const { ax, ay, bx, by } = trendLineDrawPoints(x1, y1, cursor.x, cursor.y, extendLeft, extendRight, mediaSize.width)
    ctx.beginPath()
    ctx.strokeStyle = pending.color
    ctx.setLineDash([4, 3])
    ctx.moveTo(ax, ay)
    ctx.lineTo(bx, by)
    ctx.stroke()
  }

  private drawRuler(
    ctx: CanvasRenderingContext2D,
    attached: SeriesAttachedParameter<Time>,
    r: RulerState,
  ): void {
    const timeScale = attached.chart.timeScale()
    const sxRaw = timeScale.logicalToCoordinate(r.startLogical as Logical)
    const exRaw = timeScale.logicalToCoordinate(r.endLogical as Logical)
    const sx = sxRaw !== null ? Number(sxRaw) : null
    const ex = exRaw !== null ? Number(exRaw) : null
    const sy = attached.series.priceToCoordinate(r.startPrice)
    const ey = attached.series.priceToCoordinate(r.endPrice)
    if (!isFiniteCoordinate(sx) || !isFiniteCoordinate(sy) || !isFiniteCoordinate(ex) || !isFiniteCoordinate(ey)) return

    const diff = r.endPrice - r.startPrice
    const isUp = diff >= 0
    const accentColor = isUp ? '#22c55e' : '#ef4444'
    const strokeColor = isUp ? 'rgba(34, 197, 94, 0.7)' : 'rgba(239, 68, 68, 0.7)'
    const fillColor = isUp ? 'rgba(34, 197, 94, 0.07)' : 'rgba(239, 68, 68, 0.07)'
    const labelBg = isUp ? 'rgba(34, 197, 94, 0.95)' : 'rgba(239, 68, 68, 0.95)'

    const left = Math.min(sx, ex)
    const right = Math.max(sx, ex)
    const top = Math.min(sy, ey)
    const bottom = Math.max(sy, ey)

    this.buildRoundedRectPath(ctx, left, top, right - left, bottom - top, 6)
    ctx.fillStyle = fillColor
    ctx.fill()

    ctx.save()
    ctx.strokeStyle = strokeColor
    ctx.lineWidth = 1
    ctx.setLineDash([5, 3])
    this.buildRoundedRectPath(ctx, left, top, right - left, bottom - top, 6)
    ctx.stroke()
    ctx.restore()

    ctx.fillStyle = accentColor
    ctx.beginPath()
    ctx.arc(sx, sy, 3.5, 0, Math.PI * 2)
    ctx.fill()
    ctx.beginPath()
    ctx.arc(ex, ey, 3.5, 0, Math.PI * 2)
    ctx.fill()

    const pct = r.startPrice !== 0 ? (diff / r.startPrice) * 100 : 0
    const sign = diff >= 0 ? '+' : ''
    const line1 = `${sign}${pct.toFixed(2)}%`
    const bars = Math.round(r.endLogical - r.startLogical)
    const durationText = formatRulerDuration(Math.abs(bars) * r.barIntervalSeconds)
    const lo = Math.floor(Math.min(r.startLogical, r.endLogical))
    const hi = Math.ceil(Math.max(r.startLogical, r.endLogical))
    const lastIdx = this.candleTimes.length - 1
    const startIdx = Math.max(0, lo)
    const endIdx = Math.min(lastIdx, hi)
    let sumQuoteVolume = 0
    for (let i = startIdx; i <= endIdx; i++) {
      const t = this.candleTimes[i]
      if (t === undefined) continue
      const value = this.candleQuoteVolumes.get(t)
      if (typeof value === 'number' && Number.isFinite(value)) {
        sumQuoteVolume += value
      }
    }
    const line2 = sumQuoteVolume > 0
      ? `${durationText}, $${formatCompactNumber(sumQuoteVolume)}`
      : durationText

    ctx.font = chartFont(600, 12)
    const w1 = ctx.measureText(line1).width
    const w2 = ctx.measureText(line2).width
    const padX = 10
    const padY = 5
    const lineH = 14
    const boxW = Math.max(w1, w2) + padX * 2
    const boxH = lineH * 2 + padY * 2
    const midX = (sx + ex) / 2
    const boxX = midX - boxW / 2
    const boxY = isUp ? top - boxH - 8 : bottom + 8

    this.buildRoundedRectPath(ctx, boxX, boxY, boxW, boxH, 6)
    ctx.fillStyle = labelBg
    ctx.fill()

    ctx.fillStyle = '#fff'
    ctx.textBaseline = 'top'
    ctx.textAlign = 'center'
    ctx.fillText(line1, midX, boxY + padY)
    ctx.fillText(line2, midX, boxY + padY + lineH)
    ctx.textAlign = 'start'
  }

  private buildRoundedRectPath(
    ctx: CanvasRenderingContext2D,
    x: number,
    y: number,
    w: number,
    h: number,
    radius: number,
  ): void {
    const r = Math.min(radius, w / 2, h / 2)
    ctx.beginPath()
    ctx.moveTo(x + r, y)
    ctx.lineTo(x + w - r, y)
    ctx.arcTo(x + w, y, x + w, y + r, r)
    ctx.lineTo(x + w, y + h - r)
    ctx.arcTo(x + w, y + h, x + w - r, y + h, r)
    ctx.lineTo(x + r, y + h)
    ctx.arcTo(x, y + h, x, y + h - r, r)
    ctx.lineTo(x, y + r)
    ctx.arcTo(x, y, x + r, y, r)
    ctx.closePath()
  }

  hitTest(x: number, y: number, threshold = HIT_TEST_THRESHOLD_PX): string | null {
    const attached = this.attached
    if (!attached || this.drawings.length === 0) return null

    for (const drawing of this.drawings) {
      if (drawing.type === 'horizontal_level') {
        const drawingY = attached.series.priceToCoordinate(drawing.price)
        if (!isFiniteCoordinate(drawingY) || Math.abs(y - drawingY) > threshold) continue
        const rawStartX = timeToX(attached.chart.timeScale(), this.candleTimes, this.barIntervalSec, drawing.startTime)
        const startX = rawStartX !== null ? rawStartX : 0
        if (x >= startX - threshold) {
          return drawing.id
        }
      } else if (drawing.type === 'alert') {
        const drawingY = attached.series.priceToCoordinate(drawing.price)
        if (!isFiniteCoordinate(drawingY) || Math.abs(y - drawingY) > threshold) continue
        return drawing.id
      } else {
        const timeScale = attached.chart.timeScale()
        const x1 = timeToX(timeScale, this.candleTimes, this.barIntervalSec, drawing.startTime)
        const x2 = timeToX(timeScale, this.candleTimes, this.barIntervalSec, drawing.endTime)
        const y1 = attached.series.priceToCoordinate(drawing.startPrice)
        const y2 = attached.series.priceToCoordinate(drawing.endPrice)

        if (!isFiniteCoordinate(x1) || !isFiniteCoordinate(y1) || !isFiniteCoordinate(x2) || !isFiniteCoordinate(y2)) continue

        const extendLeft = drawing.extendLeft === true
        const extendRight = drawing.extendRight !== false
        const { ax, ay, bx, by } = trendLineDrawPoints(x1, y1, x2, y2, extendLeft, extendRight, this.lastWidth)
        const dist = pointToSegmentDistance(x, y, ax, ay, bx, by)
        if (dist <= threshold) {
          return drawing.id
        }
      }
    }

    return null
  }

  hitTestAnchor(x: number, y: number, radius = ANCHOR_HIT_RADIUS): AnchorHit | null {
    const attached = this.attached
    const targetId = this.selectedId ?? this.hoveredId
    if (!attached || !targetId) return null

    const drawing = this.drawings.find((d) => d.id === targetId)
    if (!drawing) return null

    const timeScale = attached.chart.timeScale()
    const thresholdSq = radius ** 2

    if (drawing.type === 'horizontal_level') {
      const rawStartX = timeToX(timeScale, this.candleTimes, this.barIntervalSec, drawing.startTime)
      const ay = attached.series.priceToCoordinate(drawing.price)
      const ax = rawStartX !== null ? rawStartX : 0
      if (isFiniteCoordinate(ay) && distSq(x, y, ax, ay) <= thresholdSq) {
        return { drawingId: drawing.id, anchor: 'start' }
      }
    } else if (drawing.type === 'alert') {
      const ay = attached.series.priceToCoordinate(drawing.price)
      if (isFiniteCoordinate(ay) && Math.abs(y - ay) <= radius) {
        return { drawingId: drawing.id, anchor: 'start' }
      }
    } else if (drawing.type === 'trend_line') {
      const x1 = timeToX(timeScale, this.candleTimes, this.barIntervalSec, drawing.startTime)
      const y1 = attached.series.priceToCoordinate(drawing.startPrice)
      if (isFiniteCoordinate(x1) && isFiniteCoordinate(y1) && distSq(x, y, x1, y1) <= thresholdSq) {
        return { drawingId: drawing.id, anchor: 'start' }
      }
      const x2 = timeToX(timeScale, this.candleTimes, this.barIntervalSec, drawing.endTime)
      const y2 = attached.series.priceToCoordinate(drawing.endPrice)
      if (isFiniteCoordinate(x2) && isFiniteCoordinate(y2) && distSq(x, y, x2, y2) <= thresholdSq) {
        return { drawingId: drawing.id, anchor: 'end' }
      }
    }

    return null
  }
}

class DrawingsPaneView implements IPrimitivePaneView {
  private readonly rendererImpl: DrawingsRenderer

  constructor(rendererImpl: DrawingsRenderer) {
    this.rendererImpl = rendererImpl
  }

  zOrder(): 'top' {
    return 'top'
  }

  renderer(): IPrimitivePaneRenderer {
    return this.rendererImpl
  }
}

export class DrawingsPrimitive implements ISeriesPrimitive<Time> {
  private attachedParam: SeriesAttachedParameter<Time> | null = null
  private readonly rendererImpl = new DrawingsRenderer()
  private readonly paneViewImpl = new DrawingsPaneView(this.rendererImpl)
  private readonly alertPriceLines = new Map<string, IPriceLine>()
  private lastHoveredId: string | null = null

  attached(param: SeriesAttachedParameter<Time>): void {
    this.attachedParam = param
    this.rendererImpl.setAttached(param)
  }

  detached(): void {
    this.clearAlertPriceLines()
    this.attachedParam = null
    this.rendererImpl.setAttached(null)
  }

  paneViews(): readonly IPrimitivePaneView[] {
    return [this.paneViewImpl]
  }

  setDrawings(items: ChartDrawing[]): void {
    this.rendererImpl.setDrawings(items)
    this.syncAlertPriceLines(items)
    this.attachedParam?.requestUpdate()
  }

  private syncAlertPriceLines(items: ChartDrawing[]): void {
    const attached = this.attachedParam
    if (!attached) return

    const desired = new Map<string, AlertDrawing>()
    for (const d of items) {
      if (d.type === 'alert') desired.set(d.id, d)
    }

    for (const [id, line] of this.alertPriceLines) {
      if (!desired.has(id)) {
        attached.series.removePriceLine(line)
        this.alertPriceLines.delete(id)
      }
    }

    for (const [id, d] of desired) {
      const existing = this.alertPriceLines.get(id)
      if (existing) {
        existing.applyOptions({ price: d.price, color: d.color })
        continue
      }
      const line = attached.series.createPriceLine({
        price: d.price,
        color: d.color,
        lineWidth: 1,
        lineStyle: LineStyle.Dashed,
        axisLabelVisible: true,
      })
      this.alertPriceLines.set(id, line)
    }
  }

  private clearAlertPriceLines(): void {
    const attached = this.attachedParam
    if (attached) {
      for (const line of this.alertPriceLines.values()) {
        attached.series.removePriceLine(line)
      }
    }
    this.alertPriceLines.clear()
  }

  setCandleTimes(times: number[]): void {
    this.rendererImpl.setCandleTimes(times)
    this.attachedParam?.requestUpdate()
  }

  setBarIntervalSec(seconds: number): void {
    this.rendererImpl.setBarIntervalSec(seconds)
    this.attachedParam?.requestUpdate()
  }

  setPriceDecimals(decimals: number): void {
    this.rendererImpl.setPriceDecimals(decimals)
  }

  setCandleQuoteVolumes(values: Map<number, number>): void {
    this.rendererImpl.setCandleQuoteVolumes(values)
    this.attachedParam?.requestUpdate()
  }

  setPendingTrendLine(pending: PendingTrendLine | null): void {
    this.rendererImpl.setPendingTrendLine(pending)
    this.attachedParam?.requestUpdate()
  }

  setCursorPoint(point: { x: number; y: number } | null): void {
    this.rendererImpl.setCursorPoint(point)
    const newHovered = point ? this.rendererImpl.hitTest(point.x, point.y) : null
    const hoverChanged = newHovered !== this.lastHoveredId
    this.lastHoveredId = newHovered
    this.rendererImpl.setHoveredId(newHovered)
    if (this.rendererImpl.hasPending() || this.rendererImpl.hasRuler() || hoverChanged) {
      this.attachedParam?.requestUpdate()
    }
  }

  setRuler(ruler: RulerState | null): void {
    this.rendererImpl.setRuler(ruler)
    this.attachedParam?.requestUpdate()
  }

  setSelectedId(id: string | null): void {
    this.rendererImpl.setSelectedId(id)
    this.attachedParam?.requestUpdate()
  }

  hitTestDrawing(x: number, y: number, threshold?: number): string | null {
    return this.rendererImpl.hitTest(x, y, threshold)
  }

  hitTestDrawingAnchor(x: number, y: number, radius?: number): AnchorHit | null {
    return this.rendererImpl.hitTestAnchor(x, y, radius)
  }
}
