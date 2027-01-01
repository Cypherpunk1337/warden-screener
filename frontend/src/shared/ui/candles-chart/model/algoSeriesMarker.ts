import type {
  IPrimitivePaneRenderer,
  IPrimitivePaneView,
  ISeriesApi,
  ISeriesPrimitive,
  SeriesAttachedParameter,
  Time,
} from 'lightweight-charts'
import type { CandlestickData } from 'lightweight-charts'
import type { CanvasRenderingTarget2D } from 'fancy-canvas'
import { isFiniteCoordinate } from '@/shared/ui/candles-chart/model/time'

const ALGO_BUY_COLOR = '#10b981'
const ALGO_SELL_COLOR = '#ef4444'
const ALGO_BUY_BAND = 'rgba(16, 185, 129, 0.07)'
const ALGO_SELL_BAND = 'rgba(239, 68, 68, 0.07)'
const ALGO_BUY_LINE = 'rgba(16, 185, 129, 0.55)'
const ALGO_SELL_LINE = 'rgba(239, 68, 68, 0.55)'
const ALGO_POINT_RADIUS = 3.5
const ALGO_POINT_BORDER = 1.25
const ALGO_LINE_WIDTH = 1.25
const ALGO_BADGE_FONT = '10px -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif'
const ALGO_BADGE_PADDING_X = 5
const ALGO_BADGE_PADDING_Y = 4
const ALGO_BADGE_LINE_HEIGHT = 11
const ALGO_BADGE_RADIUS = 3
const ALGO_BADGE_GAP = 8
const ALGO_SELL_BADGE_GAP = 20
const ALGO_BAND_PADDING = 6

export interface AlgoSeriesPoint {
  timeMs: number
  price: number
}

export interface AlgoSeriesEntry {
  id: string
  side: 'buy' | 'sell'
  labelLines: string[]
  points: AlgoSeriesPoint[]
}

export interface AlgoSeriesReference {
  lastCandleTimeMs: number
  barIntervalSeconds: number
}

const roundedRect = (
  context: CanvasRenderingContext2D,
  x: number,
  y: number,
  width: number,
  height: number,
  radius: number,
): void => {
  context.beginPath()
  context.moveTo(x + radius, y)
  context.lineTo(x + width - radius, y)
  context.quadraticCurveTo(x + width, y, x + width, y + radius)
  context.lineTo(x + width, y + height - radius)
  context.quadraticCurveTo(x + width, y + height, x + width - radius, y + height)
  context.lineTo(x + radius, y + height)
  context.quadraticCurveTo(x, y + height, x, y + height - radius)
  context.lineTo(x, y + radius)
  context.quadraticCurveTo(x, y, x + radius, y)
  context.closePath()
}

class AlgoSeriesMarkerRenderer implements IPrimitivePaneRenderer {
  private attached: SeriesAttachedParameter<Time> | null = null
  private entries: AlgoSeriesEntry[] = []
  private reference: AlgoSeriesReference | null = null

  setAttached(attached: SeriesAttachedParameter<Time> | null): void {
    this.attached = attached
  }

  setEntries(entries: AlgoSeriesEntry[]): void {
    this.entries = entries
  }

  setReference(reference: AlgoSeriesReference | null): void {
    this.reference = reference
  }

