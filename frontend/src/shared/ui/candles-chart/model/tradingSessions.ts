import type {
  IPrimitivePaneRenderer,
  IPrimitivePaneView,
  ISeriesPrimitive,
  SeriesAttachedParameter,
  Time,
} from 'lightweight-charts'
import type { CanvasRenderingTarget2D } from 'fancy-canvas'
import { chartFont } from '@/shared/lib/charts/fonts'
import { isFiniteCoordinate } from '@/shared/ui/candles-chart/model/time'

export interface TradingSessionDefinition {
  key: string
  label: string
  timeZone: string
  startHour: number
  endHour: number
  rgb: string
}

export interface TradingSessionWindow {
  startSec: number
  endSec: number
}

export interface TradingSessionCandle {
  time: number
  high: number
  low: number
}

interface SessionBox {
  session: TradingSessionDefinition
  startSec: number
  endSec: number
  firstTime: number
  lastTime: number
  high: number
  low: number
}

export const TRADING_SESSIONS: readonly TradingSessionDefinition[] = [
  { key: 'asia', label: 'Азия', timeZone: 'Asia/Tokyo', startHour: 9, endHour: 18, rgb: '96, 165, 250' },
  { key: 'europe', label: 'Европа', timeZone: 'Europe/London', startHour: 8, endHour: 17, rgb: '245, 158, 11' },
  { key: 'america', label: 'Америка', timeZone: 'America/New_York', startHour: 8, endHour: 17, rgb: '167, 139, 250' },
]

const SECONDS_IN_DAY = 86_400
const MAX_BAR_INTERVAL_SEC = 3_600
const SATURDAY = 6
const SUNDAY = 0
const FILL_ALPHA = 0.06
const BORDER_ALPHA = 0.32
const LABEL_ALPHA = 0.85
const LABEL_FONT = chartFont(600, 11)
const LABEL_HEIGHT = 14
const LABEL_GAP = 3
const LABEL_INSET = 4
const LABEL_MIN_BOX_WIDTH = 44
const PIXEL_ALIGN = 0.5

const formatters = new Map<string, Intl.DateTimeFormat>()
const windowCache = new Map<string, TradingSessionWindow | null>()

const zoneFormatter = (timeZone: string): Intl.DateTimeFormat => {
  let formatter = formatters.get(timeZone)
  if (!formatter) {
    formatter = new Intl.DateTimeFormat('en-US', {
      timeZone,
      hourCycle: 'h23',
      year: 'numeric',
      month: 'numeric',
      day: 'numeric',
      hour: 'numeric',
      minute: 'numeric',
      second: 'numeric',
    })
    formatters.set(timeZone, formatter)
  }
  return formatter
}

const zoneOffsetMs = (timeZone: string, utcMs: number): number => {
  const fields: Record<string, number> = {}
  for (const part of zoneFormatter(timeZone).formatToParts(new Date(utcMs))) {
    if (part.type !== 'literal') fields[part.type] = Number(part.value)
  }
  const wallClock = Date.UTC(fields.year ?? 0, (fields.month ?? 1) - 1, fields.day ?? 1, fields.hour ?? 0, fields.minute ?? 0, fields.second ?? 0)
  return wallClock - Math.floor(utcMs / 1000) * 1000
}

const zonedHourToUtcSec = (timeZone: string, date: Date, hour: number): number => {
  const wallClock = Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate(), hour)
  const firstGuess = wallClock - zoneOffsetMs(timeZone, wallClock)
  return (wallClock - zoneOffsetMs(timeZone, firstGuess)) / 1000
}

export const tradingSessionWindow = (session: TradingSessionDefinition, dayIndex: number): TradingSessionWindow | null => {
  const key = `${session.key}:${dayIndex}`
  const cached = windowCache.get(key)
  if (cached !== undefined) return cached
  const date = new Date(dayIndex * SECONDS_IN_DAY * 1000)
  const weekday = date.getUTCDay()
  const window = weekday === SATURDAY || weekday === SUNDAY
    ? null
    : {
        startSec: zonedHourToUtcSec(session.timeZone, date, session.startHour),
        endSec: zonedHourToUtcSec(session.timeZone, date, session.endHour),
      }
  windowCache.set(key, window)
  return window
}

class TradingSessionsRenderer implements IPrimitivePaneRenderer {
  private attached: SeriesAttachedParameter<Time> | null = null
  private boxes: SessionBox[] = []
  private visible = false
  private latestTime = 0
  private barIntervalSec = 0

  setAttached(attached: SeriesAttachedParameter<Time> | null): void {
    this.attached = attached
  }

  setBoxes(boxes: SessionBox[]): void {
    this.boxes = boxes
  }

  setVisible(visible: boolean): void {
    this.visible = visible
  }

  setTimeline(latestTime: number, barIntervalSec: number): void {
    this.latestTime = latestTime
    this.barIntervalSec = barIntervalSec
  }

