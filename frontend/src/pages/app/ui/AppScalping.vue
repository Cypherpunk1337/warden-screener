<script setup lang="ts">
import { computed, inject, nextTick, onBeforeUnmount, provide, ref, watch } from 'vue'
import type { Ref } from 'vue'
import AppScalpingPanel from './AppScalpingPanel.vue'
import AppScalpingEventFeed from './AppScalpingEventFeed.vue'
import AppScalpingImpulseFeed from './AppScalpingImpulseFeed.vue'
import AppScalpingImpulseSettings from './AppScalpingImpulseSettings.vue'
import AppScalpingTwapFeed from './AppScalpingTwapFeed.vue'
import AppScalpingTwapSettings from './AppScalpingTwapSettings.vue'
import AppScalpingAlgoSettings from './AppScalpingAlgoSettings.vue'
import AppScalpingDensitySettings from './AppScalpingDensitySettings.vue'
import AppScalpingChartSlot from './AppScalpingChartSlot.vue'
import type { Exchange } from '@/shared/api'
import type { Timeframe } from '../model/state'
import { useNotificationSound, useSpeech } from '@/shared/composables'
import { openInTigerTradeOrNotify } from '@/shared/lib/tigertrade'
import { openInVatagaOrNotify } from '@/shared/lib/vataga'
import { ScalpingMetricsKey, useScalpingMetrics } from '../model/scalping/useScalpingMetrics'
import { useScalpingImpulseSettings } from '../model/scalping/useScalpingImpulseSettings'
import { buildImpulseSpeechParts } from '../model/scalping/impulseSpeech'
import { buildTwapSpeechParts } from '../model/scalping/twapSpeech'
import { useScalpingTwapSettings } from '../model/scalping/useScalpingTwapSettings'
import { useScalpingAlgoSettings } from '../model/scalping/useScalpingAlgoSettings'
import { ScalpingAlgoChartKey, useScalpingAlgo, type ScalpingAlgoSeries } from '../model/scalping/useScalpingAlgo'
import { buildAlgoSpeechParts } from '../model/scalping/algoSpeech'
import { buildAlgoSeriesEntry, sameAlgoSeriesEntries } from '../model/scalping/algoMarkers'
import { setChartAlgoSeries } from '../model/chartAlgoSeries'
import { setChartDensityFilter } from '../model/chartDensityFilters'
import type { DensitySettings } from '../model/density/settings'
import { chartImpulseMarkerKey, setChartImpulseMarkers } from '../model/chartImpulseMarkers'
import { buildImpulseMarkers, sameImpulseMarkers } from '../model/scalping/impulseMarkers'
import { useChartAppearance } from '@/shared/lib/charts/appearance'
import type { SeriesMarker, Time } from 'lightweight-charts'
import type { AlgoSeriesEntry } from '@/shared/ui/candles-chart/model/algoSeriesMarker'
import { ScalpingTwapChartKey, useScalpingTwaps } from '../model/scalping/useScalpingTwaps'
import { ScalpingImpulseRawRowsKey, ScalpingImpulseRowsKey, useScalpingImpulses } from '../model/scalping/useScalpingImpulses'
import { useScalpingComboAlerts } from '../model/scalping/useScalpingComboAlerts'
import { useScalpingDensities, type ScalpingDensityEvent } from '../model/scalping/useScalpingDensities'
import { buildScalpingDensityChartFilter, useScalpingDensitySettings } from '../model/scalping/useScalpingDensitySettings'
import { buildDensitySpeechParts } from '../model/scalping/densitySpeech'
import { useScalpingChartQueue } from '../model/scalping/useScalpingChartQueue'
import { useScalpingChartTimeframes } from '../model/scalping/useScalpingChartTimeframes'
import { useScalpingLayout } from '../model/scalping/useScalpingLayout'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { toExchangeKey } from '@/shared/lib/exchange'
import {
  SCALPING_CHART_SLOTS,
  type ScalpingChartSlot,
  type ScalpingColumnKey,
  type ScalpingEventRow,
  type ScalpingTwapRow,
} from '../model/scalping/mock'

const props = defineProps<{
  expandedSymbol: string | null
}>()

