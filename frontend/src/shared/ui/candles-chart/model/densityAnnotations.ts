import type {
  MouseEventParams,
  IPrimitivePaneRenderer,
  IPrimitivePaneView,
  ISeriesPrimitive,
  SeriesAttachedParameter,
  Time,
} from 'lightweight-charts'
import type { CanvasRenderingTarget2D } from 'fancy-canvas'
import {
  formatDensityNotional,
  getDensityExchangeLogo,
  getDensityMarketTypeLabel,
} from '@/shared/density'
import { isFiniteCoordinate, resolveTimeCoordinate } from '@/shared/ui/candles-chart/model/time'
import { chartFont } from '@/shared/lib/charts/fonts'
import type { DensitySizeClass } from '@/shared/api/types'

export interface CandlesChartDensityInput {
  densityKey: string
  exchange: string
  marketType: string
  baseAsset: string
  side: 'bid' | 'ask'
  price: number
  firstSeenAt: number | null
  notionalUsd: number | null
  baseSize: number
  sizeClass: DensitySizeClass | null
  color: string | null
  distancePercent: number
  priceFrom: number | null
  priceTo: number | null
  ratio: number | null
  ratioBasis: 'level' | 'base'
  sizeLabel: string
  levels: Array<{ price: number; volumeUsd: number }>
}

interface DensityLinePoint {
  key: string
  price: number
  startTime: number | null
  side: 'bid' | 'ask'
  stroke: string
  fill: string
  bandFrom: number | null
  bandTo: number | null
  tooltipLines: string[]
  exchangeLogoSrc: string
  marketTypeLabel: string
  notionalText: string
}

const DENSITY_BID_COLOR = 'rgba(34, 197, 94, 0.88)'
const DENSITY_BID_FILL = 'rgba(34, 197, 94, 0.18)'
const DENSITY_ASK_COLOR = 'rgba(239, 68, 68, 0.9)'
const DENSITY_ASK_FILL = 'rgba(239, 68, 68, 0.18)'
const DENSITY_BADGE_TEXT_COLOR = 'rgba(241, 245, 249, 0.96)'
const DENSITY_BADGE_FONT = chartFont(600, 13)
const DENSITY_BADGE_MARKET_FONT = chartFont(700, 13)
const DENSITY_BADGE_HEIGHT = 18
const DENSITY_BADGE_ABOVE_GAP = 3
const DENSITY_PRICE_LABEL_FONT = chartFont(600, 11)
const DENSITY_PRICE_LABEL_GAP = 3
const DENSITY_BADGE_ROW_GAP = 4
const DENSITY_BADGE_PADDING_X = 6
const DENSITY_BADGE_ICON_SIZE = 12
const DENSITY_BADGE_GAP = 6
const DENSITY_BADGE_CONTENT_GAP = 5
const DENSITY_BADGE_RIGHT_MARGIN = 6
const DENSITY_BADGE_LIFETIME_FONT = chartFont(500, 13)
const DENSITY_BADGE_LIFETIME_COLOR = 'rgba(241, 245, 249, 0.5)'
const densityLogoCache = new Map<string, HTMLImageElement>()

