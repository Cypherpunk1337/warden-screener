import {
  createSeriesMarkers,
  type IPriceLine,
  type ISeriesPrimitive,
  type IPrimitivePaneRenderer,
  type IPrimitivePaneView,
  type MouseEventParams,
  type SeriesAttachedParameter,
  type SeriesMarker,
  type Time,
  type CandlestickData,
} from 'lightweight-charts'
import type { CanvasRenderingTarget2D } from 'fancy-canvas'
import { watch } from 'vue'
import { createCandlesChart, type PaneIndicator } from '@/shared/lib/charts/candles'
import { useChartAppearance } from '@/shared/lib/charts/appearance'
import { levelTimeframeSeconds } from '@/shared/lib/levelTimeframes'
import { DrawingsPrimitive, logicalToTime, type AnchorHit, type ChartDrawing, type PendingTrendLine } from '@/shared/lib/charts/drawings'
import {
  createDensityAnnotationsPrimitive,
  type CandlesChartDensityInput,
} from '@/shared/ui/candles-chart/model/densityAnnotations'
import { createCandleCountdownPrimitive } from '@/shared/ui/candles-chart/model/candleCountdown'
import { createFundingMarkerPrimitive, type FundingMarkerInput } from '@/shared/ui/candles-chart/model/fundingMarker'
import { createTradingSessionsPrimitive } from '@/shared/ui/candles-chart/model/tradingSessions'
import { createTwapSliceMarkerPrimitive, type TwapMarkerEntry, type TwapSliceMarkerReference } from '@/shared/ui/candles-chart/model/twapSliceMarker'
import { createAlgoSeriesMarkerPrimitive, type AlgoSeriesEntry, type AlgoSeriesReference } from '@/shared/ui/candles-chart/model/algoSeriesMarker'
import {
  findCandleIndexAtOrBefore,
  isFiniteCoordinate,
  normalizeCandleTimes,
  resolveTimeCoordinate,
  timeToCoordinate,
  upsertCandleTime,
  type TimeScaleHandle,
} from '@/shared/ui/candles-chart/model/time'
import { chartFont } from '@/shared/lib/charts/fonts'

export type { CandlesChartDensityInput } from '@/shared/ui/candles-chart/model/densityAnnotations'

export interface CandlesChartCandleInput {
  time: number
  open: number
  high: number
  low: number
  close: number
  volume?: number
}

const VOLUME_UP_COLOR = 'rgba(34, 197, 94, 0.45)'
const VOLUME_DOWN_COLOR = 'rgba(239, 68, 68, 0.45)'

export interface CandlesChartLevelInput {
  timeframe?: string
  tolerancePct?: number
  side?: 'support' | 'resistance'
  breakout: boolean
  price: number
  levelTime: number
  breakoutTime?: number | null
  touchCount?: number
  touchTimes?: number[]
  setup?: boolean
}

export interface CandlesChartOverlayRect {
  left: number
  top: number
  right: number
  bottom: number
}

export interface CandlesChartImpulseBoxInput {
  time: number
  direction: 'long' | 'short'
  basePrice: number
  impulsePrice: number
  percent: number
  netVolume: number | null
}

interface CreateCandlesChartControllerParams {
  root: HTMLElement
  variant?: 'full' | 'compact' | 'mini'
  secondsVisible?: boolean
  showPaneControls?: boolean
}

interface LevelTouchBar {
  time: number
  high: number
  low: number
}

interface LevelLinePoint {
  timeframe: string
  tolerancePct: number
  side: 'support' | 'resistance'
  breakout: boolean
  price: number
  levelTime: number
  breakoutTime: number | null
  touchCount: number
  touchTimes: number[]
  setup: boolean
}

interface LevelResolvedTime {
  tailRevision: number
  isFinal: boolean
  value: number | null
}

interface LevelResolvedTimes {
  barsRevision: number
  breakout: LevelResolvedTime | null
  touches: Map<number, LevelResolvedTime>
}

const findLevelBarIndexAtOrAfter = (bars: LevelTouchBar[], time: number): number => {
  let low = 0
  let high = bars.length
  while (low < high) {
    const middle = (low + high) >> 1
    if (bars[middle]!.time < time) {
      low = middle + 1
    } else {
      high = middle
    }
  }
  return low
}

interface ImpulseBoxPoint {
  leftIndex: number
  rightIndex: number
  topPrice: number
  bottomPrice: number
  direction: 'long' | 'short'
  timeText: string
  netVolumeText: string
  percentText: string
}

const LEVEL_ACTIVE_ALPHA = 0.4
const LEVEL_LABEL_ALPHA = 0.95

const { appearance: levelAppearance } = useChartAppearance()

const hexToRgba = (hex: string, alpha: number): string => {
  const normalized = hex.replace('#', '')
  if (normalized.length !== 6) {
    return hex
  }
  const r = Number.parseInt(normalized.slice(0, 2), 16)
  const g = Number.parseInt(normalized.slice(2, 4), 16)
  const b = Number.parseInt(normalized.slice(4, 6), 16)
  if (!Number.isFinite(r) || !Number.isFinite(g) || !Number.isFinite(b)) {
    return hex
  }
  return `rgba(${r}, ${g}, ${b}, ${alpha})`
}
const LEVEL_BROKEN_COLOR = 'rgba(148, 163, 184, 0.38)'
const LEVEL_DASH_PATTERN = [6, 4]
const LEVEL_SETUP_COLOR = 'rgba(245, 158, 11, 0.92)'
const LEVEL_SETUP_TOUCH_RADIUS = 3
const LEVEL_SETUP_LABEL_FONT = chartFont(600, 11)
const LEVEL_SETUP_LABEL_PADDING = 6
const LEVEL_TF_BADGE_FONT = chartFont(600, 10)
const LEVEL_TF_BADGE_PADDING_X = 4
const LEVEL_TF_BADGE_HEIGHT = 14
const LEVEL_TF_BADGE_GAP = 4
const LEVEL_TF_BADGE_BG = 'rgba(15, 23, 42, 0.85)'
const LEVEL_TF_BADGE_ABOVE_GAP = 3
const LEVEL_PRICE_LABEL_FONT = chartFont(600, 10)
const LEVEL_PRICE_LABEL_GAP = 3
const IMPULSE_BOX_LONG_FILL = 'rgba(34, 197, 94, 0.22)'
const IMPULSE_BOX_LONG_STROKE = 'rgba(34, 197, 94, 0.74)'
const IMPULSE_BOX_SHORT_FILL = 'rgba(239, 68, 68, 0.22)'
const IMPULSE_BOX_SHORT_STROKE = 'rgba(239, 68, 68, 0.74)'
const IMPULSE_BOX_TEXT_COLOR = 'rgba(241, 245, 249, 0.94)'
const IMPULSE_BOX_TEXT_FONT = chartFont(600, 11)
const IMPULSE_BOX_HORIZONTAL_PADDING = 4
const IMPULSE_BOX_TEXT_HORIZONTAL_PADDING = 2
const IMPULSE_BOX_TEXT_LINE_HEIGHT = 12
const IMPULSE_BOX_MIN_HEIGHT = 8