  draw(target: CanvasRenderingTarget2D): void {
    const attached = this.attached
    const reference = this.reference
    if (!attached || this.entries.length === 0 || !reference || reference.barIntervalSeconds <= 0) return

    const timeScale = attached.chart.timeScale()
    const series = attached.series as ISeriesApi<'Candlestick'>

    const lastTimeSec = Math.floor(reference.lastCandleTimeMs / 1000)
    const xRefRaw = timeScale.timeToCoordinate(lastTimeSec as Time)
    if (!isFiniteCoordinate(xRefRaw)) return

    const barSpacing = timeScale.options().barSpacing
    if (typeof barSpacing !== 'number' || barSpacing <= 0) return

    const barIntervalMs = reference.barIntervalSeconds * 1000
    const xForTime = (timeMs: number): number =>
      xRefRaw + barSpacing * ((timeMs - reference.lastCandleTimeMs) / barIntervalMs)

    const candles = series.data() as CandlestickData<Time>[]

    const rangeExtremes = (fromMs: number, toMs: number): { high: number; low: number } | null => {
      const fromSec = Math.floor(fromMs / 1000)
      const toSec = Math.floor(toMs / 1000)
      let high = Number.NEGATIVE_INFINITY
      let low = Number.POSITIVE_INFINITY
      for (const candle of candles) {
        const time = Number(candle.time)
        if (!Number.isFinite(time) || time < fromSec) continue
        if (time > toSec) break
        if (candle.high > high) high = candle.high
        if (candle.low < low) low = candle.low
      }
      if (!Number.isFinite(high) || !Number.isFinite(low)) return null
      return { high, low }
    }

    target.useMediaCoordinateSpace(({ context, mediaSize }: { context: CanvasRenderingContext2D; mediaSize: { width: number; height: number } }) => {
      context.save()

      const badges: {
        x: number
        y: number
        width: number
        height: number
        lines: string[]
        color: string
        anchorX: number
        anchorY: number
        isBuy: boolean
      }[] = []

      for (const entry of this.entries) {
        if (entry.points.length === 0) continue

        const isBuy = entry.side === 'buy'
        const color = isBuy ? ALGO_BUY_COLOR : ALGO_SELL_COLOR
        const lineColor = isBuy ? ALGO_BUY_LINE : ALGO_SELL_LINE
        const bandColor = isBuy ? ALGO_BUY_BAND : ALGO_SELL_BAND

        const first = entry.points[0]
        const last = entry.points[entry.points.length - 1]
        const xFirst = xForTime(first.timeMs)
        const xLast = xForTime(last.timeMs)
        if (xLast < -40 || xFirst > mediaSize.width + 40) continue

        const extremes = rangeExtremes(first.timeMs, last.timeMs)
        let bandTop: number | null = null
        let bandBottom: number | null = null
        if (extremes !== null) {
          const yHigh = series.priceToCoordinate(extremes.high)
          const yLow = series.priceToCoordinate(extremes.low)
          if (isFiniteCoordinate(yHigh) && isFiniteCoordinate(yLow)) {
            bandTop = yHigh - ALGO_BAND_PADDING
            bandBottom = yLow + ALGO_BAND_PADDING
            context.fillStyle = bandColor
            context.fillRect(xFirst, bandTop, Math.max(xLast - xFirst, 1), bandBottom - bandTop)
          }
        }

        const coords: { x: number; y: number }[] = []
        for (const point of entry.points) {
          const x = xForTime(point.timeMs)
          const y = series.priceToCoordinate(point.price)
          if (!isFiniteCoordinate(y)) continue
          coords.push({ x, y })
        }
        if (coords.length === 0) continue

        if (coords.length > 1) {
          context.beginPath()
          context.strokeStyle = lineColor
          context.lineWidth = ALGO_LINE_WIDTH
          context.moveTo(coords[0].x, coords[0].y)
          for (let i = 1; i < coords.length; i += 1) {
            context.lineTo(coords[i].x, coords[i].y)
          }
          context.stroke()
        }

        for (const coord of coords) {
          if (coord.x < -10 || coord.x > mediaSize.width + 10) continue
          if (coord.y < -10 || coord.y > mediaSize.height + 10) continue
          context.beginPath()
          context.arc(coord.x, coord.y, ALGO_POINT_RADIUS, 0, Math.PI * 2)
          context.fillStyle = color
          context.fill()
          context.lineWidth = ALGO_POINT_BORDER
          context.strokeStyle = '#0b0b0b'
          context.stroke()
        }

        const lines = entry.labelLines.filter((line) => line !== '')
        if (lines.length === 0) continue

        const anchor = coords[coords.length - 1]
        context.font = ALGO_BADGE_FONT
        context.textBaseline = 'middle'
        let textWidth = 0
        for (const line of lines) {
          const width = context.measureText(line).width
          if (width > textWidth) textWidth = width
        }
        const badgeWidth = textWidth + ALGO_BADGE_PADDING_X * 2
        const badgeHeight = lines.length * ALGO_BADGE_LINE_HEIGHT + ALGO_BADGE_PADDING_Y * 2
        let badgeX = anchor.x - badgeWidth / 2
        badgeX = Math.max(2, Math.min(mediaSize.width - badgeWidth - 2, badgeX))

        let badgeY: number
        if (isBuy) {
          const lowest = bandBottom ?? coords.reduce((acc, coord) => Math.max(acc, coord.y), coords[0].y)
          badgeY = lowest + ALGO_BADGE_GAP
        } else {
          const highest = bandTop ?? coords.reduce((acc, coord) => Math.min(acc, coord.y), coords[0].y)
          badgeY = highest - ALGO_SELL_BADGE_GAP - badgeHeight
        }
        badgeY = Math.max(2, Math.min(mediaSize.height - badgeHeight - 2, badgeY))

        badges.push({
          x: badgeX,
          y: badgeY,
          width: badgeWidth,
          height: badgeHeight,
          lines,
          color,
          anchorX: anchor.x,
          anchorY: isBuy ? (bandBottom ?? anchor.y) : (bandTop ?? anchor.y),
          isBuy,
        })
      }

      const placed: { x: number; y: number; width: number; height: number }[] = []
      const overlaps = (a: { x: number; y: number; width: number; height: number }, b: { x: number; y: number; width: number; height: number }): boolean =>
        a.x < b.x + b.width + 2
        && a.x + a.width + 2 > b.x
        && a.y < b.y + b.height + 2
        && a.y + a.height + 2 > b.y

      for (const badge of badges.sort((left, right) => left.x - right.x)) {
        let guard = 0
        while (placed.some((item) => overlaps(badge, item)) && guard < 12) {
          badge.y += badge.isBuy ? badge.height + 3 : -(badge.height + 3)
          guard += 1
        }
        badge.y = Math.max(2, Math.min(mediaSize.height - badge.height - 2, badge.y))
        placed.push({ x: badge.x, y: badge.y, width: badge.width, height: badge.height })

        const leaderFrom = badge.isBuy ? badge.y : badge.y + badge.height
        if (Math.abs(leaderFrom - badge.anchorY) > 2) {
          context.beginPath()
          context.strokeStyle = badge.color
          context.lineWidth = 1
          context.globalAlpha = 0.45
          context.moveTo(badge.x + badge.width / 2, leaderFrom)
          context.lineTo(badge.anchorX, badge.anchorY)
          context.stroke()
          context.globalAlpha = 1
        }

        roundedRect(context, badge.x, badge.y, badge.width, badge.height, ALGO_BADGE_RADIUS)
        context.fillStyle = badge.color
        context.fill()

        context.fillStyle = '#0b0b0b'
        context.font = ALGO_BADGE_FONT
        context.textAlign = 'center'
        context.textBaseline = 'middle'
        const centerX = badge.x + badge.width / 2
        for (let i = 0; i < badge.lines.length; i += 1) {
          const lineY = badge.y + ALGO_BADGE_PADDING_Y + ALGO_BADGE_LINE_HEIGHT * i + ALGO_BADGE_LINE_HEIGHT / 2
          context.fillText(badge.lines[i], centerX, lineY)
        }
      }

      context.restore()
    })
  }
}

