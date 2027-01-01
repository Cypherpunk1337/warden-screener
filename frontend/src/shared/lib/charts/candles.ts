import { watch } from 'vue'
import {
  CandlestickSeries,
  CrosshairMode,
  HistogramSeries,
  LineSeries,
  TickMarkType,
  createChart,
  isBusinessDay,
  isUTCTimestamp,
  type IChartApi,
  type AutoscaleInfo,
  type IPaneApi,
  type ISeriesApi,
  type Time,
  type WhitespaceData,
} from 'lightweight-charts'
import { createPaneLegendPrimitive } from '@/shared/ui/candles-chart/model/paneLegend'
import { useChartAppearance } from './appearance'
import { themeOverlay, useAppTheme } from '@/shared/lib/appTheme'
import { useChartLayout } from './layout'
import { CHART_FONT_FAMILY } from './fonts'
import { attachSmoothWheel } from './smoothWheel'

export const FUTURE_BARS_COUNT = 120
const VOLUME_TITLE = 'Объём'
const VOLUME_PANE_STRETCH = 0.3
const VOLUME_SCALE_MARGIN_TOP = 0.2
const VOLUME_OVERLAY_SCALE_ID = 'volume'
const VOLUME_OVERLAY_TOP_FRACTION = 0.88

type CandlesChartVariant = 'full' | 'compact' | 'mini'

interface CreateCandlesChartParams {
  root: HTMLElement
  variant?: CandlesChartVariant
  secondsVisible?: boolean
  showPaneControls?: boolean
}

interface CandlesChartHandle {
  chartApi: IChartApi
  candleSeries: ISeriesApi<'Candlestick'>
  setOnIndicatorRemove: (handler: (indicator: PaneIndicator) => void) => void
  setVolumeData: (points: VolumePoint[]) => void
  updateVolume: (point: VolumePoint) => void
  setVolumeVisible: (visible: boolean) => void
  resetFutureBars: (lastCandleTime: number | null, barIntervalSec: number) => void
  advanceFutureBars: (lastCandleTime: number | null, barIntervalSec: number) => void
  fitContent: () => void
  destroy: () => void
}

type ChartOptions = NonNullable<Parameters<typeof createChart>[1]>

export type PaneIndicator = 'volume'

export interface VolumePoint {
  time: number
  value: number
  color: string
}
const CHART_SCALE_FONT_SIZE = 11
const CHART_TRANSPARENT_LINE = 'rgba(10, 10, 11, 0)'

const { appearance } = useChartAppearance()
const { themeMeta } = useAppTheme()
const { layout } = useChartLayout()

const browserTimeFormat = new Intl.DateTimeFormat(undefined, {
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
})
const browserTimeWithSecondsFormat = new Intl.DateTimeFormat(undefined, {
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hourCycle: 'h23',
})
const browserDayMonthFormat = new Intl.DateTimeFormat(undefined, {
  day: 'numeric',
  month: 'short',
})
const browserMonthYearFormat = new Intl.DateTimeFormat(undefined, {
  month: 'short',
  year: 'numeric',
})
const browserYearFormat = new Intl.DateTimeFormat(undefined, {
  year: 'numeric',
})
const browserDateFormat = new Intl.DateTimeFormat(undefined, {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})

const toLocalDate = (time: Time): Date => {
  if (isUTCTimestamp(time)) {
    return new Date(time * 1000)
  }
  if (isBusinessDay(time)) {
    return new Date(time.year, time.month - 1, time.day)
  }
  return new Date(time)
}

const formatTimeScaleTick = (time: Time, tickMarkType: TickMarkType): string => {
  const date = toLocalDate(time)
  switch (tickMarkType) {
    case TickMarkType.Year:
      return browserYearFormat.format(date)
    case TickMarkType.Month:
      return browserMonthYearFormat.format(date)
    case TickMarkType.DayOfMonth:
      return browserDayMonthFormat.format(date)
    case TickMarkType.TimeWithSeconds:
      return browserTimeWithSecondsFormat.format(date)
    case TickMarkType.Time:
    default:
      return browserTimeFormat.format(date)
  }
}