class LevelAnnotationsRenderer implements IPrimitivePaneRenderer {
  private attached: SeriesAttachedParameter<Time> | null = null
  private levels: LevelLinePoint[] = []
  private candleTimes: number[] = []
  private candleBars: LevelTouchBar[] = []
  private barIntervalSec = 0
  private priceDecimals = 4
  private leftOverlayRects: CandlesChartOverlayRect[] = []
  private barsRevision = 0
  private tailRevision = 0
  private resolvedTimes = new WeakMap<LevelLinePoint, LevelResolvedTimes>()

  setAttached(attached: SeriesAttachedParameter<Time> | null): void {
    this.attached = attached
  }

  setLeftOverlayRects(rects: CandlesChartOverlayRect[]): void {
    this.leftOverlayRects = [...rects].sort((a, b) => a.right - b.right)
  }

  private resolvePriceLabelX(
    context: CanvasRenderingContext2D,
    drawStartX: number,
    text: string,
    labelY: number,
    labelsBelow: boolean,
  ): number {
    const defaultX = drawStartX + LEVEL_PRICE_LABEL_GAP
    if (this.leftOverlayRects.length === 0) {
      return defaultX
    }
    const metrics = context.measureText(text)
    const ascent = metrics.actualBoundingBoxAscent
    const descent = metrics.actualBoundingBoxDescent
    const height = Number.isFinite(ascent) && Number.isFinite(descent) ? ascent + descent : 0
    const labelTop = labelsBelow ? labelY : labelY - height
    const labelBottom = labelsBelow ? labelY + height : labelY

    let labelX = defaultX
    this.leftOverlayRects.forEach((rect) => {
      if (labelBottom < rect.top || labelTop > rect.bottom) {
        return
      }
      if (labelX > rect.right || labelX + metrics.width < rect.left) {
        return
      }
      labelX = rect.right + LEVEL_PRICE_LABEL_GAP
    })
    return labelX
  }

  setLevels(levels: LevelLinePoint[]): void {
    this.levels = levels
  }

  setCandleTimes(times: number[]): void {
    this.candleTimes = times
  }

  setCandleBars(bars: LevelTouchBar[], isTailUpdate: boolean): void {
    this.candleBars = bars
    if (isTailUpdate) {
      this.tailRevision += 1
    } else {
      this.barsRevision += 1
    }
  }

  setBarIntervalSec(seconds: number): void {
    if (seconds === this.barIntervalSec) {
      return
    }
    this.barIntervalSec = seconds
    this.barsRevision += 1
  }

  private resolvedTimesOf(level: LevelLinePoint): LevelResolvedTimes {
    const existing = this.resolvedTimes.get(level)
    if (existing && existing.barsRevision === this.barsRevision) {
      return existing
    }
    const next: LevelResolvedTimes = { barsRevision: this.barsRevision, breakout: null, touches: new Map() }
    this.resolvedTimes.set(level, next)
    return next
  }

  private isResolvedTimeValid(entry: LevelResolvedTime | null | undefined): entry is LevelResolvedTime {
    if (!entry) {
      return false
    }
    return entry.isFinal || entry.tailRevision === this.tailRevision
  }

  private isWindowFinal(endTime: number): boolean {
    const tail = this.candleBars[this.candleBars.length - 1]
    return tail !== undefined && endTime <= tail.time
  }

  setPriceDecimals(decimals: number): void {
    this.priceDecimals = decimals
  }

  private resolveTimeCoordinate(time: number): number | null {
    if (!this.attached) {
      return null
    }
    return resolveTimeCoordinate(this.attached.chart.timeScale(), this.candleTimes, time)
  }

  private resolveTouchTime(level: LevelLinePoint, touchTime: number): number | null {
    const spanSec = levelTimeframeSeconds(level.timeframe)
    if (spanSec <= 0 || (this.barIntervalSec > 0 && spanSec <= this.barIntervalSec)) {
      return touchTime
    }

    const resolved = this.resolvedTimesOf(level)
    const cached = resolved.touches.get(touchTime)
    if (this.isResolvedTimeValid(cached)) {
      return cached.value
    }

    const endTime = touchTime + spanSec
    const bars = this.candleBars
    let bestTime: number | null = null
    let bestDistance = Number.POSITIVE_INFINITY
    for (let index = findLevelBarIndexAtOrAfter(bars, touchTime); index < bars.length; index += 1) {
      const bar = bars[index]!
      if (bar.time >= endTime) {
        break
      }
      const extreme = level.side === 'support' ? bar.low : bar.high
      const distance = Math.abs(extreme - level.price)
      if (distance < bestDistance) {
        bestDistance = distance
        bestTime = bar.time
      }
    }
    resolved.touches.set(touchTime, {
      tailRevision: this.tailRevision,
      isFinal: this.isWindowFinal(endTime),
      value: bestTime,
    })
    return bestTime
  }

  private resolveBreakoutTime(level: LevelLinePoint, breakoutTime: number): number {
    const spanSec = levelTimeframeSeconds(level.timeframe)
    if (spanSec <= 0 || (this.barIntervalSec > 0 && spanSec <= this.barIntervalSec)) {
      return breakoutTime
    }

    const resolved = this.resolvedTimesOf(level)
    if (this.isResolvedTimeValid(resolved.breakout) && resolved.breakout.value !== null) {
      return resolved.breakout.value
    }

    const threshold = level.price * level.tolerancePct / 100
    const endTime = breakoutTime + spanSec
    const bars = this.candleBars
    let resolvedTime = breakoutTime
    for (let index = findLevelBarIndexAtOrAfter(bars, breakoutTime); index < bars.length; index += 1) {
      const bar = bars[index]!
      if (bar.time >= endTime) {
        break
      }
      const broken = level.side === 'support'
        ? bar.low < level.price - threshold
        : bar.high > level.price + threshold
      if (broken) {
        resolvedTime = bar.time
        break
      }
    }
    resolved.breakout = {
      tailRevision: this.tailRevision,
      isFinal: this.isWindowFinal(endTime),
      value: resolvedTime,
    }
    return resolvedTime
  }

