import type { CanvasRenderingTarget2D } from 'fancy-canvas'
import type {
  IChartApiBase,
  IPrimitivePaneRenderer,
  IPrimitivePaneView,
  ISeriesApi,
  ISeriesPrimitive,
  SeriesAttachedParameter,
  SeriesType,
  Time,
} from 'lightweight-charts'
import { useChartAppearance } from '@/shared/lib/charts/appearance'
import { themeOverlay } from '@/shared/lib/appTheme'

const BOX_ACCENT_RATIO = 0.42

const toRgb = (color: string): { r: number; g: number; b: number } | null => {
  const normalized = color.replace('#', '')
  if (normalized.length !== 6) return null
  const r = Number.parseInt(normalized.slice(0, 2), 16)
  const g = Number.parseInt(normalized.slice(2, 4), 16)
  const b = Number.parseInt(normalized.slice(4, 6), 16)
  if (!Number.isFinite(r) || !Number.isFinite(g) || !Number.isFinite(b)) return null
  return { r, g, b }
}

const mixWithBackground = (accent: string, background: string, ratio: number): string => {
  const a = toRgb(accent)
  const b = toRgb(background)
  if (!a || !b) return accent
  const mix = (left: number, right: number): number => Math.round(right + (left - right) * ratio)
  return `rgb(${mix(a.r, b.r)}, ${mix(a.g, b.g)}, ${mix(a.b, b.b)})`
}
const PADDING_X = 6
const PADDING_Y = 3
const ROW_GAP = 1

const { appearance } = useChartAppearance()

class CandleCountdownAxisRenderer implements IPrimitivePaneRenderer {
  private readonly owner: CandleCountdownPrimitive

  constructor(owner: CandleCountdownPrimitive) {
    this.owner = owner
  }

  draw(target: CanvasRenderingTarget2D): void {
    const lastPrice = this.owner.getLastPrice()
    const series = this.owner.getSeries()
    const chart = this.owner.getChart()
    if (lastPrice === null || !series || !chart) {
      return
    }
    const priceCoord = series.priceToCoordinate(lastPrice)
    if (priceCoord === null) {
      return
    }
    const priceText = series.priceFormatter().format(lastPrice)
    const countdownText = this.owner.getText()
    const bullish = this.owner.isBullish()

    const layout = chart.options().layout
    const baseFontSize = layout.fontSize
    const fontFamily = layout.fontFamily
    const font = `${baseFontSize}px ${fontFamily}`

    target.useMediaCoordinateSpace(({ context, mediaSize }) => {
      const hasCountdown = !!countdownText
      const rowHeight = baseFontSize + 2
      const contentHeight = hasCountdown
        ? rowHeight + ROW_GAP + rowHeight
        : rowHeight
      const boxHeight = contentHeight + PADDING_Y * 2
      const top = Math.round(Number(priceCoord) - boxHeight / 2)
      const left = 0
      const width = mediaSize.width
      const textLeftX = left + PADDING_X

      context.save()
      const accent = bullish ? appearance.priceLineUpColor : appearance.priceLineDownColor
      context.fillStyle = mixWithBackground(accent, appearance.backgroundColor, BOX_ACCENT_RATIO)
      context.fillRect(left, top, width, boxHeight)

      context.fillStyle = themeOverlay(0.88)
      context.font = font
      context.textAlign = 'left'
      context.textBaseline = 'middle'

      const priceCenterY = top + PADDING_Y + rowHeight / 2
      context.fillText(priceText, textLeftX, priceCenterY)

      if (hasCountdown) {
        const countdownCenterY = top + PADDING_Y + rowHeight + ROW_GAP + rowHeight / 2
        context.fillText(countdownText as string, textLeftX, countdownCenterY)
      }

      context.restore()
    })
  }
}

class CandleCountdownAxisPaneView implements IPrimitivePaneView {
  private readonly rendererImpl: CandleCountdownAxisRenderer

  constructor(owner: CandleCountdownPrimitive) {
    this.rendererImpl = new CandleCountdownAxisRenderer(owner)
  }

  zOrder(): 'top' {
    return 'top'
  }

  renderer(): IPrimitivePaneRenderer {
    return this.rendererImpl
  }
}

class CandleCountdownPrimitive implements ISeriesPrimitive<Time> {
  private attachedParam: SeriesAttachedParameter<Time> | null = null
  private text: string | null = null
  private lastPrice: number | null = null
  private bullish = true
  private readonly axisPaneView: CandleCountdownAxisPaneView
  private readonly axisPaneViews: readonly IPrimitivePaneView[]

  constructor() {
    this.axisPaneView = new CandleCountdownAxisPaneView(this)
    this.axisPaneViews = [this.axisPaneView]
  }

  attached(param: SeriesAttachedParameter<Time>): void {
    this.attachedParam = param
  }

  detached(): void {
    this.attachedParam = null
  }

  priceAxisPaneViews(): readonly IPrimitivePaneView[] {
    return this.axisPaneViews
  }

  setText(text: string | null): void {
    this.text = text
    this.attachedParam?.requestUpdate()
  }

  setLastCandle(price: number | null, bullish: boolean): void {
    this.lastPrice = price
    this.bullish = bullish
    this.attachedParam?.requestUpdate()
  }

  getText(): string | null {
    return this.text
  }

  getLastPrice(): number | null {
    return this.lastPrice
  }

  isBullish(): boolean {
    return this.bullish
  }

  getSeries(): ISeriesApi<SeriesType> | null {
    if (!this.attachedParam) {
      return null
    }
    return this.attachedParam.series as ISeriesApi<SeriesType>
  }

  getChart(): IChartApiBase<Time> | null {
    return this.attachedParam?.chart ?? null
  }
}

export const createCandleCountdownPrimitive = (): ISeriesPrimitive<Time> & {
  setText: (text: string | null) => void
  setLastCandle: (price: number | null, bullish: boolean) => void
} => new CandleCountdownPrimitive()