const formatCrosshairTime = (time: Time, secondsVisible: boolean): string => {
  const date = toLocalDate(time)
  const timePart = secondsVisible
    ? browserTimeWithSecondsFormat.format(date)
    : browserTimeFormat.format(date)
  return `${browserDateFormat.format(date)} ${timePart}`
}

const buildChartOptions = (
  variant: CandlesChartVariant,
  secondsVisible: boolean,
  showPaneControls: boolean,
): ChartOptions => {
  const base: ChartOptions = {
    localization: {
      timeFormatter: (time: Time) => formatCrosshairTime(time, secondsVisible),
    },
    layout: {
      textColor: themeMeta.value.chartText,
      fontFamily: CHART_FONT_FAMILY,
      fontSize: CHART_SCALE_FONT_SIZE,
      attributionLogo: false,
      background: {
        color: appearance.backgroundColor,
      },
      panes: {
        enableResize: showPaneControls,
        separatorColor: showPaneControls ? themeOverlay(0.07) : CHART_TRANSPARENT_LINE,
        separatorHoverColor: showPaneControls ? themeOverlay(0.14) : CHART_TRANSPARENT_LINE,
      },
    },
    grid: {
      vertLines: { visible: false },
      horzLines: { visible: false },
    },
    crosshair: {
      mode: CrosshairMode.Normal,
      vertLine: { color: themeOverlay(0.5) },
      horzLine: { color: themeOverlay(0.5) },
    },
    leftPriceScale: {
      visible: false,
      borderVisible: false,
      borderColor: CHART_TRANSPARENT_LINE,
    },
    rightPriceScale: {
      borderVisible: false,
      borderColor: CHART_TRANSPARENT_LINE,
    },
    timeScale: {
      borderVisible: false,
      borderColor: CHART_TRANSPARENT_LINE,
      timeVisible: true,
      secondsVisible,
      allowShiftVisibleRangeOnWhitespaceReplacement: true,
      rightOffset: layout.rightOffsetBars,
      barSpacing: layout.barSpacingPx,
      tickMarkFormatter: formatTimeScaleTick,
    },
  }

  if (variant === 'compact') {
    return {
      ...base,
      rightPriceScale: {
        visible: false,
      },
      timeScale: {
        ...base.timeScale,
        visible: false,
      },
    }
  }

  return base
}

const buildCandleSeriesOptions = (_variant: CandlesChartVariant) => ({
  upColor: appearance.upColor,
  downColor: appearance.downColor,
  wickUpColor: appearance.wickUpColor,
  wickDownColor: appearance.wickDownColor,
  borderUpColor: appearance.borderUpColor,
  borderDownColor: appearance.borderDownColor,
  borderVisible: true,
  priceLineVisible: true,
  lastValueVisible: false,
})