  draw(target: CanvasRenderingTarget2D): void {
    const attached = this.attached
    if (!attached || this.levels.length === 0) {
      return
    }

    const rightEdge = this.candleTimes[this.candleTimes.length - 1] ?? null

    target.useMediaCoordinateSpace(({ context, mediaSize }: { context: CanvasRenderingContext2D; mediaSize: { width: number; height: number } }) => {
      context.save()

      if (rightEdge !== null) {
        const paneLeftX = 0
        const paneRightX = Math.max(0, mediaSize.width - 1)
        this.levels.forEach((level) => {
          const rawStartX = this.resolveTimeCoordinate(level.levelTime)
          const endTime = level.breakout && level.breakoutTime !== null
            ? this.resolveBreakoutTime(level, level.breakoutTime)
            : rightEdge
          const rawEndX = level.breakout ? this.resolveTimeCoordinate(endTime) : paneRightX
          const y = attached.series.priceToCoordinate(level.price)

          if (!isFiniteCoordinate(y)) {
            return
          }

          let drawStartX = isFiniteCoordinate(rawStartX) ? rawStartX : paneLeftX
          let drawEndX = isFiniteCoordinate(rawEndX) ? rawEndX : paneRightX
          if (!level.breakout) {
            drawEndX = paneRightX
          }
          if (drawEndX < paneLeftX || drawStartX > paneRightX) {
            return
          }
          drawStartX = Math.max(drawStartX, paneLeftX)
          drawEndX = Math.min(drawEndX, paneRightX)
          if (drawEndX < drawStartX) {
            return
          }

          const activeColor = hexToRgba(levelAppearance.levelColor, LEVEL_ACTIVE_ALPHA)
          const lineColor = level.setup ? LEVEL_SETUP_COLOR : level.breakout ? LEVEL_BROKEN_COLOR : activeColor
          const labelColor = level.setup || level.breakout ? lineColor : hexToRgba(levelAppearance.levelColor, LEVEL_LABEL_ALPHA)

          context.beginPath()
          context.strokeStyle = lineColor
          context.lineWidth = level.setup ? 2 : 1
          context.setLineDash(level.breakout ? LEVEL_DASH_PATTERN : [])
          context.moveTo(drawStartX, y)
          context.lineTo(drawEndX, y)
          context.stroke()

          context.setLineDash([])

          const labelsBelow = level.side === 'support'

          context.font = LEVEL_PRICE_LABEL_FONT
          context.textAlign = 'left'
          context.textBaseline = labelsBelow ? 'top' : 'bottom'
          context.fillStyle = labelColor
          const priceLabelText = level.price.toFixed(this.priceDecimals)
          const priceLabelY = labelsBelow ? y + LEVEL_PRICE_LABEL_GAP : y - LEVEL_PRICE_LABEL_GAP
          context.fillText(
            priceLabelText,
            this.resolvePriceLabelX(context, drawStartX, priceLabelText, priceLabelY, labelsBelow),
            priceLabelY,
          )

          let labelRightX = paneRightX - LEVEL_SETUP_LABEL_PADDING
          if (level.timeframe !== '') {
            context.font = LEVEL_TF_BADGE_FONT
            const textWidth = context.measureText(level.timeframe).width
            const badgeWidth = textWidth + LEVEL_TF_BADGE_PADDING_X * 2
            const badgeRight = level.breakout
              ? Math.min(drawEndX + LEVEL_TF_BADGE_GAP + badgeWidth, labelRightX)
              : labelRightX
            const badgeLeft = badgeRight - badgeWidth
            const badgeTop = labelsBelow
              ? y + LEVEL_TF_BADGE_ABOVE_GAP
              : y - LEVEL_TF_BADGE_HEIGHT - LEVEL_TF_BADGE_ABOVE_GAP

            context.fillStyle = LEVEL_TF_BADGE_BG
            context.fillRect(badgeLeft, badgeTop, badgeWidth, LEVEL_TF_BADGE_HEIGHT)
            context.strokeStyle = lineColor
            context.lineWidth = 1
            context.strokeRect(badgeLeft, badgeTop, badgeWidth, LEVEL_TF_BADGE_HEIGHT)

            context.fillStyle = labelColor
            context.textAlign = 'center'
            context.textBaseline = 'middle'
            context.fillText(level.timeframe, badgeLeft + badgeWidth / 2, badgeTop + LEVEL_TF_BADGE_HEIGHT / 2)

            labelRightX = badgeLeft - LEVEL_TF_BADGE_GAP
          }

          if (!level.setup) {
            return
          }

          context.fillStyle = lineColor
          level.touchTimes.forEach((rawTouchTime) => {
            const touchTime = this.resolveTouchTime(level, rawTouchTime)
            if (touchTime === null) {
              return
            }
            const touchX = this.resolveTimeCoordinate(touchTime)
            if (!isFiniteCoordinate(touchX) || touchX < paneLeftX || touchX > paneRightX) {
              return
            }
            context.beginPath()
            context.arc(touchX, y, LEVEL_SETUP_TOUCH_RADIUS, 0, Math.PI * 2)
            context.fill()
          })

          context.font = LEVEL_SETUP_LABEL_FONT
          context.textAlign = 'right'
          context.textBaseline = labelsBelow ? 'top' : 'bottom'
          context.fillText(`${level.touchCount} кас.`, labelRightX, labelsBelow ? y + 3 : y - 3)
        })
      }

      context.restore()
    })
  }
}

class LevelAnnotationsPaneView implements IPrimitivePaneView {
  private readonly rendererImpl: LevelAnnotationsRenderer

  constructor(rendererImpl: LevelAnnotationsRenderer) {
    this.rendererImpl = rendererImpl
  }

  zOrder(): 'top' {
    return 'top'
  }

  renderer(): IPrimitivePaneRenderer {
    return this.rendererImpl
  }
}

class LevelAnnotationsPrimitive implements ISeriesPrimitive<Time> {
  private attachedParam: SeriesAttachedParameter<Time> | null = null
  private readonly rendererImpl = new LevelAnnotationsRenderer()
  private readonly paneViewImpl = new LevelAnnotationsPaneView(this.rendererImpl)

  attached(param: SeriesAttachedParameter<Time>): void {
    this.attachedParam = param
    this.rendererImpl.setAttached(param)
  }

  detached(): void {
    this.attachedParam = null
    this.rendererImpl.setAttached(null)
  }

  paneViews(): readonly IPrimitivePaneView[] {
    return [this.paneViewImpl]
  }