  draw(target: CanvasRenderingTarget2D): void {
    const attached = this.attached
    if (!attached || !this.visible || this.boxes.length === 0) return

    const timeScale = attached.chart.timeScale()
    const barSpacing = timeScale.options().barSpacing

    target.useMediaCoordinateSpace(({ context, mediaSize }: { context: CanvasRenderingContext2D; mediaSize: { width: number; height: number } }) => {
      context.save()
      context.font = LABEL_FONT
      context.lineWidth = 1
      context.textAlign = 'left'
      for (const box of this.boxes) {
        const firstX = timeScale.timeToCoordinate(box.firstTime as Time)
        const lastX = timeScale.timeToCoordinate(box.lastTime as Time)
        const highY = attached.series.priceToCoordinate(box.high)
        const lowY = attached.series.priceToCoordinate(box.low)
        if (!isFiniteCoordinate(firstX) || !isFiniteCoordinate(lastX) || !isFiniteCoordinate(highY) || !isFiniteCoordinate(lowY)) continue

        const left = Math.round(firstX - barSpacing / 2) + PIXEL_ALIGN
        const barsToEnd = box.lastTime === this.latestTime ? (box.endSec - box.lastTime) / this.barIntervalSec : 1
        const right = Math.round(lastX + barSpacing * (barsToEnd - 0.5)) + PIXEL_ALIGN
        if (right < 0 || left > mediaSize.width) continue
        const top = Math.round(highY) + PIXEL_ALIGN
        const height = Math.max(1, Math.round(lowY) - Math.round(highY))

        context.fillStyle = `rgba(${box.session.rgb}, ${FILL_ALPHA})`
        context.fillRect(left, top, right - left, height)
        context.strokeStyle = `rgba(${box.session.rgb}, ${BORDER_ALPHA})`
        context.strokeRect(left, top, right - left, height)

        if (right - left < LABEL_MIN_BOX_WIDTH) continue
        const labelAbove = top >= LABEL_HEIGHT + LABEL_GAP
        context.textBaseline = labelAbove ? 'bottom' : 'top'
        context.fillStyle = `rgba(${box.session.rgb}, ${LABEL_ALPHA})`
        context.fillText(box.session.label, left + LABEL_INSET, labelAbove ? top - LABEL_GAP : top + LABEL_GAP)
      }
      context.restore()
    })
  }
}

class TradingSessionsPaneView implements IPrimitivePaneView {
  private readonly rendererImpl: TradingSessionsRenderer

  constructor(rendererImpl: TradingSessionsRenderer) {
    this.rendererImpl = rendererImpl
  }

  zOrder(): 'bottom' {
    return 'bottom'
  }

  renderer(): IPrimitivePaneRenderer {
    return this.rendererImpl
  }
}

class TradingSessionsPrimitive implements ISeriesPrimitive<Time> {
  private attachedParam: SeriesAttachedParameter<Time> | null = null
  private readonly rendererImpl = new TradingSessionsRenderer()
  private readonly paneViewImpl = new TradingSessionsPaneView(this.rendererImpl)
  private readonly latest = new Map<string, SessionBox>()
  private boxes: SessionBox[] = []
  private visible = false
  private barIntervalSec = 0
  private latestTime = 0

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

  setVisible(visible: boolean): void {
    this.visible = visible
    this.syncRenderer()
    this.attachedParam?.requestUpdate()
  }

  setCandles(items: readonly TradingSessionCandle[], barIntervalSec: number): void {
    this.boxes = []
    this.latest.clear()
    this.latestTime = 0
    this.barIntervalSec = barIntervalSec
    for (const item of items) this.applyCandle(item)
    this.syncRenderer()
    this.attachedParam?.requestUpdate()
  }

  updateCandle(item: TradingSessionCandle, barIntervalSec: number): void {
    const boxesBefore = this.boxes.length
    const intervalChanged = barIntervalSec !== this.barIntervalSec
    this.barIntervalSec = barIntervalSec
    this.applyCandle(item)
    this.rendererImpl.setTimeline(this.latestTime, this.barIntervalSec)
    if (intervalChanged || this.boxes.length !== boxesBefore) this.syncRenderer()
  }

  private syncRenderer(): void {
    const supported = this.barIntervalSec > 0 && this.barIntervalSec <= MAX_BAR_INTERVAL_SEC
    this.rendererImpl.setVisible(this.visible && supported)
    this.rendererImpl.setBoxes(this.boxes)
    this.rendererImpl.setTimeline(this.latestTime, this.barIntervalSec)
  }

  private applyCandle(item: TradingSessionCandle): void {
    if (!Number.isFinite(item.time) || !Number.isFinite(item.high) || !Number.isFinite(item.low)) return
    this.latestTime = Math.max(this.latestTime, item.time)
    const dayIndex = Math.floor(item.time / SECONDS_IN_DAY)
    for (const session of TRADING_SESSIONS) {
      const window = tradingSessionWindow(session, dayIndex)
      if (!window || item.time < window.startSec || item.time >= window.endSec) continue
      const box = this.latest.get(session.key)
      if (box && box.startSec === window.startSec) {
        box.lastTime = Math.max(box.lastTime, item.time)
        box.high = Math.max(box.high, item.high)
        box.low = Math.min(box.low, item.low)
        continue
      }
      const created: SessionBox = { session, startSec: window.startSec, endSec: window.endSec, firstTime: item.time, lastTime: item.time, high: item.high, low: item.low }
      this.latest.set(session.key, created)
      this.boxes.push(created)
    }
  }
}

export const createTradingSessionsPrimitive = (): ISeriesPrimitive<Time> & {
  setVisible: (visible: boolean) => void
  setCandles: (items: readonly TradingSessionCandle[], barIntervalSec: number) => void
  updateCandle: (item: TradingSessionCandle, barIntervalSec: number) => void
} => new TradingSessionsPrimitive()