export const createCandlesChart = ({
  root,
  variant = 'full',
  secondsVisible = false,
  showPaneControls = true,
}: CreateCandlesChartParams): CandlesChartHandle => {
  const chartOptions = buildChartOptions(variant, secondsVisible, showPaneControls)
  const chartApi = createChart(root, {
    ...chartOptions,
    width: root.clientWidth,
    height: root.clientHeight,
  })
  const detachSmoothWheel = attachSmoothWheel(chartApi)

  const candleSeries = chartApi.addSeries(CandlestickSeries, buildCandleSeriesOptions(variant))

  let volumeSeries: ISeriesApi<'Histogram'> | null = null
  let volumePane: IPaneApi<Time> | null = null
  let volumePoints: VolumePoint[] = []
  const volumeLegend = createPaneLegendPrimitive()

  const applyVolumeLegend = (): void => {
    if (!volumeSeries) {
      return
    }
    const last = volumePoints[volumePoints.length - 1]
    volumeLegend.setValue(
      last ? volumeSeries.priceFormatter().format(last.value) : '',
      true,
    )
  }

  const applyVolumeData = (): void => {
    if (!volumeSeries) {
      return
    }
    volumeSeries.setData(volumePoints.map((point) => ({
      time: point.time as Time,
      value: point.value,
      color: point.color,
    })))
    applyVolumeLegend()
  }

  const removeVolumePane = (): void => {
    if (!volumeSeries) {
      return
    }
    volumePane?.detachPrimitive(volumeLegend)
    volumePane = null
    chartApi.removeSeries(volumeSeries)
    volumeSeries = null
  }

  const createVolumePane = (): void => {
    if (!showPaneControls) {
      volumeSeries = chartApi.addSeries(HistogramSeries, {
        priceFormat: { type: 'volume' },
        priceScaleId: VOLUME_OVERLAY_SCALE_ID,
        priceLineVisible: false,
        lastValueVisible: false,
      })
      volumeSeries.priceScale().applyOptions({
        scaleMargins: { top: VOLUME_OVERLAY_TOP_FRACTION, bottom: 0 },
      })
      applyVolumeData()
      return
    }
    const pane = chartApi.addPane()
    volumeSeries = chartApi.addSeries(HistogramSeries, {
      priceFormat: { type: 'volume' },
      priceLineVisible: false,
      lastValueVisible: false,
      autoscaleInfoProvider: (original: () => AutoscaleInfo | null) => {
        const info = original()
        if (!info?.priceRange) {
          return info
        }
        return {
          ...info,
          priceRange: { minValue: 0, maxValue: info.priceRange.maxValue },
        }
      },
    }, pane.paneIndex())
    volumeSeries.priceScale().applyOptions({
      scaleMargins: { top: VOLUME_SCALE_MARGIN_TOP, bottom: 0 },
    })
    pane.setStretchFactor(VOLUME_PANE_STRETCH)
    pane.moveTo(1)
    volumePane = pane
    if (showPaneControls) {
      volumeLegend.setTitle(VOLUME_TITLE)
      pane.attachPrimitive(volumeLegend)
    }
    applyVolumeData()
  }

  const setVolumeVisible = (visible: boolean): void => {
    if (!visible) {
      removeVolumePane()
      return
    }
    if (volumeSeries) {
      return
    }
    createVolumePane()
  }

  const setVolumeData = (points: VolumePoint[]): void => {
    volumePoints = points
    applyVolumeData()
  }

  const updateVolume = (point: VolumePoint): void => {
    const last = volumePoints[volumePoints.length - 1]
    if (last && last.time === point.time) {
      volumePoints[volumePoints.length - 1] = point
    } else if (!last || point.time > last.time) {
      volumePoints.push(point)
    }
    if (!volumeSeries) {
      return
    }
    volumeSeries.update({ time: point.time as Time, value: point.value, color: point.color })
    applyVolumeLegend()
  }

  const futureSeries = chartApi.addSeries(LineSeries, {
    priceScaleId: '',
    priceLineVisible: false,
    lastValueVisible: false,
    crosshairMarkerVisible: false,
  })

  const showsFutureBars = variant !== 'compact'
  let futureAnchorTime: number | null = null
  let futureIntervalSec = 0
  let futureLastTime: number | null = null
  let futureRestoreRaf = 0

  const resetFutureBars = (lastCandleTime: number | null, barIntervalSec: number): void => {
    futureAnchorTime = lastCandleTime
    futureIntervalSec = barIntervalSec
    if (!showsFutureBars || futureAnchorTime === null || futureIntervalSec <= 0) {
      futureLastTime = null
      futureSeries.setData([])
      return
    }
    const data: WhitespaceData<Time>[] = []
    for (let index = 1; index <= FUTURE_BARS_COUNT; index += 1) {
      data.push({ time: (futureAnchorTime + index * futureIntervalSec) as Time })
    }
    futureLastTime = futureAnchorTime + FUTURE_BARS_COUNT * futureIntervalSec
    futureSeries.setData(data)
  }

  const advanceFutureBars = (lastCandleTime: number | null, barIntervalSec: number): void => {
    if (!showsFutureBars) {
      return
    }
    if (lastCandleTime === futureAnchorTime && barIntervalSec === futureIntervalSec) {
      return
    }
    const spanSec = FUTURE_BARS_COUNT * barIntervalSec
    if (
      lastCandleTime === null
      || futureAnchorTime === null
      || futureLastTime === null
      || barIntervalSec !== futureIntervalSec
      || lastCandleTime <= futureAnchorTime
      || lastCandleTime - futureAnchorTime > spanSec
    ) {
      resetFutureBars(lastCandleTime, barIntervalSec)
      return
    }
    futureAnchorTime = lastCandleTime
    const target = lastCandleTime + spanSec
    while (futureLastTime < target) {
      futureLastTime += futureIntervalSec
      futureSeries.update({ time: futureLastTime as Time })
    }
  }

  const fitContent = (): void => {
    futureSeries.setData([])
    chartApi.timeScale().fitContent()
    if (futureRestoreRaf !== 0) {
      cancelAnimationFrame(futureRestoreRaf)
    }
    futureRestoreRaf = requestAnimationFrame(() => {
      futureRestoreRaf = 0
      resetFutureBars(futureAnchorTime, futureIntervalSec)
    })
  }

  let onIndicatorRemove: ((indicator: PaneIndicator) => void) | null = null

  const setOnIndicatorRemove = (handler: (indicator: PaneIndicator) => void): void => {
    onIndicatorRemove = handler
  }

  const legendForPane = (paneIndex: number | undefined): { legend: ReturnType<typeof createPaneLegendPrimitive>; indicator: PaneIndicator } | null => {
    if (paneIndex === undefined) {
      return null
    }
    if (volumeSeries && volumeSeries.getPane().paneIndex() === paneIndex) {
      return { legend: volumeLegend, indicator: 'volume' }
    }
    return null
  }

  chartApi.subscribeCrosshairMove((param) => {
    const target = legendForPane(param.paneIndex)
    volumeLegend.setCloseHovered(false)
    if (!target || !param.point) {
      return
    }
    target.legend.setCloseHovered(target.legend.hitTestClose(param.point.x, param.point.y))
  })

  chartApi.subscribeClick((param) => {
    const target = legendForPane(param.paneIndex)
    if (!target || !param.point) {
      return
    }
    if (target.legend.hitTestClose(param.point.x, param.point.y)) {
      onIndicatorRemove?.(target.indicator)
      return
    }
  })

  const applyLayout = (): void => {
    candleSeries.priceScale().applyOptions({
      scaleMargins: {
        top: layout.scaleMarginTopPercent / 100,
        bottom: layout.scaleMarginBottomPercent / 100,
      },
    })
    chartApi.applyOptions({
      timeScale: {
        rightOffset: layout.rightOffsetBars,
        barSpacing: layout.barSpacingPx,
      },
    })
  }

  applyLayout()

  const stopLayoutWatch = watch(layout, () => {
    applyLayout()
  })

  const stopThemeWatch = watch(themeMeta, (meta) => {
    chartApi.applyOptions({
      layout: {
        textColor: meta.chartText,
        panes: showPaneControls ? { separatorColor: themeOverlay(0.07), separatorHoverColor: themeOverlay(0.14) } : {},
      },
    })
  })

  const stopAppearanceWatch = watch(appearance, () => {
    chartApi.applyOptions({
      layout: {
        background: {
          color: appearance.backgroundColor,
        },
      },
    })
    candleSeries.applyOptions({
      upColor: appearance.upColor,
      downColor: appearance.downColor,
      wickUpColor: appearance.wickUpColor,
      wickDownColor: appearance.wickDownColor,
      borderUpColor: appearance.borderUpColor,
      borderDownColor: appearance.borderDownColor,
    })
  })

  const resizeObserver = new ResizeObserver((entries) => {
    const entry = entries[0]
    if (!entry) {
      return
    }
    const { width, height } = entry.contentRect
    if (width === 0 || height === 0) {
      return
    }
    chartApi.applyOptions({ width, height })
  })
  resizeObserver.observe(root)

  return {
    chartApi,
    candleSeries,
    setOnIndicatorRemove,
    setVolumeData,
    updateVolume,
    setVolumeVisible,
    resetFutureBars,
    advanceFutureBars,
    fitContent,
    destroy: () => {
      if (futureRestoreRaf !== 0) {
        cancelAnimationFrame(futureRestoreRaf)
        futureRestoreRaf = 0
      }
      stopAppearanceWatch()
      stopThemeWatch()
      stopLayoutWatch()
      resizeObserver.disconnect()
      detachSmoothWheel()
      chartApi.remove()
    },
  }
}