const emit = defineEmits<{
  openChart: [payload: { exchange: Exchange; symbol: string; timeframe: Timeframe }]
  openCustomAlerts: []
}>()

const { visibleColumns, state: layoutState, isVisible: isColumnVisible } = useScalpingLayout()

const chartsOf = (key: ScalpingColumnKey): ScalpingChartSlot[] =>
  SCALPING_CHART_SLOTS.filter((slot) => slot.column === key).slice(0, layoutState.chartsPerColumn)

const columnRows = computed(() => (layoutState.chartsPerColumn === 0
  ? 'minmax(0, 1fr)'
  : `var(--scalping-panel-height) repeat(${layoutState.chartsPerColumn}, minmax(0, 1fr))`))

const { settings: impulseSettings, setSoundEnabled: setImpulseSoundEnabled } = useScalpingImpulseSettings()
const { playSound } = useNotificationSound()
const { speak, cancel: cancelSpeech } = useSpeech()

const { rows: impulseRows, rawRows: impulseRawRows, isLive: impulseLive } = useScalpingImpulses({
  onAutoOpen: (payload) => {
    if (!isColumnVisible('impulse')) return
    if (impulseSettings.open_tigertrade) {
      void openInTigerTradeOrNotify(
        payload.exchange,
        payload.marketType,
        payload.symbol,
        impulseSettings.tigertrade_link_group,
      )
    }
    if (impulseSettings.open_vataga) {
      void openInVatagaOrNotify(payload.exchange, payload.marketType, payload.symbol)
    }
  },
})

provide(ScalpingImpulseRowsKey, impulseRows)
provide(ScalpingImpulseRawRowsKey, impulseRawRows)

const impulseQueue = useScalpingChartQueue(impulseRows, () => chartsOf('impulse'))

const comboRows = useScalpingComboAlerts()

const comboQueue = useScalpingChartQueue(comboRows, () => chartsOf('combo'))

const {
  settings: twapSettings,
  setSoundEnabled: setTwapSoundEnabled,
  ignoreAsset: ignoreTwapAsset,
} = useScalpingTwapSettings()

const {
  rows: twapRows,
  recentRows: twapRecentRows,
  isLive: twapLive,
  slicesFor: twapSlicesFor,
  ensureSlices: ensureTwapSlices,
} = useScalpingTwaps({
  onAutoOpen: (payload) => {
    if (!isColumnVisible('twap')) return
    if (twapSettings.open_tigertrade) {
      void openInTigerTradeOrNotify(
        payload.exchange,
        payload.marketType,
        payload.symbol,
        twapSettings.tigertrade_link_group,
      )
    }
    if (twapSettings.open_vataga) {
      void openInVatagaOrNotify(payload.exchange, payload.marketType, payload.symbol)
    }
  },
})

provide(ScalpingTwapChartKey, {
  rows: twapRecentRows,
  slicesFor: twapSlicesFor,
  ensureSlices: ensureTwapSlices,
})

const twapQueue = useScalpingChartQueue(twapRecentRows, () => chartsOf('twap'))

const {
  settings: algoSettings,
  setSoundEnabled: setAlgoSoundEnabled,
  ignoreAsset: ignoreAlgoAsset,
} = useScalpingAlgoSettings()

const {
  rows: algoRows,
  isLive: algoLive,
  printsFor: algoPrintsFor,
  sideFor: algoSideFor,
  seriesFor: algoSeriesFor,
} = useScalpingAlgo({
  onDetected: (series) => announceAlgo(series),
  onAutoOpen: (payload) => {
    if (!isColumnVisible('algo')) return
    if (algoSettings.open_tigertrade) {
      void openInTigerTradeOrNotify(
        payload.exchange,
        payload.marketType,
        payload.symbol,
        algoSettings.tigertrade_link_group,
      )
    }
    if (algoSettings.open_vataga) {
      void openInVatagaOrNotify(payload.exchange, payload.marketType, payload.symbol)
    }
  },
})

provide(ScalpingAlgoChartKey, { printsFor: algoPrintsFor, sideFor: algoSideFor, seriesFor: algoSeriesFor })

