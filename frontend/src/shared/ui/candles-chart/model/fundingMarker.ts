import type {
  IPrimitivePaneRenderer,
  IPrimitivePaneView,
  ISeriesPrimitive,
  SeriesAttachedParameter,
  Time,
} from 'lightweight-charts'
import type { CanvasRenderingTarget2D } from 'fancy-canvas'
import { isFiniteCoordinate } from '@/shared/ui/candles-chart/model/time'

const FUNDING_MARKER_COLOR = '#f59e0b'
const FUNDING_MARKER_LINE_WIDTH = 1

export interface FundingMarkerInput {
  fundingTimeMs: number
  lastCandleTimeMs: number
  barIntervalSeconds: number
}

class FundingMarkerRenderer implements IPrimitivePaneRenderer {
  private attached: SeriesAttachedParameter<Time> | null = null
  private input: FundingMarkerInput | null = null

  setAttached(attached: SeriesAttachedParameter<Time> | null): void {
    this.attached = attached
  }

  setInput(input: FundingMarkerInput | null): void {
    this.input = input
  }

  draw(target: CanvasRenderingTarget2D): void {
    const attached = this.attached
    const input = this.input
    if (!attached || !input || input.barIntervalSeconds <= 0) {
      return
    }
    if (input.fundingTimeMs <= input.lastCandleTimeMs) {
      return
    }

    const timeScale = attached.chart.timeScale()
    const lastTimeSec = Math.floor(input.lastCandleTimeMs / 1000)
    const xLastRaw = timeScale.timeToCoordinate(lastTimeSec as Time)
    if (!isFiniteCoordinate(xLastRaw)) {
      return
    }

    const barSpacing = timeScale.options().barSpacing
    if (typeof barSpacing !== 'number' || barSpacing <= 0) {
      return
    }

    const barsAhead = (input.fundingTimeMs - input.lastCandleTimeMs) / (input.barIntervalSeconds * 1000)
    const x = xLastRaw + barSpacing * barsAhead

    target.useMediaCoordinateSpace(({ context, mediaSize }: { context: CanvasRenderingContext2D; mediaSize: { width: number; height: number } }) => {
      if (x < 0 || x > mediaSize.width) {
        return
      }
      const bottomY = mediaSize.height
      context.save()
      context.beginPath()
      context.strokeStyle = FUNDING_MARKER_COLOR
      context.lineWidth = FUNDING_MARKER_LINE_WIDTH
      context.moveTo(x, 0)
      context.lineTo(x, bottomY)
      context.stroke()
      context.restore()
    })
  }
}

class FundingMarkerPaneView implements IPrimitivePaneView {
  private readonly rendererImpl: FundingMarkerRenderer

  constructor(rendererImpl: FundingMarkerRenderer) {
    this.rendererImpl = rendererImpl
  }

  zOrder(): 'top' {
    return 'top'
  }

  renderer(): IPrimitivePaneRenderer {
    return this.rendererImpl
  }
}

class FundingMarkerPrimitive implements ISeriesPrimitive<Time> {
  private attachedParam: SeriesAttachedParameter<Time> | null = null
  private readonly rendererImpl = new FundingMarkerRenderer()
  private readonly paneViewImpl = new FundingMarkerPaneView(this.rendererImpl)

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

  setInput(input: FundingMarkerInput | null): void {
    this.rendererImpl.setInput(input)
    this.attachedParam?.requestUpdate()
  }

}

export const createFundingMarkerPrimitive = (): ISeriesPrimitive<Time> & {
  setInput: (input: FundingMarkerInput | null) => void
} => new FundingMarkerPrimitive()