class AlgoSeriesMarkerPaneView implements IPrimitivePaneView {
  private readonly rendererImpl: AlgoSeriesMarkerRenderer

  constructor(rendererImpl: AlgoSeriesMarkerRenderer) {
    this.rendererImpl = rendererImpl
  }

  zOrder(): 'top' {
    return 'top'
  }

  renderer(): IPrimitivePaneRenderer {
    return this.rendererImpl
  }
}

class AlgoSeriesMarkerPrimitive implements ISeriesPrimitive<Time> {
  private attachedParam: SeriesAttachedParameter<Time> | null = null
  private readonly rendererImpl = new AlgoSeriesMarkerRenderer()
  private readonly paneViewImpl = new AlgoSeriesMarkerPaneView(this.rendererImpl)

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

  setEntries(entries: AlgoSeriesEntry[]): void {
    this.rendererImpl.setEntries(entries)
    this.attachedParam?.requestUpdate()
  }

  setReference(reference: AlgoSeriesReference | null): void {
    this.rendererImpl.setReference(reference)
    this.attachedParam?.requestUpdate()
  }
}

export const createAlgoSeriesMarkerPrimitive = (): ISeriesPrimitive<Time> & {
  setEntries: (entries: AlgoSeriesEntry[]) => void
  setReference: (reference: AlgoSeriesReference | null) => void
} => new AlgoSeriesMarkerPrimitive()