const { appearance } = useChartAppearance()

const openedChart = ref<{ column: ScalpingColumnKey; exchange: Exchange; baseAsset: string; symbol: string } | null>(null)

const activeChart = computed(() =>
  openedChart.value !== null && openedChart.value.symbol === props.expandedSymbol ? openedChart.value : null)

const openedMarkerKey = computed<string | null>(() =>
  activeChart.value ? chartImpulseMarkerKey(activeChart.value.exchange, activeChart.value.symbol) : null)

const openedImpulseMarkers = computed<SeriesMarker<Time>[]>((previous) => {
  const opened = activeChart.value
  if (opened === null || opened.column !== 'impulse') return previous !== undefined && previous.length === 0 ? previous : []
  const next = buildImpulseMarkers(impulseRawRows.value, opened.exchange, opened.baseAsset, appearance).markers
  return previous !== undefined && sameImpulseMarkers(previous, next) ? previous : next
})

const openedAlgoEntries = computed<AlgoSeriesEntry[]>((previous) => {
  const opened = activeChart.value
  if (opened === null || opened.column !== 'algo') return previous !== undefined && previous.length === 0 ? previous : []
  const next: AlgoSeriesEntry[] = []
  for (const item of algoSeriesFor(opened.exchange, opened.baseAsset)) {
    const entry = buildAlgoSeriesEntry(item.id, item.side, item.pattern, item.prints)
    if (entry !== null) next.push(entry)
  }
  return previous !== undefined && sameAlgoSeriesEntries(previous, next) ? previous : next
})

const mainDensitySettings = inject<Ref<DensitySettings> | null>('densitySettings', null)

const clearOpenedMarkers = (key: string): void => {
  setChartImpulseMarkers(key, [])
  setChartAlgoSeries(key, [])
  setChartDensityFilter(key, null)
}

watch([openedMarkerKey, openedImpulseMarkers, openedAlgoEntries], ([key, markers, entries], [previousKey]) => {
  if (previousKey && previousKey !== key) clearOpenedMarkers(previousKey)
  if (key === null) return
  setChartImpulseMarkers(key, markers)
  setChartAlgoSeries(key, entries)
  const opened = activeChart.value
  setChartDensityFilter(key, opened !== null && opened.column === 'densities'
    ? buildScalpingDensityChartFilter(opened.exchange, mainDensitySettings?.value ?? null)
    : null)
})

const openChart = (
  column: ScalpingColumnKey,
  baseAsset: string,
  payload: { exchange: Exchange; symbol: string; timeframe: Timeframe },
): void => {
  openedChart.value = { column, exchange: payload.exchange, baseAsset: baseAsset.toUpperCase(), symbol: payload.symbol.toUpperCase() }
  emit('openChart', payload)
}

const algoQueue = useScalpingChartQueue(algoRows, () => chartsOf('algo'))

const {
  settings: densitySettings,
  setSoundEnabled: setDensitySoundEnabled,
  ignoreAsset: ignoreDensityAsset,
} = useScalpingDensitySettings()

const { rows: densityRows, events: densityEvents, isLive: densityLive } = useScalpingDensities()

const densityQueue = useScalpingChartQueue(densityRows, () => chartsOf('densities'))

const timeframes = useScalpingChartTimeframes()
const { findSymbolByBaseAsset } = useSymbolsData()

const openRowChart = (
  row: { id?: string; symbol: string; chartExchange?: Exchange },
  column: ScalpingColumnKey,
): void => {
  const exchange = row.chartExchange
  if (!exchange) return
  const symbol = findSymbolByBaseAsset(exchange, row.symbol)
  if (!symbol) return
  const slot = SCALPING_CHART_SLOTS.find((item) => item.column === column)
  if (!slot) return
  openChart(column, row.symbol, { exchange, symbol, timeframe: timeframes.read(slot.id, slot.timeframe) })
}

const slotsOf = (key: ScalpingColumnKey): (ScalpingChartSlot | null)[] => {
  if (key === 'combo') return comboQueue.value
  if (key === 'impulse') return impulseQueue.value
  if (key === 'twap') return twapQueue.value
  if (key === 'algo') return algoQueue.value
  return densityQueue.value
}

