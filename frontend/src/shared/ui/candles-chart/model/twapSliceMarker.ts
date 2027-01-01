import type {
  IPrimitivePaneRenderer,
  IPrimitivePaneView,
  ISeriesApi,
  ISeriesPrimitive,
  SeriesAttachedParameter,
  Time,
} from 'lightweight-charts'
import type { CanvasRenderingTarget2D } from 'fancy-canvas'
import { isFiniteCoordinate } from '@/shared/ui/candles-chart/model/time'

const TWAP_BUY_FILL = '#10b981'
const TWAP_SELL_FILL = '#ef4444'
const TWAP_BUY_LINE = 'rgba(16, 185, 129, 0.45)'
const TWAP_SELL_LINE = 'rgba(239, 68, 68, 0.45)'
const TWAP_MARKER_RADIUS = 3
const TWAP_MARKER_BORDER_WIDTH = 1.25
const TWAP_BOUNDARY_LINE_WIDTH = 1
const TWAP_BOUNDARY_DASH: [number, number] = [4, 3]

export interface TwapSliceMarkerPoint {
  timeMs: number
  price: number
}

export interface TwapMarkerEntry {
  twapId: number
  side: 'buy' | 'sell'
  startedAtMs: number
  endAtMs: number
  slices: TwapSliceMarkerPoint[]
}

export interface TwapSliceMarkerReference {
  lastCandleTimeMs: number
  barIntervalSeconds: number
}

class TwapSliceMarkerRenderer implements IPrimitivePaneRenderer {
  private attached: SeriesAttachedParameter<Time> | null = null
  private entries: TwapMarkerEntry[] = []
  private reference: TwapSliceMarkerReference | null = null

  setAttached(attached: SeriesAttachedParameter<Time> | null): void {
    this.attached = attached
  }

  setEntries(entries: TwapMarkerEntry[]): void {
    this.entries = entries
  }

  setReference(reference: TwapSliceMarkerReference | null): void {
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
    const xForTime = (timeMs: number): number => xRefRaw + barSpacing * ((timeMs - reference.lastCandleTimeMs) / barIntervalMs)

    target.useMediaCoordinateSpace(({ context, mediaSize }: { context: CanvasRenderingContext2D; mediaSize: { width: number; height: number } }) => {
      context.save()

      for (const entry of this.entries) {
        const lineColor = entry.side === 'buy' ? TWAP_BUY_LINE : TWAP_SELL_LINE
        const fillColor = entry.side === 'buy' ? TWAP_BUY_FILL : TWAP_SELL_FILL

        const xStart = xForTime(entry.startedAtMs)
        if (xStart >= -1 && xStart <= mediaSize.width + 1) {
          context.beginPath()
          context.setLineDash(TWAP_BOUNDARY_DASH)
          context.strokeStyle = lineColor
          context.lineWidth = TWAP_BOUNDARY_LINE_WIDTH
          context.moveTo(xStart, 0)
          context.lineTo(xStart, mediaSize.height)
          context.stroke()
        }

        const xEnd = xForTime(entry.endAtMs)
        if (xEnd >= -1 && xEnd <= mediaSize.width + 1) {
          context.beginPath()
          context.setLineDash(TWAP_BOUNDARY_DASH)
          context.strokeStyle = lineColor
          context.lineWidth = TWAP_BOUNDARY_LINE_WIDTH
          context.moveTo(xEnd, 0)
          context.lineTo(xEnd, mediaSize.height)
          context.stroke()
        }

        context.setLineDash([])

        for (const p of entry.slices) {
          const x = xForTime(p.timeMs)
          if (x < -10 || x > mediaSize.width + 10) continue
          const y = series.priceToCoordinate(p.price)
          if (!isFiniteCoordinate(y) || y < -10 || y > mediaSize.height + 10) continue

          context.beginPath()
          context.arc(x, y, TWAP_MARKER_RADIUS, 0, Math.PI * 2)
          context.fillStyle = fillColor
          context.fill()
          context.lineWidth = TWAP_MARKER_BORDER_WIDTH
          context.strokeStyle = '#0b0b0b'
          context.stroke()
        }
      }

      context.restore()
    })
  }
}

class TwapSliceMarkerPaneView implements IPrimitivePaneView {
  private readonly rendererImpl: TwapSliceMarkerRenderer

  constructor(rendererImpl: TwapSliceMarkerRenderer) {
    this.rendererImpl = rendererImpl
  }

  zOrder(): 'top' {
    return 'top'
  }

  renderer(): IPrimitivePaneRenderer {
    return this.rendererImpl
  }
}

class TwapSliceMarkerPrimitive implements ISeriesPrimitive<Time> {
  private attachedParam: SeriesAttachedParameter<Time> | null = null
  private readonly rendererImpl = new TwapSliceMarkerRenderer()
  private readonly paneViewImpl = new TwapSliceMarkerPaneView(this.rendererImpl)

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

  setEntries(entries: TwapMarkerEntry[]): void {
    this.rendererImpl.setEntries(entries)
    this.attachedParam?.requestUpdate()
  }

  setReference(reference: TwapSliceMarkerReference | null): void {
    this.rendererImpl.setReference(reference)
    this.attachedParam?.requestUpdate()
  }
}

export const createTwapSliceMarkerPrimitive = (): ISeriesPrimitive<Time> & {
  setEntries: (entries: TwapMarkerEntry[]) => void
  setReference: (reference: TwapSliceMarkerReference | null) => void
} => new TwapSliceMarkerPrimitive()
