import type { CanvasRenderingTarget2D } from 'fancy-canvas'
import type {
  IPanePrimitive,
  IPanePrimitivePaneView,
  IPrimitivePaneRenderer,
  PaneAttachedParameter,
  Time,
} from 'lightweight-charts'
import { chartFont } from '@/shared/lib/charts/fonts'
import { useChartAppearance } from '@/shared/lib/charts/appearance'
import { themeOverlay } from '@/shared/lib/appTheme'

const CLOSE_HIT_SIZE = 16
const CLOSE_ICON_SIZE = 7
const CLOSE_LINE_WIDTH = 1.2
const LEGEND_FONT_SIZE = 10
const LEGEND_FONT_WEIGHT = 500
const LEGEND_OFFSET_X = 8
const LEGEND_OFFSET_Y = 6
const LEGEND_GAP = 6
const HOVER_BG_ALPHA = 0.1
const HOVER_BG_RADIUS = 3

function drawHoverBg(context: CanvasRenderingContext2D, left: number, top: number, size: number): void {
  context.fillStyle = themeOverlay(HOVER_BG_ALPHA)
  context.beginPath()
  context.roundRect(left, top, size, size, HOVER_BG_RADIUS)
  context.fill()
}

const { appearance } = useChartAppearance()

class PaneLegendRenderer implements IPrimitivePaneRenderer {
  private readonly owner: PaneLegendPrimitive

  constructor(owner: PaneLegendPrimitive) {
    this.owner = owner
  }

  draw(target: CanvasRenderingTarget2D): void {
    const title = this.owner.getTitle()
    if (title === '') {
      return
    }
    const valueText = this.owner.getValueText()
    const bullish = this.owner.isBullish()

    target.useMediaCoordinateSpace(({ context }: { context: CanvasRenderingContext2D }) => {
      context.save()
      context.font = chartFont(LEGEND_FONT_WEIGHT, LEGEND_FONT_SIZE)
      context.textAlign = 'left'
      context.textBaseline = 'top'
      context.fillStyle = themeOverlay(0.72)
      context.fillText(title, LEGEND_OFFSET_X, LEGEND_OFFSET_Y)

      let cursorX = LEGEND_OFFSET_X + context.measureText(title).width + LEGEND_GAP
      if (valueText !== '') {
        context.fillStyle = bullish ? appearance.upColor : appearance.downColor
        context.fillText(valueText, cursorX, LEGEND_OFFSET_Y)
        cursorX += context.measureText(valueText).width + LEGEND_GAP
      }

      const hitTop = LEGEND_OFFSET_Y - (CLOSE_HIT_SIZE - LEGEND_FONT_SIZE) / 2

      const hitLeft = cursorX
      this.owner.setCloseBounds({ left: hitLeft, top: hitTop, size: CLOSE_HIT_SIZE })
      if (this.owner.isCloseHovered()) drawHoverBg(context, hitLeft, hitTop, CLOSE_HIT_SIZE)

      const centerX = hitLeft + CLOSE_HIT_SIZE / 2
      const centerY = hitTop + CLOSE_HIT_SIZE / 2
      const half = CLOSE_ICON_SIZE / 2
      context.strokeStyle = themeOverlay(this.owner.isCloseHovered() ? 0.9 : 0.45)
      context.lineWidth = CLOSE_LINE_WIDTH
      context.beginPath()
      context.moveTo(centerX - half, centerY - half)
      context.lineTo(centerX + half, centerY + half)
      context.moveTo(centerX + half, centerY - half)
      context.lineTo(centerX - half, centerY + half)
      context.stroke()
      context.restore()
    })
  }
}

class PaneLegendView implements IPanePrimitivePaneView {
  private readonly rendererImpl: PaneLegendRenderer

  constructor(owner: PaneLegendPrimitive) {
    this.rendererImpl = new PaneLegendRenderer(owner)
  }

  renderer(): IPrimitivePaneRenderer {
    return this.rendererImpl
  }
}

class PaneLegendPrimitive implements IPanePrimitive<Time> {
  private readonly paneViewImpl: PaneLegendView
  private attachedParam: PaneAttachedParameter<Time> | null = null
  private title = ''
  private valueText = ''
  private bullish = true
  private closeBounds: { left: number; top: number; size: number } | null = null
  private closeHovered = false

  constructor() {
    this.paneViewImpl = new PaneLegendView(this)
  }

  attached(param: PaneAttachedParameter<Time>): void {
    this.attachedParam = param
  }

  detached(): void {
    this.attachedParam = null
  }

  paneViews(): readonly IPanePrimitivePaneView[] {
    return [this.paneViewImpl]
  }

  getTitle(): string {
    return this.title
  }

  getValueText(): string {
    return this.valueText
  }

  isBullish(): boolean {
    return this.bullish
  }

  setTitle(title: string): void {
    this.title = title
    this.attachedParam?.requestUpdate()
  }

  setValue(valueText: string, bullish: boolean): void {
    this.valueText = valueText
    this.bullish = bullish
    this.attachedParam?.requestUpdate()
  }

  setCloseBounds(bounds: { left: number; top: number; size: number }): void {
    this.closeBounds = bounds
  }

  isCloseHovered(): boolean {
    return this.closeHovered
  }

  hitTestClose(x: number, y: number): boolean {
    const bounds = this.closeBounds
    if (!bounds) {
      return false
    }
    return x >= bounds.left
      && x <= bounds.left + bounds.size
      && y >= bounds.top
      && y <= bounds.top + bounds.size
  }

  setCloseHovered(hovered: boolean): void {
    if (this.closeHovered === hovered) {
      return
    }
    this.closeHovered = hovered
    this.attachedParam?.requestUpdate()
  }

}

export const createPaneLegendPrimitive = (): PaneLegendPrimitive => new PaneLegendPrimitive()