const metricScope = computed<{ exchange: Exchange; baseAsset: string }[]>(() =>
  visibleColumns.value
    .flatMap((column) => slotsOf(column.key))
    .filter((slot): slot is ScalpingChartSlot => slot !== null)
    .map((slot) => ({ exchange: slot.exchange, baseAsset: slot.baseAsset })))

provide(ScalpingMetricsKey, useScalpingMetrics(metricScope))

const FLASH_DURATION_MS = 1650
const LIVE_EVENT_MAX_AGE_MS = 10_000

const slotKey = (slot: ScalpingChartSlot): string => `${slot.exchange}:${slot.baseAsset}`

const flashingKeys = ref<Set<string>>(new Set())
const flashTimers = new Map<string, ReturnType<typeof setTimeout>>()

const setFlashing = (key: string, on: boolean): void => {
  const next = new Set(flashingKeys.value)
  if (on) next.add(key)
  else next.delete(key)
  flashingKeys.value = next
}

const flashKey = (key: string): void => {
  const running = flashTimers.get(key)
  if (running) clearTimeout(running)
  if (flashingKeys.value.has(key)) {
    setFlashing(key, false)
    void nextTick(() => setFlashing(key, true))
  } else {
    setFlashing(key, true)
  }
  flashTimers.set(key, setTimeout(() => {
    setFlashing(key, false)
    flashTimers.delete(key)
  }, FLASH_DURATION_MS))
}

let lastSeenImpulseId: string | null = null
let lastSeenImpulseTs = 0

const announcedAt = new Map<string, number>()

const announceKey = (row: ScalpingEventRow): string =>
  `${row.symbol.toUpperCase()}:${row.kind ?? row.type}:${row.accent}`

const speechTimers = new Map<string, ReturnType<typeof setTimeout>>()

const speakRow = (row: ScalpingEventRow): void => {
  speak({
    parts: buildImpulseSpeechParts(row, impulseSettings.voice_template),
    voiceUri: impulseSettings.voice_uri,
    rate: impulseSettings.voice_rate,
    volume: impulseSettings.voice_volume / 100,
  })
}

const announce = (rows: ScalpingEventRow[]): void => {
  if (!impulseSettings.sound_enabled || !isColumnVisible('impulse')) return
  const now = Date.now()
  const mergeWindowMs = impulseSettings.merge.enabled ? impulseSettings.merge.window_sec * 1000 : 0
  for (const [key, at] of announcedAt) {
    if (now - at > Math.max(mergeWindowMs, LIVE_EVENT_MAX_AGE_MS)) announcedAt.delete(key)
  }
  const pending = rows.filter((row) => {
    const key = announceKey(row)
    const previous = announcedAt.get(key)
    if (previous !== undefined && now - previous <= mergeWindowMs) return false
    announcedAt.set(key, now)
    return true
  })
  if (pending.length === 0) return
  playSound(impulseSettings.sound_id, { ignoreMute: true })
  if (!impulseSettings.voice_enabled) return
  for (const row of pending) {
    if (mergeWindowMs === 0) {
      speakRow(row)
      continue
    }
    const key = announceKey(row)
    if (speechTimers.has(key)) continue
    speechTimers.set(key, setTimeout(() => {
      speechTimers.delete(key)
      const merged = impulseRows.value.find((item) => announceKey(item) === key)
      speakRow(merged ?? row)
    }, mergeWindowMs))
  }
}

watch(impulseRows, (next) => {
  if (next.length === 0) return
  if (lastSeenImpulseId === null) {
    lastSeenImpulseId = next[0].id
    lastSeenImpulseTs = next[0].ts ?? 0
    return
  }
  const fresh: ScalpingEventRow[] = []
  for (const row of next) {
    if (row.id === lastSeenImpulseId) break
    if ((row.ts ?? 0) <= lastSeenImpulseTs) break
    fresh.push(row)
  }
  lastSeenImpulseId = next[0].id
  lastSeenImpulseTs = Math.max(lastSeenImpulseTs, next[0].ts ?? 0)
  const now = Date.now()
  const live = fresh.filter((row) =>
    row.receivedAt !== undefined && now - row.receivedAt < LIVE_EVENT_MAX_AGE_MS)
  if (live.length === 0) return
  const flashKeys = live
    .filter((row) => row.chartExchange)
    .map((row) => `${row.chartExchange}:${row.symbol.toUpperCase()}`)
  for (const key of new Set(flashKeys)) flashKey(key)
  announce(live.slice().reverse())
})