  setLevels(items: CandlesChartLevelInput[]): void {
    const levels: LevelLinePoint[] = items.map((item) => ({
      timeframe: item.timeframe ?? '',
      tolerancePct: item.tolerancePct ?? 0,
      side: item.side ?? 'support',
      breakout: Boolean(item.breakout),
      price: item.price,
      levelTime: item.levelTime,
      breakoutTime: item.breakoutTime ?? null,
      touchCount: item.touchCount ?? 0,
      touchTimes: item.touchTimes ?? [],
      setup: Boolean(item.setup),
    }))
    this.rendererImpl.setLevels(levels)
    this.attachedParam?.requestUpdate()
  }

  setCandleTimes(items: number[]): void {
    this.rendererImpl.setCandleTimes(items)
    this.attachedParam?.requestUpdate()
  }

  setCandleBars(bars: LevelTouchBar[], isTailUpdate: boolean): void {
    this.rendererImpl.setCandleBars(bars, isTailUpdate)
    this.attachedParam?.requestUpdate()
  }

  setBarIntervalSec(seconds: number): void {
    this.rendererImpl.setBarIntervalSec(seconds)
  }

  setPriceDecimals(decimals: number): void {
    this.rendererImpl.setPriceDecimals(decimals)
    this.attachedParam?.requestUpdate()
  }

  setLeftOverlayRects(rects: CandlesChartOverlayRect[]): void {
    this.rendererImpl.setLeftOverlayRects(rects)
    this.attachedParam?.requestUpdate()
  }
}

const formatSignedPercent = (value: number): string => {
  if (!Number.isFinite(value)) {
    return '0.00%'
  }
  const sign = value > 0 ? '+' : ''
  return `${sign}${value.toFixed(2)}%`
}

