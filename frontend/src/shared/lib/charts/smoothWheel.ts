import type { IChartApi } from 'lightweight-charts'

const SMOOTH_WHEEL_DURATION_MS = 150
const LINE_DELTA_PX = 32
const PAGE_DELTA_PX = 120

const wheelEnabled = (option: boolean | { mouseWheel: boolean }): boolean =>
  typeof option === 'boolean' ? option : option.mouseWheel

interface WheelSegment {
  deltaX: number
  deltaY: number
  startedAt: number
  progress: number
}

const easeOutCubic = (t: number): number => 1 - (1 - t) ** 3

const deltaUnitPx = (event: WheelEvent): number => {
  if (event.deltaMode === WheelEvent.DOM_DELTA_LINE) return LINE_DELTA_PX
  if (event.deltaMode === WheelEvent.DOM_DELTA_PAGE) return PAGE_DELTA_PX
  return 1
}

export const attachSmoothWheel = (chartApi: IChartApi): (() => void) => {
  const element = chartApi.chartElement()
  let segments: WheelSegment[] = []
  let lastEvent: WheelEvent | null = null
  let frameId: number | null = null

  const tick = (now: number): void => {
    let stepX = 0
    let stepY = 0
    for (const segment of segments) {
      const progress = easeOutCubic(Math.min(Math.max((now - segment.startedAt) / SMOOTH_WHEEL_DURATION_MS, 0), 1))
      const share = progress - segment.progress
      segment.progress = progress
      stepX += segment.deltaX * share
      stepY += segment.deltaY * share
    }
    segments = segments.filter((segment) => segment.progress < 1)
    if (lastEvent !== null && (stepX !== 0 || stepY !== 0)) {
      element.dispatchEvent(new WheelEvent('wheel', {
        deltaX: stepX,
        deltaY: stepY,
        deltaMode: WheelEvent.DOM_DELTA_PIXEL,
        clientX: lastEvent.clientX,
        clientY: lastEvent.clientY,
        screenX: lastEvent.screenX,
        screenY: lastEvent.screenY,
        ctrlKey: lastEvent.ctrlKey,
        shiftKey: lastEvent.shiftKey,
        altKey: lastEvent.altKey,
        metaKey: lastEvent.metaKey,
        cancelable: true,
      }))
    }
    frameId = segments.length === 0 ? null : requestAnimationFrame(tick)
  }

  const onWheel = (event: WheelEvent): void => {
    if (!event.isTrusted) return
    const options = chartApi.options()
    const scrollX = event.deltaX !== 0 && wheelEnabled(options.handleScroll)
    const scaleY = event.deltaY !== 0 && wheelEnabled(options.handleScale)
    if (!scrollX && !scaleY) return
    event.preventDefault()
    event.stopPropagation()
    const unit = deltaUnitPx(event)
    segments.push({
      deltaX: scrollX ? event.deltaX * unit : 0,
      deltaY: scaleY ? event.deltaY * unit : 0,
      startedAt: performance.now(),
      progress: 0,
    })
    lastEvent = event
    if (frameId === null) frameId = requestAnimationFrame(tick)
  }

  element.addEventListener('wheel', onWheel, { capture: true, passive: false })

  return () => {
    element.removeEventListener('wheel', onWheel, { capture: true })
    if (frameId !== null) cancelAnimationFrame(frameId)
    frameId = null
    segments = []
  }
}