const announcedTwapIds = new Set<string>()

const announceTwaps = (rows: ScalpingTwapRow[]): void => {
  if (!twapSettings.sound_enabled || !isColumnVisible('twap')) return
  playSound(twapSettings.sound_id, { ignoreMute: true })
  if (!twapSettings.voice_enabled) return
  for (const row of rows) {
    speak({
      parts: buildTwapSpeechParts(row, twapSettings.voice_template),
      voiceUri: twapSettings.voice_uri,
      rate: twapSettings.voice_rate,
      volume: twapSettings.voice_volume / 100,
    })
  }
}

watch(twapRecentRows, (next) => {
  const now = Date.now()
  const fresh = next.filter((row) => {
    const receivedAt = row.receivedAt
    if (receivedAt === undefined || receivedAt === 0) return false
    if (now - receivedAt >= LIVE_EVENT_MAX_AGE_MS) return false
    return !announcedTwapIds.has(row.id)
  })
  if (fresh.length === 0) return
  for (const row of fresh) announcedTwapIds.add(row.id)
  if (announcedTwapIds.size > 1000) {
    const alive = new Set(next.map((row) => row.id))
    for (const id of announcedTwapIds) {
      if (!alive.has(id)) announcedTwapIds.delete(id)
    }
  }
  const flashKeys = fresh
    .filter((row) => row.chartExchange)
    .map((row) => `${row.chartExchange}:${row.symbol}`)
  for (const key of new Set(flashKeys)) flashKey(key)
  announceTwaps(fresh)
})

const announceAlgo = (series: ScalpingAlgoSeries): void => {
  const exchangeKey = toExchangeKey(series.exchange, series.marketType)
  if (exchangeKey) flashKey(`${exchangeKey}:${series.baseAsset.toUpperCase()}`)
  if (!algoSettings.sound_enabled || !isColumnVisible('algo')) return
  playSound(algoSettings.sound_id, { ignoreMute: true })
  if (!algoSettings.voice_enabled) return
  speak({
    parts: buildAlgoSpeechParts(series, algoSettings.voice_template),
    voiceUri: algoSettings.voice_uri,
    rate: algoSettings.voice_rate,
    volume: algoSettings.voice_volume / 100,
  })
}

const announcedDensityIds = new Set<string>()

const announceDensities = (events: ScalpingDensityEvent[]): void => {
  if (!densitySettings.sound_enabled || !isColumnVisible('densities')) return
  playSound(densitySettings.sound_id, { ignoreMute: true })
  if (!densitySettings.voice_enabled) return
  for (const event of events) {
    speak({
      parts: buildDensitySpeechParts(event, densitySettings.voice_template),
      voiceUri: densitySettings.voice_uri,
      rate: densitySettings.voice_rate,
      volume: densitySettings.voice_volume / 100,
    })
  }
}

watch(densityEvents, (next) => {
  const now = Date.now()
  const fresh = next.filter((event) =>
    now - event.receivedAt < LIVE_EVENT_MAX_AGE_MS && !announcedDensityIds.has(event.id))
  if (fresh.length === 0) return
  for (const event of fresh) announcedDensityIds.add(event.id)
  if (announcedDensityIds.size > 1000) {
    const alive = new Set(next.map((event) => event.id))
    for (const id of announcedDensityIds) {
      if (!alive.has(id)) announcedDensityIds.delete(id)
    }
  }
  const flashKeys = fresh
    .map((event) => {
      const exchangeKey = toExchangeKey(event.item.exchange, event.item.market_type)
      return exchangeKey ? `${exchangeKey}:${event.item.base_asset.toUpperCase()}` : null
    })
    .filter((key): key is string => key !== null)
  for (const key of new Set(flashKeys)) flashKey(key)
  announceDensities(fresh.slice().reverse())
})