const formatCompactNumber = (value: number): string => {
  const abs = Math.abs(value)
  if (abs >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(2)}B`
  }
  if (abs >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  }
  if (abs >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return value.toFixed(0)
}

const buildImpulsePercentText = (percent: number): string => formatSignedPercent(percent)

const buildImpulseNetVolumeText = (netVolume: number | null): string =>
  netVolume === null || !Number.isFinite(netVolume) ? '—' : `$${formatCompactNumber(netVolume)}`

const buildImpulseTimeText = (timestamp: number): string => {
  if (!Number.isFinite(timestamp) || timestamp <= 0) {
    return '—'
  }
  return new Date(Math.floor(timestamp) * 1000).toLocaleTimeString('ru-RU', {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
}

class ImpulseBoxesRenderer implements IPrimitivePaneRenderer {
  private attached: SeriesAttachedParameter<Time> | null = null
  private boxes: ImpulseBoxPoint[] = []
  private candleTimes: number[] = []

  setAttached(attached: SeriesAttachedParameter<Time> | null): void {
    this.attached = attached
  }

  setBoxes(items: ImpulseBoxPoint[], candleTimes: number[]): void {
    this.boxes = items
    this.candleTimes = candleTimes
  }

  private indexToCoordinate(timeScale: TimeScaleHandle, index: number, barSpacing: number): number | null {
    const times = this.candleTimes
    if (times.length === 0) return null
    const edgeIndex = Math.min(Math.max(index, 0), times.length - 1)
    const edgeTime = times[edgeIndex]
    if (edgeTime === undefined) return null
    const edgeX = timeToCoordinate(timeScale, edgeTime)
    if (edgeX === null) return null
    return edgeX + (index - edgeIndex) * barSpacing
  }

  draw(target: CanvasRenderingTarget2D): void {
    const attached = this.attached
    if (!attached || this.boxes.length === 0) {
      return
    }

    const timeScale = attached.chart.timeScale()
    const barSpacing = timeScale.options().barSpacing ?? 0
    const paneWidth = timeScale.width()
    const maxExpandBars = 6

    target.useMediaCoordinateSpace(({ context }: { context: CanvasRenderingContext2D }) => {
      context.save()
      context.textAlign = 'center'
      context.textBaseline = 'middle'
      context.font = IMPULSE_BOX_TEXT_FONT

      this.boxes.forEach((box) => {
        const leftXRaw = this.indexToCoordinate(timeScale, box.leftIndex, barSpacing)
        const rightXRaw = this.indexToCoordinate(timeScale, box.rightIndex, barSpacing)
        if (
          leftXRaw !== null
          && rightXRaw !== null
          && (Math.max(leftXRaw, rightXRaw) < -2 * barSpacing || Math.min(leftXRaw, rightXRaw) > paneWidth + 2 * barSpacing)
        ) {
          return
        }
        const topYRaw = attached.series.priceToCoordinate(box.topPrice)
        const bottomYRaw = attached.series.priceToCoordinate(box.bottomPrice)

        if (
          !isFiniteCoordinate(leftXRaw)
          || !isFiniteCoordinate(rightXRaw)
          || !isFiniteCoordinate(topYRaw)
          || !isFiniteCoordinate(bottomYRaw)
        ) {
          return
        }

        const naturalLeft = Math.min(leftXRaw, rightXRaw) - IMPULSE_BOX_HORIZONTAL_PADDING
        const naturalRight = Math.max(leftXRaw, rightXRaw) + IMPULSE_BOX_HORIZONTAL_PADDING
        const rawTop = Math.min(topYRaw, bottomYRaw)
        const rawBottom = Math.max(topYRaw, bottomYRaw)
        const naturalWidth = naturalRight - naturalLeft
        const rawHeight = rawBottom - rawTop

        if (naturalWidth <= 1) {
          return
        }

        const height = Math.max(rawHeight, IMPULSE_BOX_MIN_HEIGHT)
        const top = rawHeight >= IMPULSE_BOX_MIN_HEIGHT
          ? rawTop
          : (rawTop + rawBottom) / 2 - IMPULSE_BOX_MIN_HEIGHT / 2

        let left = naturalLeft
        let width = naturalWidth
        let linesToDraw: string[] = []

        const maxLinesByHeight = Math.min(3, Math.floor(height / IMPULSE_BOX_TEXT_LINE_HEIGHT))
        if (maxLinesByHeight > 0) {
          const allLines = [box.timeText, box.percentText, box.netVolumeText]
          const candidateLines = allLines.slice(-maxLinesByHeight)
          const maxTextWidth = candidateLines.reduce((maxW, line) => Math.max(maxW, context.measureText(line).width), 0)
          const requiredWidth = maxTextWidth + IMPULSE_BOX_TEXT_HORIZONTAL_PADDING * 2
          const maxAllowedWidth = naturalWidth + maxExpandBars * barSpacing
          if (requiredWidth <= maxAllowedWidth) {
            if (requiredWidth > naturalWidth) {
              if (box.direction === 'long') {
                left = naturalRight - requiredWidth
              } else {
                left = naturalLeft
              }
              width = requiredWidth
            }
            linesToDraw = candidateLines
          }
        }

        const fill = box.direction === 'long' ? IMPULSE_BOX_LONG_FILL : IMPULSE_BOX_SHORT_FILL
        const stroke = box.direction === 'long' ? IMPULSE_BOX_LONG_STROKE : IMPULSE_BOX_SHORT_STROKE

        context.beginPath()
        context.rect(left, top, width, height)
        context.fillStyle = fill
        context.fill()
        context.strokeStyle = stroke
        context.lineWidth = 1
        context.stroke()

        if (linesToDraw.length === 0) {
          return
        }

        context.fillStyle = IMPULSE_BOX_TEXT_COLOR
        const centerX = left + width / 2
        const centerY = top + height / 2
        const totalTextHeight = linesToDraw.length * IMPULSE_BOX_TEXT_LINE_HEIGHT
        const firstLineCenterY = centerY - totalTextHeight / 2 + IMPULSE_BOX_TEXT_LINE_HEIGHT / 2
        linesToDraw.forEach((line, i) => {
          context.fillText(line, centerX, firstLineCenterY + i * IMPULSE_BOX_TEXT_LINE_HEIGHT)
        })
      })

      context.restore()
    })
  }
}

class ImpulseBoxesPaneView implements IPrimitivePaneView {
  private readonly rendererImpl: ImpulseBoxesRenderer

  constructor(rendererImpl: ImpulseBoxesRenderer) {
    this.rendererImpl = rendererImpl
  }

  zOrder(): 'top' {
    return 'top'
  }

  renderer(): IPrimitivePaneRenderer {
    return this.rendererImpl
  }
}

class ImpulseBoxesPrimitive implements ISeriesPrimitive<Time> {
  private attachedParam: SeriesAttachedParameter<Time> | null = null
  private readonly rendererImpl = new ImpulseBoxesRenderer()
  private readonly paneViewImpl = new ImpulseBoxesPaneView(this.rendererImpl)
  private rawItems: CandlesChartImpulseBoxInput[] = []
  private candleTimes: number[] = []
  private impulseIntervalSeconds = 60

  attached(param: SeriesAttachedParameter<Time>): void {
    this.attachedParam = param
    this.rendererImpl.setAttached(param)
  }

  detached(): void {
    this.attachedParam = null
    this.rendererImpl.setAttached(null)
  }

  paneViews(): readonly IPrimitivePaneView[] {
    return [this.paneViewImpl]
  }

  private rebuildBoxes(): void {
    const boxes = this.rawItems
      .filter(
        (item) =>
          Number.isFinite(item.time)
          && Number.isFinite(item.basePrice)
          && Number.isFinite(item.impulsePrice)
          && item.basePrice > 0
          && item.impulsePrice > 0,
      )
      .map((item) => {
        const anchorTime =
          this.impulseIntervalSeconds > 0
            ? Math.floor(item.time / this.impulseIntervalSeconds) * this.impulseIntervalSeconds
            : item.time
        const anchorIndex = findCandleIndexAtOrBefore(this.candleTimes, anchorTime)
        if (anchorIndex === null) {
          return null
        }
        const leftIndex = item.direction === 'long' ? anchorIndex - 1 : anchorIndex + 1
        const rightIndex = item.direction === 'long' ? anchorIndex : anchorIndex + 2
        return {
          leftIndex: Math.min(leftIndex, rightIndex),
          rightIndex: Math.max(leftIndex, rightIndex),
          topPrice: Math.max(item.basePrice, item.impulsePrice),
          bottomPrice: Math.min(item.basePrice, item.impulsePrice),
          direction: item.direction,
          timeText: buildImpulseTimeText(item.time),
          netVolumeText: buildImpulseNetVolumeText(item.netVolume),
          percentText: buildImpulsePercentText(item.percent),
        } satisfies ImpulseBoxPoint
      })
      .filter((item): item is ImpulseBoxPoint => item !== null)
      .sort((left, right) => left.leftIndex - right.leftIndex)

    this.rendererImpl.setBoxes(boxes, this.candleTimes)
    this.attachedParam?.requestUpdate()
  }

  setBoxes(items: CandlesChartImpulseBoxInput[], intervalSeconds: number): void {
    this.impulseIntervalSeconds =
      Number.isFinite(intervalSeconds) && intervalSeconds > 0 ? Math.floor(intervalSeconds) : 60
    this.rawItems = items
    this.rebuildBoxes()
  }

  setCandleTimes(items: number[]): void {
    this.candleTimes = items
    this.rebuildBoxes()
  }
}

const getPriceDecimals = (tickSizeRaw: string | null): number => {
  if (!tickSizeRaw) {
    return 4
  }
  const tickSize = Number(tickSizeRaw)
  if (!Number.isFinite(tickSize) || tickSize <= 0) {
    return 4
  }
  if (tickSize >= 1) {
    return 0
  }
  const text = tickSizeRaw.includes('.') ? tickSizeRaw : tickSize.toString()
  if (!text.includes('.')) {
    return 4
  }
  const [, fraction = ''] = text.split('.')
  const trimmed = fraction.replace(/0+$/, '')
  return trimmed.length || 1
}

export const createCandlesChartController = ({
  root,
  variant = 'full',
  secondsVisible = false,
  showPaneControls = true,
}: CreateCandlesChartControllerParams) => {
  const handle = createCandlesChart({ root, variant, secondsVisible, showPaneControls })
  const markersPrimitive = createSeriesMarkers(handle.candleSeries)
  const levelAnnotationsPrimitive = new LevelAnnotationsPrimitive()
  const impulseBoxesPrimitive = new ImpulseBoxesPrimitive()
  const densityAnnotationsPrimitive = createDensityAnnotationsPrimitive()
  const candleCountdownPrimitive = createCandleCountdownPrimitive()
  const fundingMarkerPrimitive = createFundingMarkerPrimitive()
  const tradingSessionsPrimitive = createTradingSessionsPrimitive()
  const twapSliceMarkerPrimitive = createTwapSliceMarkerPrimitive()
  const algoSeriesMarkerPrimitive = createAlgoSeriesMarkerPrimitive()
  const drawingsPrimitive = new DrawingsPrimitive()
  let drawingPriceLines: IPriceLine[] = []
  let rulerPriceLines: IPriceLine[] = []
  let candleTimes: number[] = []
  let levelTouchBars: LevelTouchBar[] = []
  let candleQuoteVolumes = new Map<number, number>()
  let lastCandleBullish = true

  const { appearance } = useChartAppearance()

  const applyPriceLineColor = (): void => {
    handle.candleSeries.applyOptions({
      priceLineColor: lastCandleBullish ? appearance.priceLineUpColor : appearance.priceLineDownColor,
    })
  }

  const stopPriceLineWatch = watch(appearance, applyPriceLineColor)

  const computeBarIntervalSeconds = (): number => {
    if (candleTimes.length < 2) return 60
    return candleTimes[1]! - candleTimes[0]!
  }
  let lastCursorPoint: { x: number; y: number } | null = null
  let lastCursorCandle: { open: number; high: number; low: number; close: number } | null = null
  let magnetMode: 'off' | 'weak' = 'off'
  const WEAK_SNAP_THRESHOLD_PX = 70
  const hoveredVolumeHandlers = new Set<(volumeUsd: number | null) => void>()
  let lastHoveredVolumeUsd: number | null = null
  type LogicalRangeChangeHandler = Parameters<ReturnType<typeof handle.chartApi.timeScale>['subscribeVisibleLogicalRangeChange']>[0]

  const emitHoveredVolume = (param: MouseEventParams): void => {
    let next: number | null = null
    if (param.point && param.time !== undefined && param.time !== null) {
      const t = Number(param.time)
      const v = candleQuoteVolumes.get(t)
      if (typeof v === 'number' && Number.isFinite(v)) {
        next = v
      }
    }
    if (next !== lastHoveredVolumeUsd) {
      lastHoveredVolumeUsd = next
      hoveredVolumeHandlers.forEach((h) => h(next))
    }
  }

  handle.candleSeries.attachPrimitive(tradingSessionsPrimitive)
  handle.candleSeries.attachPrimitive(levelAnnotationsPrimitive)
  handle.candleSeries.attachPrimitive(impulseBoxesPrimitive)
  handle.candleSeries.attachPrimitive(densityAnnotationsPrimitive)
  handle.candleSeries.attachPrimitive(candleCountdownPrimitive)
  handle.candleSeries.attachPrimitive(fundingMarkerPrimitive)
  handle.candleSeries.attachPrimitive(twapSliceMarkerPrimitive)
  handle.candleSeries.attachPrimitive(algoSeriesMarkerPrimitive)
  handle.candleSeries.attachPrimitive(drawingsPrimitive)

  const candleAt = (x: number): { open: number; high: number; low: number; close: number } | null => {
    const raw = handle.chartApi.timeScale().coordinateToLogical(x)
    if (raw === null) return null
    const bar = handle.candleSeries.dataByIndex(Math.round(Number(raw)))
    return bar && 'open' in bar ? { open: bar.open, high: bar.high, low: bar.low, close: bar.close } : null
  }

  const snapPrice = (price: number, candle: { open: number; high: number; low: number; close: number } | null): number => {
    if (magnetMode === 'off' || !candle) return price

    const values = [candle.open, candle.high, candle.low, candle.close]
    const priceY = handle.candleSeries.priceToCoordinate(price)
    if (priceY === null) return price

    let bestPrice = price
    let bestDistPx = Infinity

    for (const v of values) {
      const vY = handle.candleSeries.priceToCoordinate(v)
      if (vY === null) continue
      const distPx = Math.abs(Number(priceY) - Number(vY))
      if (distPx < bestDistPx) {
        bestDistPx = distPx
        bestPrice = v
      }
    }

    if (bestDistPx <= WEAK_SNAP_THRESHOLD_PX) return bestPrice
    return price
  }

  const priceAndLogicalAt = (x: number, y: number): { price: number | null; logical: number | null; time: number | null } => {
    let price: number | null = Number(handle.candleSeries.coordinateToPrice(y)) || null
    if (price !== null) price = snapPrice(price, candleAt(x))
    const raw = handle.chartApi.timeScale().coordinateToLogical(x)
    const logical = raw !== null ? Number(raw) : null
    const time = logical !== null ? logicalToTime(logical, candleTimes, computeBarIntervalSeconds()) : null
    return { price, logical, time }
  }

  let isSnapping = false

  handle.chartApi.subscribeCrosshairMove((param) => {
    if (isSnapping) return

    const point = param.point
    lastCursorPoint = point ? { x: point.x, y: point.y } : null

    emitHoveredVolume(param)

    if (magnetMode === 'off') {
      lastCursorCandle = null
      drawingsPrimitive.setCursorPoint(lastCursorPoint)
      return
    }

    const candleData = param.seriesData.get(handle.candleSeries)
    if (candleData && 'open' in candleData) {
      const cd = candleData as CandlestickData<Time>
      lastCursorCandle = { open: cd.open, high: cd.high, low: cd.low, close: cd.close }
    } else {
      lastCursorCandle = null
    }

    if (point && lastCursorCandle && param.time) {
      const rawPrice = handle.candleSeries.coordinateToPrice(point.y)
      if (rawPrice !== null) {
        const snappedPrice = snapPrice(Number(rawPrice), lastCursorCandle)
        if (snappedPrice !== Number(rawPrice)) {
          const snappedY = handle.candleSeries.priceToCoordinate(snappedPrice)
          if (snappedY !== null) {
            drawingsPrimitive.setCursorPoint({ x: point.x, y: Number(snappedY) })
          }
          isSnapping = true
          handle.chartApi.setCrosshairPosition(snappedPrice as never, param.time, handle.candleSeries)
          isSnapping = false
          return
        }
      }
    }

    drawingsPrimitive.setCursorPoint(lastCursorPoint)
  })

  const toSeriesData = (items: CandlesChartCandleInput[]): CandlestickData<Time>[] =>
    items.map((item) => ({
      time: item.time as Time,
      open: item.open,
      high: item.high,
      low: item.low,
      close: item.close,
    }))

  const toLevelTouchBars = (items: CandlesChartCandleInput[]): LevelTouchBar[] =>
    items.map((item) => ({
      time: Number(item.time),
      high: item.high,
      low: item.low,
    }))

  const upsertLevelTouchBar = (item: CandlesChartCandleInput): boolean => {
    const time = Number(item.time)
    const bar: LevelTouchBar = { time, high: item.high, low: item.low }
    const last = levelTouchBars[levelTouchBars.length - 1]
    if (last && last.time === time) {
      levelTouchBars[levelTouchBars.length - 1] = bar
      return true
    }
    if (!last || time > last.time) {
      levelTouchBars.push(bar)
      return true
    }
    const index = levelTouchBars.findIndex((existing) => existing.time === time)
    if (index === -1) {
      return false
    }
    levelTouchBars[index] = bar
    return false
  }

  const toVolumeData = (items: CandlesChartCandleInput[]) =>
    items
      .filter((item) => typeof item.volume === 'number' && Number.isFinite(item.volume))
      .map((item) => ({
        time: item.time,
        value: item.volume as number,
        color: item.close >= item.open ? VOLUME_UP_COLOR : VOLUME_DOWN_COLOR,
      }))

  return {
    setCandles(items: CandlesChartCandleInput[]) {
      handle.candleSeries.setData(toSeriesData(items))
      handle.setVolumeData(toVolumeData(items))
      candleTimes = normalizeCandleTimes(items)
      tradingSessionsPrimitive.setCandles(items, computeBarIntervalSeconds())
      candleQuoteVolumes = new Map()
      for (const item of items) {
        if (typeof item.volume === 'number' && Number.isFinite(item.volume)) {
          candleQuoteVolumes.set(item.time, item.volume)
        }
      }
      levelTouchBars = toLevelTouchBars(items)
      levelAnnotationsPrimitive.setCandleTimes(candleTimes)
      impulseBoxesPrimitive.setCandleTimes(candleTimes)
      densityAnnotationsPrimitive.setCandleTimes(candleTimes)
      drawingsPrimitive.setCandleTimes(candleTimes)
      levelAnnotationsPrimitive.setCandleBars(levelTouchBars, false)
      levelAnnotationsPrimitive.setBarIntervalSec(computeBarIntervalSeconds())
      drawingsPrimitive.setBarIntervalSec(computeBarIntervalSeconds())
      drawingsPrimitive.setCandleQuoteVolumes(candleQuoteVolumes)
      handle.resetFutureBars(candleTimes[candleTimes.length - 1] ?? null, computeBarIntervalSeconds())
      const lastItem = items[items.length - 1]
      lastCandleBullish = lastItem ? lastItem.close >= lastItem.open : true
      applyPriceLineColor()
      candleCountdownPrimitive.setLastCandle(
        lastItem && Number.isFinite(lastItem.close) ? lastItem.close : null,
        lastCandleBullish,
      )
    },
    updateCandle(item: CandlesChartCandleInput) {
      handle.candleSeries.update({
        time: item.time as Time,
        open: item.open,
        high: item.high,
        low: item.low,
        close: item.close,
      })
      if (typeof item.volume === 'number' && Number.isFinite(item.volume)) {
        handle.updateVolume({
          time: item.time,
          value: item.volume,
          color: item.close >= item.open ? VOLUME_UP_COLOR : VOLUME_DOWN_COLOR,
        })
      }
      const previousTimesCount = candleTimes.length
      upsertCandleTime(candleTimes, item.time)
      tradingSessionsPrimitive.updateCandle(item, computeBarIntervalSeconds())
      if (typeof item.volume === 'number' && Number.isFinite(item.volume)) {
        candleQuoteVolumes.set(item.time, item.volume)
      }
      const isLevelBarTailUpdate = upsertLevelTouchBar(item)
      levelAnnotationsPrimitive.setCandleTimes(candleTimes)
      if (candleTimes.length !== previousTimesCount) {
        impulseBoxesPrimitive.setCandleTimes(candleTimes)
      }
      densityAnnotationsPrimitive.setCandleTimes(candleTimes)
      drawingsPrimitive.setCandleTimes(candleTimes)
      levelAnnotationsPrimitive.setCandleBars(levelTouchBars, isLevelBarTailUpdate)
      levelAnnotationsPrimitive.setBarIntervalSec(computeBarIntervalSeconds())
      drawingsPrimitive.setBarIntervalSec(computeBarIntervalSeconds())
      drawingsPrimitive.setCandleQuoteVolumes(candleQuoteVolumes)
      handle.advanceFutureBars(candleTimes[candleTimes.length - 1] ?? null, computeBarIntervalSeconds())
      const isBullish = item.close >= item.open
      if (isBullish !== lastCandleBullish) {
        lastCandleBullish = isBullish
        applyPriceLineColor()
      }
      candleCountdownPrimitive.setLastCandle(
        Number.isFinite(item.close) ? item.close : null,
        lastCandleBullish,
      )
    },
    setOnIndicatorRemove(handler: (indicator: PaneIndicator) => void) {
      handle.setOnIndicatorRemove(handler)
    },
    setVolumeVisible(visible: boolean) {
      handle.setVolumeVisible(visible)
    },
    setFundingMarker(input: FundingMarkerInput | null) {
      fundingMarkerPrimitive.setInput(input)
    },
    setTwapEntries(entries: TwapMarkerEntry[]) {
      twapSliceMarkerPrimitive.setEntries(entries)
    },
    setAlgoEntries(entries: AlgoSeriesEntry[]) {
      algoSeriesMarkerPrimitive.setEntries(entries)
    },
    setAlgoReference(reference: AlgoSeriesReference | null) {
      algoSeriesMarkerPrimitive.setReference(reference)
    },
    setTwapSliceReference(reference: TwapSliceMarkerReference | null) {
      twapSliceMarkerPrimitive.setReference(reference)
    },
    setMarkers(markers: SeriesMarker<Time>[]) {
      markersPrimitive.setMarkers(markers)
    },
    setLevels(items: CandlesChartLevelInput[]) {
      levelAnnotationsPrimitive.setLevels(items)
    },
    setImpulseBoxes(items: CandlesChartImpulseBoxInput[], intervalSeconds: number) {
      impulseBoxesPrimitive.setBoxes(items, intervalSeconds)
    },
    setTradingSessionsVisible(visible: boolean) {
      tradingSessionsPrimitive.setVisible(visible)
    },
    setCandleCountdownText(text: string | null) {
      candleCountdownPrimitive.setText(text)
    },
    setDensities(items: CandlesChartDensityInput[]) {
      densityAnnotationsPrimitive.setDensities(items)

    },
    setLeftOverlayRects(rects: CandlesChartOverlayRect[]) {
      levelAnnotationsPrimitive.setLeftOverlayRects(rects)
    },
    applyPriceFormatByTickSize(tickSizeRaw: string | null) {
      const decimals = getPriceDecimals(tickSizeRaw)
      levelAnnotationsPrimitive.setPriceDecimals(decimals)
      densityAnnotationsPrimitive.setPriceDecimals(decimals)
      drawingsPrimitive.setPriceDecimals(decimals)
      handle.candleSeries.applyOptions({
        priceFormat: {
          type: 'price',
          precision: decimals,
          minMove: Number((1 / 10 ** decimals).toFixed(decimals > 8 ? 8 : decimals)),
        },
      })
    },
    applyCandleOptions(options: Parameters<typeof handle.candleSeries.applyOptions>[0]) {
      handle.candleSeries.applyOptions(options)
    },
    fitContent() {
      handle.fitContent()
    },
    resetPriceScale() {
      handle.chartApi.priceScale('right').applyOptions({ autoScale: true })
    },
    getLoadedCandlesCount() {
      return candleTimes.length
    },
    subscribeVisibleLogicalRangeChange(handler: LogicalRangeChangeHandler) {
      const timeScale = handle.chartApi.timeScale()
      timeScale.subscribeVisibleLogicalRangeChange(handler)
      return () => {
        timeScale.unsubscribeVisibleLogicalRangeChange(handler)
      }
    },
    setDrawings(items: ChartDrawing[]) {
      drawingsPrimitive.setDrawings(items)

      drawingPriceLines.forEach((line) => {
        handle.candleSeries.removePriceLine(line)
      })
      drawingPriceLines = []

    },
    setPendingTrendLine(pending: PendingTrendLine | null) {
      drawingsPrimitive.setPendingTrendLine(pending)
    },
    subscribeClick(handler: (params: { logical: number | null; time: number | null; price: number | null }) => void) {
      const clickHandler = (param: MouseEventParams) => {
        let logical: number | null = null
        if (param.point) {
          const raw = handle.chartApi.timeScale().coordinateToLogical(param.point.x)
          logical = raw !== null ? Number(raw) : null
        }
        let price: number | null = param.point ? (Number(handle.candleSeries.coordinateToPrice(param.point.y)) || null) : null
        if (price !== null && param.point) price = snapPrice(price, candleAt(param.point.x))
        const time = logical !== null ? logicalToTime(logical, candleTimes, computeBarIntervalSeconds()) : null
        handler({ logical, time, price })
      }
      handle.chartApi.subscribeClick(clickHandler)
      return () => handle.chartApi.unsubscribeClick(clickHandler)
    },
    setMagnetMode(mode: 'off' | 'weak') {
      magnetMode = mode
    },
    hitTestDrawingAtCursor(): string | null {
      if (!lastCursorPoint) return null
      return drawingsPrimitive.hitTestDrawing(lastCursorPoint.x, lastCursorPoint.y)
    },
    hitTestDrawingAnchorAtCursor(): AnchorHit | null {
      if (!lastCursorPoint) return null
      return drawingsPrimitive.hitTestDrawingAnchor(lastCursorPoint.x, lastCursorPoint.y)
    },
    hitTestDrawingAt(x: number, y: number, threshold: number): string | null {
      return drawingsPrimitive.hitTestDrawing(x, y, threshold)
    },
    hitTestDrawingAnchorAt(x: number, y: number, radius: number): AnchorHit | null {
      return drawingsPrimitive.hitTestDrawingAnchor(x, y, radius)
    },
    setSelectedDrawingId(id: string | null) {
      drawingsPrimitive.setSelectedId(id)
    },
    getCursorPriceAndLogical(): { price: number | null; logical: number | null; time: number | null } {
      if (!lastCursorPoint) return { price: null, logical: null, time: null }
      return priceAndLogicalAt(lastCursorPoint.x, lastCursorPoint.y)
    },
    getPriceAndLogicalAt(x: number, y: number): { price: number | null; logical: number | null; time: number | null } {
      return priceAndLogicalAt(x, y)
    },
    setCursorPoint(x: number, y: number) {
      lastCursorPoint = { x, y }
      drawingsPrimitive.setCursorPoint(lastCursorPoint)
    },
    setRuler(ruler: import('@/shared/lib/charts/drawings').RulerState | null) {
      drawingsPrimitive.setRuler(ruler)

      rulerPriceLines.forEach((line) => {
        handle.candleSeries.removePriceLine(line)
      })
      rulerPriceLines = []

      if (ruler) {
        const isUp = ruler.endPrice >= ruler.startPrice
        const color = isUp ? 'rgba(34, 197, 94, 0.9)' : 'rgba(239, 68, 68, 0.9)'
        const startLine = handle.candleSeries.createPriceLine({
          price: ruler.startPrice as never,
          color,
          lineWidth: 1,
          lineVisible: false,
          axisLabelVisible: true,
          title: '',
        })
        const endLine = handle.candleSeries.createPriceLine({
          price: ruler.endPrice as never,
          color,
          lineWidth: 1,
          lineVisible: false,
          axisLabelVisible: true,
          title: '',
        })
        rulerPriceLines.push(startLine, endLine)
      }
    },
    priceToCoordinate(price: number): number | null {
      const y = handle.candleSeries.priceToCoordinate(price)
      return y !== null ? Number(y) : null
    },
    coordinateToPrice(y: number): number | null {
      const p = handle.candleSeries.coordinateToPrice(y)
      return p !== null ? Number(p) : null
    },
    getBarIntervalSeconds(): number {
      return computeBarIntervalSeconds()
    },
    setChartInteraction(enabled: boolean) {
      handle.chartApi.applyOptions({
        handleScroll: enabled,
        handleScale: enabled,
      })
    },
    subscribeHoveredCandleVolumeUsd(handler: (volumeUsd: number | null) => void) {
      hoveredVolumeHandlers.add(handler)
      return () => {
        hoveredVolumeHandlers.delete(handler)
      }
    },
    getPriceScaleWidth(): number {
      return handle.chartApi.priceScale('right').width()
    },
    destroy() {
      stopPriceLineWatch()
      drawingPriceLines.forEach((line) => {
        handle.candleSeries.removePriceLine(line)
      })
      drawingPriceLines = []
      rulerPriceLines.forEach((line) => {
        handle.candleSeries.removePriceLine(line)
      })
      rulerPriceLines = []
      markersPrimitive.detach()
      handle.candleSeries.detachPrimitive(levelAnnotationsPrimitive)
      handle.candleSeries.detachPrimitive(impulseBoxesPrimitive)
      handle.candleSeries.detachPrimitive(densityAnnotationsPrimitive)
      handle.candleSeries.detachPrimitive(tradingSessionsPrimitive)
      handle.candleSeries.detachPrimitive(candleCountdownPrimitive)
      handle.candleSeries.detachPrimitive(fundingMarkerPrimitive)
      handle.candleSeries.detachPrimitive(twapSliceMarkerPrimitive)
      handle.candleSeries.detachPrimitive(algoSeriesMarkerPrimitive)
      handle.candleSeries.detachPrimitive(drawingsPrimitive)
      handle.destroy()
    },
  }
}