const formatDensityLifetime = (seconds: number): string => {
  if (seconds < 0) return '0s'
  if (seconds < 60) return `${Math.floor(seconds)}s`
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m`
  if (seconds < 86400) {
    const h = Math.floor(seconds / 3600)
    const m = Math.floor((seconds % 3600) / 60)
    return m > 0 ? `${h}h${m}m` : `${h}h`
  }
  const d = Math.floor(seconds / 86400)
  const h = Math.floor((seconds % 86400) / 3600)
  return h > 0 ? `${d}d${h}h` : `${d}d`
}

export const getDensitySideColor = (side: 'bid' | 'ask'): string => (side === 'bid' ? DENSITY_BID_COLOR : DENSITY_ASK_COLOR)

const getDensitySideFill = (side: 'bid' | 'ask'): string => (side === 'bid' ? DENSITY_BID_FILL : DENSITY_ASK_FILL)

const DENSITY_CLASS_STROKE_ALPHA = 0.9
const DENSITY_CLASS_FILL_ALPHA = 0.22

const DENSITY_TOOLTIP_FONT = chartFont(500, 11)
const DENSITY_TOOLTIP_TITLE_FONT = chartFont(700, 11)
const DENSITY_TOOLTIP_LINE_HEIGHT = 15
const DENSITY_TOOLTIP_PADDING = 8
const DENSITY_TOOLTIP_OFFSET = 14
const DENSITY_TOOLTIP_BG = 'rgba(15, 17, 21, 0.95)'
const DENSITY_TOOLTIP_MAX_LEVELS = 8
const DENSITY_HIT_LINE_TOLERANCE = 4

interface DensityHitArea {
  item: DensityLinePoint & { lifetimeText: string }
  left: number
  right: number
  top: number
  bottom: number
}

const hexToRgba = (hex: string, alpha: number): string | null => {
  const match = /^#([0-9a-fA-F]{2})([0-9a-fA-F]{2})([0-9a-fA-F]{2})$/.exec(hex)
  if (!match) return null
  return `rgba(${parseInt(match[1]!, 16)}, ${parseInt(match[2]!, 16)}, ${parseInt(match[3]!, 16)}, ${alpha})`
}

const ensureDensityLogoImage = (src: string, onload: () => void): HTMLImageElement | null => {
  if (!src || typeof Image === 'undefined') {
    return null
  }
  let image = densityLogoCache.get(src)
  if (!image) {
    image = new Image()
    image.addEventListener('load', onload, { once: true })
    image.src = src
    densityLogoCache.set(src, image)
    return image
  }
  if (!image.complete) {
    image.addEventListener('load', onload, { once: true })
  }
  return image
}

const getDensityLogoImage = (src: string): HTMLImageElement | null => densityLogoCache.get(src) ?? null

class DensityAnnotationsRenderer implements IPrimitivePaneRenderer {
  private attached: SeriesAttachedParameter<Time> | null = null
  private densities: DensityLinePoint[] = []
  private candleTimes: number[] = []
  private priceDecimals = 4
  private hoverPoint: { x: number; y: number } | null = null

  setHover(point: { x: number; y: number } | null): boolean {
    const changed = (point === null) !== (this.hoverPoint === null)
      || (point !== null && this.hoverPoint !== null && (point.x !== this.hoverPoint.x || point.y !== this.hoverPoint.y))
    this.hoverPoint = point
    return changed
  }

  hasDensities(): boolean {
    return this.densities.length > 0
  }

  setAttached(attached: SeriesAttachedParameter<Time> | null): void {
    this.attached = attached
  }

  setDensities(densities: DensityLinePoint[]): void {
    this.densities = densities
  }

  setCandleTimes(times: number[]): void {
    this.candleTimes = times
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

  draw(target: CanvasRenderingTarget2D): void {
    const attached = this.attached
    if (!attached || this.densities.length === 0) {
      return
    }

    target.useMediaCoordinateSpace(({ context, mediaSize }: { context: CanvasRenderingContext2D; mediaSize: { width: number; height: number } }) => {
      context.save()
      context.textBaseline = 'middle'
      context.font = DENSITY_BADGE_FONT

      const paneLeftX = 0
      const paneRightX = Math.max(0, mediaSize.width - 1)
      const badgeHalfHeight = DENSITY_BADGE_HEIGHT / 2
      const nowSec = Math.floor(Date.now() / 1000)
      const drawable = this.densities
        .map((item) => {
          const y = attached.series.priceToCoordinate(item.price)
          if (!isFiniteCoordinate(y) || y < DENSITY_BADGE_HEIGHT + DENSITY_BADGE_ABOVE_GAP + 2 || y > mediaSize.height - badgeHalfHeight - 2) {
            return null
          }
          const volumeWidth = context.measureText(item.notionalText).width
          context.font = DENSITY_BADGE_MARKET_FONT
          const marketWidth = context.measureText(item.marketTypeLabel).width
          context.font = DENSITY_BADGE_LIFETIME_FONT
          const lifetimeText = item.startTime !== null ? formatDensityLifetime(nowSec - item.startTime) : ''
          const lifetimeWidth = lifetimeText ? context.measureText(lifetimeText).width : 0
          context.font = DENSITY_BADGE_FONT
          const hasLogo = Boolean(item.exchangeLogoSrc)
          const badgeWidth =
            DENSITY_BADGE_PADDING_X * 2
            + (hasLogo ? DENSITY_BADGE_ICON_SIZE + DENSITY_BADGE_CONTENT_GAP : 0)
            + marketWidth
            + DENSITY_BADGE_CONTENT_GAP
            + volumeWidth
            + (lifetimeWidth > 0 ? DENSITY_BADGE_CONTENT_GAP + lifetimeWidth : 0)
          return {
            ...item,
            lifetimeText,
            y,
            badgeWidth,
          }
        })
        .filter((item) => item !== null)
        .sort((left, right) => {
          if (left.y !== right.y) {
            return left.y - right.y
          }
          if (left.price !== right.price) {
            return left.price - right.price
          }
          return left.key.localeCompare(right.key)
        })

      const rowOffsets = new Map<number, number>()
      const hitAreas: DensityHitArea[] = []

      drawable.forEach((item) => {
        const rowKey = Math.round(item.y)
        const rowOffset = rowOffsets.get(rowKey) ?? 0
        rowOffsets.set(rowKey, rowOffset + item.badgeWidth + DENSITY_BADGE_ROW_GAP)

        const badgeRight = paneRightX - DENSITY_BADGE_RIGHT_MARGIN - rowOffset
        const badgeLeft = Math.max(paneLeftX + 4, badgeRight - item.badgeWidth)
        const connectorX = Math.max(paneLeftX + 2, badgeLeft - DENSITY_BADGE_GAP)
        const startXRaw = item.startTime === null ? null : this.resolveTimeCoordinate(item.startTime)
        let startX = isFiniteCoordinate(startXRaw) ? startXRaw : paneLeftX
        startX = Math.min(connectorX, Math.max(paneLeftX, startX))

        const badgeCenterY = item.y - badgeHalfHeight - DENSITY_BADGE_ABOVE_GAP

        const stroke = item.stroke
        const fill = item.fill

        if (item.bandFrom !== null && item.bandTo !== null) {
          const yFrom = attached.series.priceToCoordinate(item.bandFrom)
          const yTo = attached.series.priceToCoordinate(item.bandTo)
          if (isFiniteCoordinate(yFrom) && isFiniteCoordinate(yTo)) {
            const top = Math.min(yFrom, yTo)
            const height = Math.max(1, Math.abs(yTo - yFrom))
            context.fillStyle = fill
            context.fillRect(startX, top, connectorX - startX, height)
          }
        }

        context.beginPath()
        context.strokeStyle = stroke
        context.lineWidth = 1
        context.moveTo(startX, item.y)
        context.lineTo(connectorX, item.y)
        context.stroke()

        if (rowOffset === 0) {
          context.font = DENSITY_PRICE_LABEL_FONT
          context.textAlign = 'left'
          context.textBaseline = 'bottom'
          context.fillStyle = DENSITY_BADGE_TEXT_COLOR
          context.fillText(item.price.toFixed(this.priceDecimals), startX + DENSITY_PRICE_LABEL_GAP, item.y - DENSITY_PRICE_LABEL_GAP)
          context.font = DENSITY_BADGE_FONT
          context.textBaseline = 'middle'
        }

        const badgeTop = badgeCenterY - badgeHalfHeight

        hitAreas.push({ item, left: badgeLeft, right: badgeLeft + item.badgeWidth, top: badgeTop, bottom: badgeTop + DENSITY_BADGE_HEIGHT })
        hitAreas.push({ item, left: startX, right: connectorX, top: item.y - DENSITY_HIT_LINE_TOLERANCE, bottom: item.y + DENSITY_HIT_LINE_TOLERANCE })
        if (item.bandFrom !== null && item.bandTo !== null) {
          const hitFrom = attached.series.priceToCoordinate(item.bandFrom)
          const hitTo = attached.series.priceToCoordinate(item.bandTo)
          if (isFiniteCoordinate(hitFrom) && isFiniteCoordinate(hitTo)) {
            hitAreas.push({ item, left: startX, right: connectorX, top: Math.min(hitFrom, hitTo), bottom: Math.max(hitFrom, hitTo) })
          }
        }

        context.beginPath()
        context.fillStyle = fill
        context.strokeStyle = stroke
        context.lineWidth = 1
        context.rect(badgeLeft, badgeTop, item.badgeWidth, DENSITY_BADGE_HEIGHT)
        context.fill()
        context.stroke()

        let cursorX = badgeLeft + DENSITY_BADGE_PADDING_X
        const logoImage = getDensityLogoImage(item.exchangeLogoSrc)
        if (logoImage?.complete && logoImage.naturalWidth > 0 && logoImage.naturalHeight > 0) {
          context.drawImage(
            logoImage,
            cursorX,
            badgeCenterY - DENSITY_BADGE_ICON_SIZE / 2,
            DENSITY_BADGE_ICON_SIZE,
            DENSITY_BADGE_ICON_SIZE,
          )
          cursorX += DENSITY_BADGE_ICON_SIZE + DENSITY_BADGE_CONTENT_GAP
        }

        context.fillStyle = DENSITY_BADGE_TEXT_COLOR
        context.font = DENSITY_BADGE_MARKET_FONT
        context.textAlign = 'left'
        context.fillText(item.marketTypeLabel, cursorX, badgeCenterY)
        cursorX += context.measureText(item.marketTypeLabel).width + DENSITY_BADGE_CONTENT_GAP

        context.font = DENSITY_BADGE_FONT
        context.fillText(item.notionalText, cursorX, badgeCenterY)

        if (item.lifetimeText) {
          cursorX += context.measureText(item.notionalText).width + DENSITY_BADGE_CONTENT_GAP
          context.font = DENSITY_BADGE_LIFETIME_FONT
          context.fillStyle = DENSITY_BADGE_LIFETIME_COLOR
          context.fillText(item.lifetimeText, cursorX, badgeCenterY)
        }
      })

      const hover = this.hoverPoint
      if (hover) {
        let hovered: DensityHitArea | null = null
        for (const area of hitAreas) {
          if (hover.x >= area.left && hover.x <= area.right && hover.y >= area.top && hover.y <= area.bottom) hovered = area
        }
        if (hovered) this.drawTooltip(context, hovered.item, hover, mediaSize)
      }

      context.restore()
    })
  }

  private drawTooltip(
    context: CanvasRenderingContext2D,
    item: DensityLinePoint & { lifetimeText: string },
    point: { x: number; y: number },
    mediaSize: { width: number; height: number },
  ): void {
    const lines = item.lifetimeText ? [...item.tooltipLines.slice(0, 1), `Стоит ${item.lifetimeText}`, ...item.tooltipLines.slice(1)] : item.tooltipLines
    if (lines.length === 0) return
    context.textAlign = 'left'
    context.textBaseline = 'middle'
    let width = 0
    lines.forEach((line, index) => {
      context.font = index === 0 ? DENSITY_TOOLTIP_TITLE_FONT : DENSITY_TOOLTIP_FONT
      width = Math.max(width, context.measureText(line).width)
    })
    const boxWidth = width + DENSITY_TOOLTIP_PADDING * 2
    const boxHeight = lines.length * DENSITY_TOOLTIP_LINE_HEIGHT + DENSITY_TOOLTIP_PADDING * 2 - 4
    let left = point.x + DENSITY_TOOLTIP_OFFSET
    if (left + boxWidth > mediaSize.width - 4) left = Math.max(4, point.x - DENSITY_TOOLTIP_OFFSET - boxWidth)
    let top = point.y + DENSITY_TOOLTIP_OFFSET
    if (top + boxHeight > mediaSize.height - 4) top = Math.max(4, point.y - DENSITY_TOOLTIP_OFFSET - boxHeight)

    context.beginPath()
    context.fillStyle = DENSITY_TOOLTIP_BG
    context.strokeStyle = item.stroke
    context.lineWidth = 1
    context.rect(left, top, boxWidth, boxHeight)
    context.fill()
    context.stroke()

    lines.forEach((line, index) => {
      context.font = index === 0 ? DENSITY_TOOLTIP_TITLE_FONT : DENSITY_TOOLTIP_FONT
      context.fillStyle = index === 0 ? DENSITY_BADGE_TEXT_COLOR : DENSITY_BADGE_LIFETIME_COLOR
      context.fillText(line, left + DENSITY_TOOLTIP_PADDING, top + DENSITY_TOOLTIP_PADDING + index * DENSITY_TOOLTIP_LINE_HEIGHT + DENSITY_TOOLTIP_LINE_HEIGHT / 2 - 2)
    })
  }
}

const buildTooltipLines = (item: CandlesChartDensityInput, marketTypeLabel: string): string[] => {
  const kindLabel = item.priceFrom !== null ? 'завал' : 'плотность'
  const title = [item.sizeLabel, kindLabel].filter(Boolean).join(' ')
  const lines = [`${title.charAt(0).toUpperCase()}${title.slice(1)} · ${item.exchange} ${marketTypeLabel}`]
  const ratioValue = item.ratio !== null && Number.isFinite(item.ratio) ? (item.ratio < 10 ? item.ratio.toFixed(1) : String(Math.round(item.ratio))) : null
  const ratioText = ratioValue === null ? '' : ` · ×${ratioValue} ${item.ratioBasis === 'base' ? 'к базовой плотности' : 'к средней заявке'}`
  lines.push(`${formatDensityNotional(item.notionalUsd)}${ratioText}`)
  const distanceText = `${item.distancePercent >= 0 ? '+' : ''}${item.distancePercent.toFixed(2)}% от цены`
  if (item.priceFrom !== null && item.priceTo !== null) {
    lines.push(`${item.priceFrom}–${item.priceTo} · ${item.levels.length} ур. · ${distanceText}`)
    const sorted = [...item.levels].sort((a, b) => (item.side === 'bid' ? b.price - a.price : a.price - b.price))
    for (const level of sorted.slice(0, DENSITY_TOOLTIP_MAX_LEVELS)) {
      lines.push(`${level.price}  ${formatDensityNotional(level.volumeUsd)}`)
    }
    if (sorted.length > DENSITY_TOOLTIP_MAX_LEVELS) lines.push(`… ещё ${sorted.length - DENSITY_TOOLTIP_MAX_LEVELS} ур.`)
  } else {
    lines.push(`Цена ${item.price} · ${distanceText}`)
  }
  return lines
}

class DensityAnnotationsPaneView implements IPrimitivePaneView {
  private readonly rendererImpl: DensityAnnotationsRenderer

  constructor(rendererImpl: DensityAnnotationsRenderer) {
    this.rendererImpl = rendererImpl
  }

  zOrder(): 'top' {
    return 'top'
  }

  renderer(): IPrimitivePaneRenderer {
    return this.rendererImpl
  }
}

class DensityAnnotationsPrimitive implements ISeriesPrimitive<Time> {
  private attachedParam: SeriesAttachedParameter<Time> | null = null
  private readonly rendererImpl = new DensityAnnotationsRenderer()
  private readonly paneViewImpl = new DensityAnnotationsPaneView(this.rendererImpl)

  private readonly onCrosshairMove = (event: MouseEventParams<Time>): void => {
    const point = event.point ? { x: event.point.x, y: event.point.y } : null
    const changed = this.rendererImpl.setHover(point)
    if (changed && this.rendererImpl.hasDensities()) this.attachedParam?.requestUpdate()
  }

  attached(param: SeriesAttachedParameter<Time>): void {
    this.attachedParam = param
    this.rendererImpl.setAttached(param)
    param.chart.subscribeCrosshairMove(this.onCrosshairMove)
  }

  detached(): void {
    this.attachedParam?.chart.unsubscribeCrosshairMove(this.onCrosshairMove)
    this.attachedParam = null
    this.rendererImpl.setAttached(null)
  }

  paneViews(): readonly IPrimitivePaneView[] {
    return [this.paneViewImpl]
  }

  setDensities(items: CandlesChartDensityInput[]): void {
    const densities = items
      .filter(
        (item) =>
          Number.isFinite(item.price)
          && item.price > 0
          && (item.firstSeenAt === null || Number.isFinite(item.firstSeenAt)),
      )
      .map((item) => {
        const exchangeLogoSrc = getDensityExchangeLogo(item.exchange)
        if (exchangeLogoSrc) {
          ensureDensityLogoImage(exchangeLogoSrc, () => {
            this.attachedParam?.requestUpdate()
          })
        }
        const startTime =
          item.firstSeenAt !== null && Number.isFinite(item.firstSeenAt)
            ? Math.max(0, Math.floor(item.firstSeenAt))
            : null
        const classStroke = item.color ? hexToRgba(item.color, DENSITY_CLASS_STROKE_ALPHA) : null
        const classFill = item.color ? hexToRgba(item.color, DENSITY_CLASS_FILL_ALPHA) : null
        return {
          key: item.densityKey,
          price: item.price,
          startTime,
          side: item.side,
          stroke: classStroke ?? getDensitySideColor(item.side),
          fill: classFill ?? getDensitySideFill(item.side),
          bandFrom: item.priceFrom,
          bandTo: item.priceTo,
          tooltipLines: buildTooltipLines(item, getDensityMarketTypeLabel(item.marketType)),
          exchangeLogoSrc,
          marketTypeLabel: getDensityMarketTypeLabel(item.marketType),
          notionalText: item.priceFrom !== null
            ? `Завал ${formatDensityNotional(item.notionalUsd)}`
            : formatDensityNotional(item.notionalUsd),
        } satisfies DensityLinePoint
      })
      .sort((left, right) => {
        if (left.price !== right.price) {
          return left.price - right.price
        }
        return left.key.localeCompare(right.key)
      })
    this.rendererImpl.setDensities(densities)
    this.attachedParam?.requestUpdate()
  }

  setPriceDecimals(decimals: number): void {
    this.rendererImpl.setPriceDecimals(decimals)
    this.attachedParam?.requestUpdate()
  }

  setCandleTimes(items: number[]): void {
    this.rendererImpl.setCandleTimes(items)
    this.attachedParam?.requestUpdate()
  }
}

export const createDensityAnnotationsPrimitive = (): ISeriesPrimitive<Time> & {
  setDensities: (items: CandlesChartDensityInput[]) => void
  setCandleTimes: (items: number[]) => void
  setPriceDecimals: (decimals: number) => void
} => new DensityAnnotationsPrimitive()