const flashedComboIds = new Set<string>()

watch(comboRows, (next) => {
  const now = Date.now()
  const fresh = next.filter((row) =>
    row.receivedAt !== undefined
    && now - row.receivedAt < LIVE_EVENT_MAX_AGE_MS
    && !flashedComboIds.has(row.id))
  if (fresh.length === 0) return
  for (const row of fresh) flashedComboIds.add(row.id)
  if (flashedComboIds.size > 1000) {
    const alive = new Set(next.map((row) => row.id))
    for (const id of flashedComboIds) {
      if (!alive.has(id)) flashedComboIds.delete(id)
    }
  }
  const flashKeys = fresh
    .filter((row) => row.chartExchange)
    .map((row) => `${row.chartExchange}:${row.symbol.toUpperCase()}`)
  for (const key of new Set(flashKeys)) flashKey(key)
})

onBeforeUnmount(() => {
  if (openedMarkerKey.value !== null) clearOpenedMarkers(openedMarkerKey.value)
  for (const timer of flashTimers.values()) clearTimeout(timer)
  flashTimers.clear()
  for (const timer of speechTimers.values()) clearTimeout(timer)
  speechTimers.clear()
  cancelSpeech()
})

const impulseSettingsOpen = ref(false)
const twapSettingsOpen = ref(false)
const algoSettingsOpen = ref(false)
const densitySettingsOpen = ref(false)

const hasSettings = (key: ScalpingColumnKey): boolean =>
  key === 'combo' || key === 'impulse' || key === 'twap' || key === 'algo' || key === 'densities'

const settingsLabelOf = (key: ScalpingColumnKey): string =>
  key === 'combo' ? 'Правила комбо-алертов' : 'Настройки ленты'

const settingsOpenOf = (key: ScalpingColumnKey): boolean => {
  if (key === 'impulse') return impulseSettingsOpen.value
  if (key === 'twap') return twapSettingsOpen.value
  if (key === 'algo') return algoSettingsOpen.value
  if (key === 'densities') return densitySettingsOpen.value
  return false
}

const toggleSettings = (key: ScalpingColumnKey): void => {
  if (key === 'combo') emit('openCustomAlerts')
  if (key === 'impulse') impulseSettingsOpen.value = !impulseSettingsOpen.value
  if (key === 'twap') twapSettingsOpen.value = !twapSettingsOpen.value
  if (key === 'algo') algoSettingsOpen.value = !algoSettingsOpen.value
  if (key === 'densities') densitySettingsOpen.value = !densitySettingsOpen.value
}

const soundOnOf = (key: ScalpingColumnKey): boolean | undefined => {
  if (key === 'impulse') return impulseSettings.sound_enabled
  if (key === 'twap') return twapSettings.sound_enabled
  if (key === 'algo') return algoSettings.sound_enabled
  if (key === 'densities') return densitySettings.sound_enabled
  return undefined
}

const toggleSound = (key: ScalpingColumnKey): void => {
  if (key === 'impulse') setImpulseSoundEnabled(!impulseSettings.sound_enabled)
  if (key === 'twap') setTwapSoundEnabled(!twapSettings.sound_enabled)
  if (key === 'algo') setAlgoSoundEnabled(!algoSettings.sound_enabled)
  if (key === 'densities') setDensitySoundEnabled(!densitySettings.sound_enabled)
}

</script>

<template>
  <div
    class="app-scalping"
    :style="{ gridTemplateColumns: `repeat(${Math.max(visibleColumns.length, 1)}, minmax(0, 1fr))` }"
  >
    <div
      v-if="visibleColumns.length === 0"
      class="app-scalping__empty"
    >Все блоки скрыты. Включите нужные в «Раскладке» в шапке.</div>
    <div
      v-for="column in visibleColumns"
      :key="column.key"
      class="app-scalping__column"
      :style="{ '--scalping-accent': column.accent, gridTemplateRows: columnRows }"
    >
      <div class="app-scalping__panel">
        <AppScalpingPanel
          :title="column.title"
          :hint="column.hint"
          :has-sound="column.hasSound"
          :has-settings="hasSettings(column.key)"
          :settings-label="settingsLabelOf(column.key)"
          :settings-open="settingsOpenOf(column.key)"
          :sound-on="soundOnOf(column.key)"
          @toggle-settings="toggleSettings(column.key)"
          @toggle-sound="toggleSound(column.key)"
        >
          <AppScalpingEventFeed
            v-if="column.key === 'combo'"
            :rows="comboRows"
            empty-title="Ожидание срабатываний…"
            terminals
            @open="openRowChart($event, column.key)"
          />
          <AppScalpingImpulseFeed
            v-else-if="column.key === 'impulse'"
            :rows="impulseRows"
            :is-live="impulseLive"
            @open="openRowChart($event, column.key)"
          />
          <AppScalpingTwapFeed
            v-else-if="column.key === 'twap'"
            :rows="twapRows"
            :is-live="twapLive"
            @ignore="ignoreTwapAsset"
            @open="openRowChart($event, column.key)"
          />
          <AppScalpingEventFeed
            v-else-if="column.key === 'algo'"
            :rows="algoRows"
            :empty-title="algoLive ? 'Ожидание серий…' : 'Нет связи'"
            ignorable
            terminals
            @ignore="ignoreAlgoAsset"
            @open="openRowChart($event, column.key)"
          />
          <AppScalpingEventFeed
            v-else
            :rows="densityRows"
            :empty-title="densityLive ? 'Ожидание плотностей…' : 'Нет связи'"
            ignorable
            terminals
            @ignore="ignoreDensityAsset"
            @open="openRowChart($event, column.key)"
          />
        </AppScalpingPanel>
      </div>
      <div
        v-for="(chart, index) in slotsOf(column.key)"
        :key="chart ? `${column.key}-${chart.exchange}-${chart.baseAsset}` : `${column.key}-empty-${index}`"
        class="app-scalping__chart"
      >
        <AppScalpingChartSlot
          v-if="chart"
          :chart="chart"
          :flash="chart !== null && flashingKeys.has(slotKey(chart))"
          @expand="openChart(chart.column, chart.baseAsset, $event)"
        />
        <div
          v-else
          class="app-scalping__chart-empty"
        >Ожидание события</div>
      </div>
    </div>
    <AppScalpingImpulseSettings
      :open="impulseSettingsOpen"
      @close="impulseSettingsOpen = false"
    />
    <AppScalpingTwapSettings
      :open="twapSettingsOpen"
      @close="twapSettingsOpen = false"
    />
    <AppScalpingAlgoSettings
      :open="algoSettingsOpen"
      @close="algoSettingsOpen = false"
    />
    <AppScalpingDensitySettings
      :open="densitySettingsOpen"
      @close="densitySettingsOpen = false"
    />
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-scalping {
    --scalping-panel-height: 168px;
    --scalping-gap: 3px;
    --scalping-card-radius: 3px;
    --scalping-head-font: var(--app-font-terminal);
    --scalping-head-size: 11px;
    --scalping-head-size-sm: 10px;
    --scalping-head-logo: 16px;
    --scalping-card-bg: var(--app-surface-solid);
    --scalping-card-border: var(--app-border);

    display: grid;
    gap: var(--scalping-gap);
    padding: var(--scalping-gap);
    flex: 1;
    min-width: 0;
    min-height: 0;
    overflow: hidden;
    background: var(--app-bg);
  }

  & .app-scalping__empty {
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--app-muted);
    font-size: 13px;
  }

  & .app-scalping__column {
    display: grid;
    gap: var(--scalping-gap);
    min-width: 0;
    min-height: 0;
  }

  & .app-scalping__chart-empty {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 100%;
    color: var(--app-muted);
    font-family: var(--app-font-terminal);
    font-size: var(--scalping-head-size);
  }

  & .app-scalping__panel,
  & .app-scalping__chart {
    min-width: 0;
    min-height: 0;
    overflow: hidden;
    border: 1px solid var(--scalping-card-border);
    border-radius: var(--scalping-card-radius);
    background: var(--scalping-card-bg);
  }
}
</style>
