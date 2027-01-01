<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { OB_MARKETS, obMarketDef, useOrderBookSymbols, type ObMarket, type ObMarketKey } from '../model/orderbook/markets'
import { useOrderBook } from '../model/orderbook/useOrderBook'
import { buildOrderBookView, formatVolume, type OrderBookRow } from '../model/orderbook/orderBookView'
import { orderBookSettingsOpen } from '../model/orderbook/uiState'
import type { WidgetInstance } from '../model/useWorkspaces'
import { UiTermColorInput, UiTermSegmented, UiTermSpinner, UiTermSwitch } from '@/shared/ui/terminal'
import type { UiTermSegment } from '@/shared/ui/terminal'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  'update:config': [patch: Record<string, unknown>]
}>()

const ROW_HEIGHT = 18
const MAX_PER_SIDE = 400
const PAN_ROWS_PER_NOTCH = 3
const DEFAULT_BIG1_COLOR = '#a73bd8'
const DEFAULT_BIG2_COLOR = '#e0a020'

const exchange = computed<ObMarketKey | ''>(() => {
  const ex = props.widget.config?.exchange
  return typeof ex === 'string' ? (ex as ObMarketKey) : ''
})

const baseAsset = computed<string>(() => {
  const ba = props.widget.config?.baseAsset
  return typeof ba === 'string' ? ba : ''
})

const step = computed<number>(() => {
  const s = props.widget.config?.step
  return typeof s === 'number' && s >= 1 ? Math.floor(s) : 1
})

const minimizeVolume = computed<boolean>(() => props.widget.config?.minimizeVolume !== false)

const volumeInUsd = computed<boolean>(() => props.widget.config?.volumeInUsd !== false)

const numericConfig = (key: string): number | null => {
  const v = props.widget.config?.[key]
  return typeof v === 'number' && v > 0 ? v : null
}

const fullScaleVolume = computed<number | null>(() => numericConfig('fullScaleVolume'))
const bigVolume1 = computed<number | null>(() => numericConfig('bigVolume1'))
const bigVolume2 = computed<number | null>(() => numericConfig('bigVolume2'))
const bigVolume1Mult = computed<number | null>(() => numericConfig('bigVolume1Mult'))
const bigVolume2Mult = computed<number | null>(() => numericConfig('bigVolume2Mult'))

const mult1Text = ref('')
const mult2Text = ref('')
const multFocused = ref<0 | 1 | 2>(0)

watch(bigVolume1Mult, (v) => {
  if (multFocused.value !== 1) mult1Text.value = v === null ? '' : String(v)
}, { immediate: true })
watch(bigVolume2Mult, (v) => {
  if (multFocused.value !== 2) mult2Text.value = v === null ? '' : String(v)
}, { immediate: true })

const stringConfig = (key: string): string | null => {
  const v = props.widget.config?.[key]
  return typeof v === 'string' && v.length > 0 ? v : null
}
const bigVolume1Color = computed<string>(() => stringConfig('bigVolume1Color') ?? DEFAULT_BIG1_COLOR)
const bigVolume2Color = computed<string>(() => stringConfig('bigVolume2Color') ?? DEFAULT_BIG2_COLOR)

const autocenter = computed<boolean>(() => props.widget.config?.autocenter === true)

const obSymbols = useOrderBookSymbols()

const symbol = computed<string>(() => {
  if (!exchange.value || !baseAsset.value) return ''
  return obSymbols.findSymbol(exchange.value, baseAsset.value) ?? ''
})

const tickSize = computed<string | null>(() => {
  if (!exchange.value || !symbol.value) return null
  return obSymbols.getTickSize(exchange.value, symbol.value)
})

const { book, synced } = useOrderBook({ exchange, symbol })

const compressionMode = computed<'ticks' | 'percent'>(() =>
  props.widget.config?.compressionMode === 'percent' ? 'percent' : 'ticks',
)

const stepPercent = computed<number>(() => {
  const v = props.widget.config?.stepPercent
  return typeof v === 'number' && v > 0 ? v : 0.1
})

const refPrice = computed<number | null>(() => {
  const b = book.value
  const ask = b.asks[0]?.price
  const bid = b.bids[0]?.price
  if (ask !== undefined && bid !== undefined) return (ask + bid) / 2
  return ask ?? bid ?? null
})

const visibleHalfRows = computed<number>(() => Math.max(1, Math.floor(rowsFit.value / 2)))

const minStepPercent = computed<number>(() => {
  const tickNum = tickSize.value ? Number(tickSize.value) : Number.NaN
  const ref = refPrice.value
  if (!ref || ref <= 0 || !Number.isFinite(tickNum) || tickNum <= 0) return 0
  return (visibleHalfRows.value * tickNum / ref) * 100
})

const clampedStepPercent = computed<number>(() => Math.max(stepPercent.value, minStepPercent.value))

const effectiveStepTicks = computed<number>(() => {
  if (compressionMode.value !== 'percent') return step.value
  const tickNum = tickSize.value ? Number(tickSize.value) : Number.NaN
  const ref = refPrice.value
  if (!ref || !Number.isFinite(tickNum) || tickNum <= 0) return step.value
  return Math.max(1, Math.round((ref * clampedStepPercent.value / 100) / visibleHalfRows.value / tickNum))
})

const view = computed(() =>
  buildOrderBookView(book.value, {
    tickSize: tickSize.value,
    step: effectiveStepTicks.value,
    minimizeVolume: minimizeVolume.value,
    volumeInUsd: volumeInUsd.value,
    fullScaleVolume: fullScaleVolume.value,
    bigVolume1: bigVolume1.value,
    bigVolume1Mult: bigVolume1Mult.value,
    bigVolume2: bigVolume2.value,
    bigVolume2Mult: bigVolume2Mult.value,
    maxPerSide: MAX_PER_SIDE,
  }),
)

const scaleBaseValue = computed<number>(() => {
  const f = fullScaleVolume.value
  return f !== null && f > 0 ? f : view.value.maxLevelValue
})

const bigVolume1AbsDisplay = computed<number | ''>(() =>
  bigVolume1Mult.value !== null ? Math.round(bigVolume1Mult.value * scaleBaseValue.value) : (bigVolume1.value ?? ''),
)

const bigVolume2AbsDisplay = computed<number | ''>(() =>
  bigVolume2Mult.value !== null ? Math.round(bigVolume2Mult.value * scaleBaseValue.value) : (bigVolume2.value ?? ''),
)

const askByTicks = computed<Map<number, OrderBookRow>>(() => {
  const map = new Map<number, OrderBookRow>()
  for (const row of view.value.asks) map.set(row.bucketTicks, row)
  return map
})

const bidByTicks = computed<Map<number, OrderBookRow>>(() => {
  const map = new Map<number, OrderBookRow>()
  for (const row of view.value.bids) map.set(row.bucketTicks, row)
  return map
})

const ladderRef = ref<HTMLDivElement | null>(null)
const viewportHeight = ref(0)
const anchorTicks = ref<number | null>(null)

const rootRef = ref<HTMLElement | null>(null)
const isActive = ref(false)
const pointerInside = ref(false)
const shiftHeld = ref(false)
const hHeld = ref(false)
const zHeld = ref(false)
const shiftAutocenter = computed<boolean>(() => isActive.value && shiftHeld.value)

const scalePreviewText = computed<string>(() => {
  const base = fullScaleVolume.value ?? view.value.maxLevelValue
  return formatVolume(base > 0 ? base : 0, volumeInUsd.value, minimizeVolume.value)
})

const rowsFit = computed<number>(() => Math.max(1, Math.floor(viewportHeight.value / ROW_HEIGHT)))

watch([symbol, exchange, step, stepPercent, compressionMode, rowsFit], () => {
  anchorTicks.value = null
})

watch(
  view,
  (v) => {
    if (v.midTicks === null) return
    const aligned = Math.round(v.midTicks / v.step) * v.step
    if ((autocenter.value && !pointerInside.value) || shiftAutocenter.value || anchorTicks.value === null) anchorTicks.value = aligned
  },
  { immediate: true },
)

interface LadderRow {
  key: string
  ticks: number
  priceText: string
  volumeText: string
  side: 'bid' | 'ask' | 'none'
  fillPercent: number
  isBest: boolean
  tier: 0 | 1 | 2
  barColor: string | null
  empty: boolean
  cumulativeText: string
  distanceText: string
}

const ladderRows = computed<LadderRow[]>(() => {
  const v = view.value
  const rawAnchor = anchorTicks.value
  if (v.tick === null || rawAnchor === null) return []
  const s = v.step
  const anchor = Math.round(rawAnchor / s) * s
  const count = rowsFit.value
  const half = Math.floor(count / 2)
  const topTicks = anchor + half * s
  const out: LadderRow[] = []
  for (let i = 0; i < count; i += 1) {
    const ticks = topTicks - i * s
    const filled = askByTicks.value.get(ticks) ?? bidByTicks.value.get(ticks)
    if (filled) {
      out.push({
        key: filled.key,
        ticks,
        priceText: filled.priceText,
        volumeText: filled.volumeText,
        side: filled.side,
        fillPercent: filled.fillPercent,
        isBest: filled.isBest,
        tier: filled.tier,
        barColor: filled.tier === 2 ? bigVolume2Color.value : filled.tier === 1 ? bigVolume1Color.value : null,
        empty: false,
        cumulativeText: filled.cumulativeText,
        distanceText: filled.distanceText,
      })
      continue
    }
    out.push({
      key: `e:${ticks}`,
      ticks,
      priceText: (ticks * v.tick).toFixed(v.decimals),
      volumeText: '',
      side: 'none',
      fillPercent: 0,
      isBest: false,
      tier: 0,
      barColor: null,
      empty: true,
      cumulativeText: '',
      distanceText: '',
    })
  }
  return out
})

const hovered = ref<{ ticks: number; side: 'ask' | 'bid' } | null>(null)

const sideForTicks = (ticks: number): 'ask' | 'bid' | null => {
  const v = view.value
  if (v.bestAskTicks !== null && ticks >= v.bestAskTicks) return 'ask'
  if (v.bestBidTicks !== null && ticks <= v.bestBidTicks) return 'bid'
  return null
}

const cumulativeTextAt = (ticks: number, side: 'ask' | 'bid'): string => {
  const v = view.value
  if (side === 'ask') {
    for (const r of v.asks) if (r.bucketTicks <= ticks) return r.cumulativeText
    return v.asks.length > 0 ? v.asks[v.asks.length - 1].cumulativeText : ''
  }
  let matched: OrderBookRow | null = null
  for (const r of v.bids) {
    if (r.bucketTicks >= ticks) matched = r
    else break
  }
  return matched ? matched.cumulativeText : ''
}

const distanceTextAt = (ticks: number, side: 'ask' | 'bid'): string => {
  const v = view.value
  if (v.tick === null) return ''
  const price = ticks * v.tick
  const reference = side === 'ask' ? v.bestAsk : v.bestBid
  if (!reference || reference <= 0) return '0.00%'
  return `${((Math.abs(price - reference) / reference) * 100).toFixed(2)}%`
}

const hoveredDistanceText = computed<string>(() =>
  hovered.value ? distanceTextAt(hovered.value.ticks, hovered.value.side) : '',
)

const hoveredCumulativeText = computed<string>(() =>
  hovered.value ? cumulativeTextAt(hovered.value.ticks, hovered.value.side) : '',
)

const bandRange = computed<{ min: number; max: number } | null>(() => {
  const h = hovered.value
  if (!h) return null
  const edge = h.side === 'ask' ? view.value.bestAskTicks : view.value.bestBidTicks
  if (edge === null) return null
  return { min: Math.min(edge, h.ticks), max: Math.max(edge, h.ticks) }
})

const inBand = (ticks: number): boolean => {
  const r = bandRange.value
  return r !== null && ticks >= r.min && ticks <= r.max
}

const onRowEnter = (row: LadderRow): void => {
  const side = sideForTicks(row.ticks)
  hovered.value = side ? { ticks: row.ticks, side } : null
}

const onLadderLeave = (): void => {
  hovered.value = null
}

const spreadText = computed<string>(() => {
  const v = view.value
  if (v.spreadPercent === null) return ''
  return `Спред: ${v.spreadPercent.toFixed(3)}%`
})

let resizeObserver: ResizeObserver | null = null

const measure = (): void => {
  const el = ladderRef.value
  if (el) viewportHeight.value = el.clientHeight
}

watch(ladderRef, (el) => {
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
  if (!el) return
  measure()
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => measure())
    resizeObserver.observe(el)
  }
})

onMounted(measure)

onBeforeUnmount(() => {
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
})

const roundNiceVolume = (n: number): number => {
  if (!Number.isFinite(n) || n <= 0) return 1
  const mag = Math.pow(10, Math.floor(Math.log10(n)) - 2)
  const rounded = Math.round(n / mag) * mag
  return rounded > 0 ? rounded : mag
}

const changeFullScale = (dir: number): void => {
  const base = fullScaleVolume.value ?? view.value.maxLevelValue
  const current = base > 0 ? base : 1
  const next = roundNiceVolume(dir > 0 ? current * 1.12 : current / 1.12)
  if (next > 0 && next !== fullScaleVolume.value) emit('update:config', { fullScaleVolume: next })
}

const onWheel = (event: WheelEvent): void => {
  if (shiftHeld.value) return
  if (zHeld.value) {
    changeFullScale(event.deltaY < 0 ? 1 : -1)
    return
  }
  if (hHeld.value) {
    changeCompression(event.deltaY < 0 ? 1 : -1)
    return
  }
  const v = view.value
  if (v.tick === null) return
  if (anchorTicks.value === null) {
    if (v.midTicks === null) return
    anchorTicks.value = Math.round(v.midTicks / v.step) * v.step
  }
  const dir = event.deltaY > 0 ? -1 : 1
  let next = anchorTicks.value + dir * PAN_ROWS_PER_NOTCH * v.step
  const highest = v.asks.length > 0
    ? v.asks[0].bucketTicks
    : v.bids.length > 0 ? v.bids[0].bucketTicks : null
  const lowest = v.bids.length > 0
    ? v.bids[v.bids.length - 1].bucketTicks
    : v.asks.length > 0 ? v.asks[v.asks.length - 1].bucketTicks : null
  if (highest !== null && next > highest) next = highest
  if (lowest !== null && next < lowest) next = lowest
  anchorTicks.value = next
}

const formatPercent = (value: number): string => `${Number(value.toPrecision(3))}`

const changeCompression = (dir: number): void => {
  if (compressionMode.value === 'percent') {
    const cur = clampedStepPercent.value
    const next = Math.max(minStepPercent.value, roundNiceVolume(dir > 0 ? cur * 1.2 : cur / 1.2))
    if (next !== cur) emit('update:config', { stepPercent: next })
    return
  }
  const next = Math.max(1, step.value + dir)
  if (next !== step.value) emit('update:config', { step: next })
}

const compressionLabel = computed<string>(() =>
  compressionMode.value === 'percent' ? `${formatPercent(clampedStepPercent.value)}%` : `×${step.value}`,
)

const COMPRESSION_MODES: readonly UiTermSegment[] = [
  { value: 'ticks', label: 'Тики' },
  { value: 'percent', label: '%' },
]

const setCompressionMode = (mode: 'ticks' | 'percent'): void => {
  if (mode === compressionMode.value) return
  const tickNum = tickSize.value ? Number(tickSize.value) : Number.NaN
  const ref = refPrice.value
  if (mode === 'percent') {
    let pct = clampedStepPercent.value
    if (ref && ref > 0 && Number.isFinite(tickNum) && tickNum > 0) {
      pct = Math.max(minStepPercent.value, (step.value * visibleHalfRows.value * tickNum / ref) * 100)
    }
    emit('update:config', { compressionMode: 'percent', stepPercent: pct })
  } else {
    emit('update:config', { compressionMode: 'ticks', step: effectiveStepTicks.value })
  }
}

const compressionEditing = ref(false)
const compressionInput = ref('')
const compressionInputRef = ref<HTMLInputElement | null>(null)

const startEditCompression = (): void => {
  compressionInput.value = compressionMode.value === 'percent'
    ? formatPercent(clampedStepPercent.value)
    : String(step.value)
  compressionEditing.value = true
  void nextTick(() => {
    compressionInputRef.value?.focus()
    compressionInputRef.value?.select()
  })
}

const commitCompression = (): void => {
  if (!compressionEditing.value) return
  compressionEditing.value = false
  const n = Number(compressionInput.value.replace(',', '.').trim())
  if (!Number.isFinite(n) || n <= 0) return
  if (compressionMode.value === 'percent') {
    emit('update:config', { stepPercent: Math.max(minStepPercent.value, n) })
  } else {
    emit('update:config', { step: Math.max(1, Math.round(n)) })
  }
}

const settingsOpen = computed<boolean>(() => orderBookSettingsOpen[props.widget.id] === true)

const closeSettings = (): void => {
  orderBookSettingsOpen[props.widget.id] = false
}

const onVolumeSettingInput = (key: string, event: Event): void => {
  const raw = (event.target as HTMLInputElement).value.replace(',', '.').trim()
  const n = Number(raw)
  emit('update:config', { [key]: raw === '' || !Number.isFinite(n) || n <= 0 ? null : n })
}

const onColorInput = (key: string, value: string): void => {
  emit('update:config', { [key]: value })
}

const onBigMultInput = (tier: 1 | 2, event: Event): void => {
  const raw = (event.target as HTMLInputElement).value.replace(',', '.').trim()
  if (tier === 1) mult1Text.value = raw
  else mult2Text.value = raw
  const n = Number(raw)
  const multKey = tier === 1 ? 'bigVolume1Mult' : 'bigVolume2Mult'
  const absKey = tier === 1 ? 'bigVolume1' : 'bigVolume2'
  if (raw === '') {
    emit('update:config', { [multKey]: null })
  } else if (Number.isFinite(n) && n > 0) {
    emit('update:config', { [multKey]: n, [absKey]: null })
  }
}

const onBigMultFocus = (tier: 1 | 2): void => {
  multFocused.value = tier
}

const onBigMultBlur = (tier: 1 | 2): void => {
  multFocused.value = 0
  const committed = tier === 1 ? bigVolume1Mult.value : bigVolume2Mult.value
  const text = committed === null ? '' : String(committed)
  if (tier === 1) mult1Text.value = text
  else mult2Text.value = text
}

const onBigAbsInput = (tier: 1 | 2, event: Event): void => {
  const raw = (event.target as HTMLInputElement).value.replace(',', '.').trim()
  const n = Number(raw)
  const multKey = tier === 1 ? 'bigVolume1Mult' : 'bigVolume2Mult'
  const absKey = tier === 1 ? 'bigVolume1' : 'bigVolume2'
  if (raw === '' || !Number.isFinite(n) || n <= 0) {
    emit('update:config', { [absKey]: null })
  } else {
    emit('update:config', { [absKey]: n, [multKey]: null })
  }
}

const toggleMinimize = (): void => {
  emit('update:config', { minimizeVolume: !minimizeVolume.value })
}

const toggleVolumeInUsd = (): void => {
  emit('update:config', { volumeInUsd: !volumeInUsd.value })
}

const toggleAutocenter = (): void => {
  emit('update:config', { autocenter: !autocenter.value })
}

const recenter = (): void => {
  const v = view.value
  if (v.midTicks === null) return
  anchorTicks.value = Math.round(v.midTicks / v.step) * v.step
}

const onDocMousedown = (event: MouseEvent): void => {
  const target = event.target as Node | null
  const shell = rootRef.value?.closest('.ws-orderbook-shell') ?? null
  isActive.value = !!(shell && target && shell.contains(target))
}

const onDocKeydown = (event: KeyboardEvent): void => {
  if (event.code === 'KeyH') {
    hHeld.value = true
    return
  }
  if (event.code === 'KeyZ') {
    zHeld.value = true
    return
  }
  if (event.key === 'Shift') {
    shiftHeld.value = true
    if (isActive.value) recenter()
  }
}

const onDocKeyup = (event: KeyboardEvent): void => {
  if (event.code === 'KeyH') hHeld.value = false
  else if (event.code === 'KeyZ') zHeld.value = false
  else if (event.key === 'Shift') shiftHeld.value = false
}

const onWinBlur = (): void => {
  shiftHeld.value = false
  hHeld.value = false
  zHeld.value = false
}

onMounted(() => {
  document.addEventListener('mousedown', onDocMousedown)
  document.addEventListener('keydown', onDocKeydown)
  document.addEventListener('keyup', onDocKeyup)
  window.addEventListener('blur', onWinBlur)
})

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onDocMousedown)
  document.removeEventListener('keydown', onDocKeydown)
  document.removeEventListener('keyup', onDocKeyup)
  window.removeEventListener('blur', onWinBlur)
  delete orderBookSettingsOpen[props.widget.id]
})

const hasCoin = computed<boolean>(() => exchange.value !== '' && symbol.value !== '')

const MARKET_LABEL: Record<ObMarket, string> = { futures: 'Фьючерсы', spot: 'Спот' }

const availableKeys = computed<ObMarketKey[]>(() =>
  baseAsset.value ? obSymbols.availableMarketKeys(baseAsset.value) : [],
)

const currentMarket = computed<ObMarket | null>(() =>
  exchange.value ? obMarketDef(exchange.value)?.market ?? null : null,
)

const sameMarketExchanges = computed(() =>
  currentMarket.value
    ? OB_MARKETS.filter((m) => m.market === currentMarket.value && availableKeys.value.includes(m.key))
    : [],
)

const fallbackExchanges = computed(() => OB_MARKETS.filter((m) => availableKeys.value.includes(m.key)))

const hintSameMarket = computed<boolean>(() => sameMarketExchanges.value.length > 0)

interface HintOption {
  key: ObMarketKey
  logo: string
  label: string
}

const hintOptions = computed<HintOption[]>(() =>
  (hintSameMarket.value ? sameMarketExchanges.value : fallbackExchanges.value).map((m) => ({
    key: m.key,
    logo: m.logo,
    label: hintSameMarket.value ? m.label : `${m.label} · ${MARKET_LABEL[m.market]}`,
  })),
)

const needsExchangeChoice = computed<boolean>(
  () =>
    baseAsset.value !== ''
    && exchange.value !== ''
    && symbol.value === ''
    && availableKeys.value.length > 0,
)

const hintTitle = computed<string>(() => {
  const m = currentMarket.value
  if (!m) return ''
  if (hintSameMarket.value) {
    const exLabel = exchange.value ? obMarketDef(exchange.value)?.label ?? '' : ''
    return `${baseAsset.value} · ${MARKET_LABEL[m]} на ${exLabel} недоступен`
  }
  return `${baseAsset.value} · ${MARKET_LABEL[m]} недоступен`
})

const onPickExchange = (key: ObMarketKey): void => {
  emit('update:config', { exchange: key })
}
</script>

<template>
  <div
    ref="rootRef"
    class="ws-orderbook"
    @mouseenter="pointerInside = true"
    @mouseleave="pointerInside = false"
  >
    <div
      v-if="needsExchangeChoice"
      class="ws-orderbook__hint"
    >
      <div class="ws-orderbook__hint-title">{{ hintTitle }}</div>
      <div class="ws-orderbook__hint-sub">Доступно на:</div>
      <div class="ws-orderbook__hint-options">
        <button
          v-for="opt in hintOptions"
          :key="opt.key"
          type="button"
          class="ws-orderbook__hint-btn"
          @click="onPickExchange(opt.key)"
        >
          <img
            :src="opt.logo"
            alt=""
            class="ws-orderbook__hint-logo"
          >
          <span>{{ opt.label }}</span>
        </button>
      </div>
    </div>
    <div
      v-else-if="!hasCoin"
      class="ws-orderbook__placeholder"
    >
      Выберите монету или свяжите виджет
    </div>
    <template v-else>
      <div class="ws-orderbook__toolbar">
        <div class="ws-orderbook__compression">
          <input
            v-if="compressionEditing"
            ref="compressionInputRef"
            v-model="compressionInput"
            type="text"
            inputmode="decimal"
            class="ws-orderbook__cmp-input"
            @keydown.enter="commitCompression"
            @blur="commitCompression"
          >
          <button
            v-else
            type="button"
            class="ws-orderbook__cmp-value"
            title="Изменить сжатие"
            @click="startEditCompression"
          >{{ compressionLabel }}</button>
        </div>
        <span class="ws-orderbook__spread">{{ spreadText }}</span>
      </div>

      <Teleport to="body">
        <Transition name="modal">
          <div
            v-if="settingsOpen"
            class="ws-orderbook-settings-backdrop"
            @click.self="closeSettings"
          >
            <div class="ws-orderbook-settings">
              <header class="ws-orderbook-settings__head">
                <h3 class="ws-orderbook-settings__title">Настройки стакана</h3>
                <button
                  type="button"
                  class="ws-orderbook-settings__close"
                  aria-label="Закрыть"
                  @click="closeSettings"
                >
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2.2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M6 18L18 6M6 6l12 12" />
                  </svg>
                </button>
              </header>
              <div class="ws-orderbook-settings__body">
          <div class="ws-orderbook__settings-row">
            <span class="ws-orderbook__settings-label">Сжатие</span>
            <UiTermSegmented
              :model-value="compressionMode"
              :options="COMPRESSION_MODES"
              variant="toggle"
              @update:model-value="setCompressionMode($event === 'percent' ? 'percent' : 'ticks')"
            />
          </div>
          <UiTermSwitch
            :model-value="volumeInUsd"
            label="Объём в $"
            variant="inline"
            @update:model-value="toggleVolumeInUsd"
          />
          <UiTermSwitch
            :model-value="minimizeVolume"
            label="Минимизировать объём"
            variant="inline"
            @update:model-value="toggleMinimize"
          />
          <UiTermSwitch
            :model-value="autocenter"
            label="Автоцентровка"
            variant="inline"
            @update:model-value="toggleAutocenter"
          />
          <div class="ws-orderbook__settings-row">
            <span class="ws-orderbook__settings-label">Полный объём шкалы</span>
            <input
              class="ws-orderbook__settings-num"
              type="number"
              inputmode="decimal"
              placeholder="авто"
              :value="fullScaleVolume ?? ''"
              @input="onVolumeSettingInput('fullScaleVolume', $event)"
            >
          </div>
          <div class="ws-orderbook__settings-row">
            <span class="ws-orderbook__settings-label">Крупный объём 1</span>
            <div class="ws-orderbook__settings-group">
              <UiTermColorInput
                class="ws-orderbook__settings-color"
                :model-value="bigVolume1Color"
                @update:model-value="onColorInput('bigVolume1Color', $event)"
              />
              <input
                class="ws-orderbook__settings-mult"
                :class="{ 'ws-orderbook__settings-input_active': bigVolume1Mult !== null }"
                type="text"
                inputmode="decimal"
                placeholder="×"
                :value="mult1Text"
                @input="onBigMultInput(1, $event)"
                @focus="onBigMultFocus(1)"
                @blur="onBigMultBlur(1)"
              >
              <input
                class="ws-orderbook__settings-num"
                :class="{ 'ws-orderbook__settings-input_active': bigVolume1Mult === null }"
                type="number"
                inputmode="decimal"
                placeholder="—"
                :value="bigVolume1AbsDisplay"
                @input="onBigAbsInput(1, $event)"
              >
            </div>
          </div>
          <div class="ws-orderbook__settings-row">
            <span class="ws-orderbook__settings-label">Крупный объём 2</span>
            <div class="ws-orderbook__settings-group">
              <UiTermColorInput
                class="ws-orderbook__settings-color"
                :model-value="bigVolume2Color"
                @update:model-value="onColorInput('bigVolume2Color', $event)"
              />
              <input
                class="ws-orderbook__settings-mult"
                :class="{ 'ws-orderbook__settings-input_active': bigVolume2Mult !== null }"
                type="text"
                inputmode="decimal"
                placeholder="×"
                :value="mult2Text"
                @input="onBigMultInput(2, $event)"
                @focus="onBigMultFocus(2)"
                @blur="onBigMultBlur(2)"
              >
              <input
                class="ws-orderbook__settings-num"
                :class="{ 'ws-orderbook__settings-input_active': bigVolume2Mult === null }"
                type="number"
                inputmode="decimal"
                placeholder="—"
                :value="bigVolume2AbsDisplay"
                @input="onBigAbsInput(2, $event)"
              >
            </div>
          </div>
              </div>
            </div>
          </div>
        </Transition>
      </Teleport>

      <div
        ref="ladderRef"
        class="ws-orderbook__ladder"
        @wheel.prevent="onWheel"
        @mouseleave="onLadderLeave"
      >
        <UiTermSpinner
          v-if="!synced"
          class="ws-orderbook__loading"
          label="Загрузка стакана…"
        />
        <template v-else>
          <div
            v-for="row in ladderRows"
            :key="row.key"
            class="ws-orderbook__row"
            :class="{
              'ws-orderbook__row_ask': row.side === 'ask',
              'ws-orderbook__row_bid': row.side === 'bid',
              'ws-orderbook__row_empty': row.empty,
              'ws-orderbook__row_best': row.isBest,
              'ws-orderbook__row_tier1': row.tier === 1,
              'ws-orderbook__row_tier2': row.tier === 2,
              'ws-orderbook__row_band': inBand(row.ticks),
              'ws-orderbook__row_hovered': hovered !== null && hovered.ticks === row.ticks,
            }"
            :style="{ height: ROW_HEIGHT + 'px', '--ob-fill': row.fillPercent + '%' }"
            @mouseenter="onRowEnter(row)"
          >
            <span
              class="ws-orderbook__bar"
              :style="row.barColor ? { background: row.barColor } : undefined"
            ></span>
            <span class="ws-orderbook__vol">{{ row.volumeText }}</span>
            <span class="ws-orderbook__mid">
              <template v-if="hovered !== null && hovered.ticks === row.ticks">
                <span class="ws-orderbook__mid-dist">{{ hoveredDistanceText }}</span>
                <span class="ws-orderbook__mid-cum">{{ hoveredCumulativeText }}</span>
              </template>
            </span>
            <span class="ws-orderbook__price">{{ row.priceText }}</span>
          </div>
        </template>
        <div
          v-if="zHeld"
          class="ws-orderbook__scale-preview"
        >Полный объём шкалы: {{ scalePreviewText }}</div>
      </div>
    </template>
  </div>
</template>

<style lang="scss">
.ws-orderbook {
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  font-size: 11px;
  user-select: none;
  -webkit-user-select: none;
}

.ws-orderbook__placeholder {
  flex: 1 1 auto;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding: 16px;
  color: var(--app-muted);
  font-size: 12px;
}

.ws-orderbook__hint {
  flex: 1 1 auto;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 16px;
  text-align: center;
}

.ws-orderbook__hint-title {
  color: var(--app-text);
  font-size: 12px;
  font-weight: 600;
}

.ws-orderbook__hint-sub {
  color: var(--app-muted);
  font-size: 11px;
}

.ws-orderbook__hint-options {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  justify-content: center;
}

.ws-orderbook__hint-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-surface);
  color: var(--app-text);
  cursor: pointer;
  font: inherit;
  font-size: 12px;
  font-weight: 600;

  &:hover {
    border-color: var(--app-accent);
    color: var(--app-accent);
  }
}

.ws-orderbook__hint-logo {
  width: 16px;
  height: 16px;
  object-fit: contain;
  display: block;
}

.ws-orderbook__toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 3px 6px;
  border-bottom: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-surface), black 4%);
  flex-shrink: 0;
}

.ws-orderbook__compression {
  display: inline-flex;
  align-items: center;
  gap: 2px;
}

.ws-orderbook__cmp-value {
  min-width: 30px;
  padding: 1px 6px;
  text-align: center;
  color: var(--app-text);
  background: transparent;
  border: 1px solid transparent;
  border-radius: var(--app-radius-sm);
  cursor: pointer;
  font: inherit;
  font-variant-numeric: tabular-nums;

  &:hover {
    border-color: var(--app-border);
    background: var(--app-surface);
  }
}

.ws-orderbook__cmp-input {
  width: 60px;
  padding: 1px 6px;
  background: var(--app-surface);
  border: 1px solid var(--app-accent);
  border-radius: var(--app-radius-sm);
  color: var(--app-text);
  font: inherit;
  font-variant-numeric: tabular-nums;
  text-align: center;

  &:focus {
    outline: none;
  }
}

.ws-orderbook__spread {
  flex: 1 1 auto;
  text-align: center;
  color: var(--app-muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ws-orderbook__icon-btn {
  width: 20px;
  height: 20px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  border-radius: var(--app-radius-sm);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;

  & > svg { width: 14px; height: 14px; display: block; }

  &:hover { color: var(--app-text); background: var(--app-surface-strong); }
}

.ws-orderbook__icon-btn_active {
  color: var(--app-accent);
}

.ws-orderbook-settings-backdrop {
  position: fixed;
  inset: 0;
  z-index: 230;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: color-mix(in srgb, var(--app-backdrop-base), transparent 30%);
  backdrop-filter: blur(2px);
}

.ws-orderbook-settings {
  width: 100%;
  max-width: 340px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: 12px;
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.5);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.ws-orderbook-settings__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
  border-bottom: 1px solid var(--app-border);
}

.ws-orderbook-settings__title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text);
}

.ws-orderbook-settings__close {
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;

  & > svg {
    width: 14px;
    height: 14px;
  }

  &:hover {
    color: var(--app-text);
    background: rgb(var(--app-overlay-rgb) / 0.06);
  }
}

.ws-orderbook-settings__body {
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  font-size: 11px;
}

.ws-orderbook__settings-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}


.ws-orderbook__settings-label {
  color: var(--app-muted);
  font-size: 11px;
}

.ws-orderbook__settings-num,
.ws-orderbook__settings-mult {
  padding: 3px 6px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  color: var(--app-text);
  font: inherit;
  font-size: 11px;
  text-align: right;
  font-variant-numeric: tabular-nums;
  appearance: textfield;
  -moz-appearance: textfield;

  &::-webkit-outer-spin-button,
  &::-webkit-inner-spin-button {
    -webkit-appearance: none;
    appearance: none;
    margin: 0;
  }

  &:focus {
    outline: none;
    border-color: var(--app-accent);
  }
}

.ws-orderbook__settings-num {
  width: 72px;
}

.ws-orderbook__settings-mult {
  width: 42px;
  text-align: center;
}

.ws-orderbook__settings-input_active {
  border-color: var(--app-accent);
}

.ws-orderbook__settings-group .ws-orderbook__settings-mult:not(.ws-orderbook__settings-input_active),
.ws-orderbook__settings-group .ws-orderbook__settings-num:not(.ws-orderbook__settings-input_active) {
  opacity: 0.45;
}

.ws-orderbook__settings-group {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.ws-orderbook__settings-color {
  --ui-term-color-input-height: 22px;
}

.ws-orderbook__ladder {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.ws-orderbook__loading {
  flex: 1 1 auto;
}

.ws-orderbook__scale-preview {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 5;
  padding: 4px 8px;
  text-align: center;
  font-size: 11px;
  font-weight: 600;
  color: var(--app-text);
  background: color-mix(in srgb, var(--app-surface-strong), transparent 8%);
  border-top: 1px solid var(--app-accent);
  pointer-events: none;
}

.ws-orderbook__row {
  position: relative;
  display: grid;
  grid-template-columns: auto 1fr auto;
  align-items: center;
  gap: 6px;
  padding: 0;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.ws-orderbook__bar {
  grid-row: 1;
  grid-column: 1 / 3;
  justify-self: start;
  align-self: stretch;
  width: var(--ob-fill, 0%);
  margin: 1px 0;
  pointer-events: none;
  z-index: 0;
}

.ws-orderbook__row_ask .ws-orderbook__bar {
  background: color-mix(in srgb, var(--app-danger), transparent 78%);
}

.ws-orderbook__row_bid .ws-orderbook__bar {
  background: color-mix(in srgb, var(--app-success), transparent 78%);
}

.ws-orderbook__row_ask.ws-orderbook__row_tier1 .ws-orderbook__bar {
  background: color-mix(in srgb, var(--app-danger), transparent 45%);
}

.ws-orderbook__row_ask.ws-orderbook__row_tier2 .ws-orderbook__bar {
  background: color-mix(in srgb, var(--app-danger), transparent 12%);
}

.ws-orderbook__row_bid.ws-orderbook__row_tier1 .ws-orderbook__bar {
  background: color-mix(in srgb, var(--app-success), transparent 45%);
}

.ws-orderbook__row_bid.ws-orderbook__row_tier2 .ws-orderbook__bar {
  background: color-mix(in srgb, var(--app-success), transparent 12%);
}

.ws-orderbook__row::after {
  content: '';
  position: absolute;
  inset: 0;
  z-index: 1;
  pointer-events: none;
  background: transparent;
}

.ws-orderbook__row_band::after {
  background: color-mix(in srgb, var(--app-text), transparent 88%);
}

.ws-orderbook__row_hovered::after {
  background: color-mix(in srgb, var(--app-text), transparent 80%);
}

.ws-orderbook__vol,
.ws-orderbook__mid,
.ws-orderbook__price {
  position: relative;
  grid-row: 1;
  z-index: 2;
}

.ws-orderbook__vol {
  grid-column: 1;
  padding-left: 8px;
  color: var(--app-text);
  overflow: hidden;
  text-overflow: ellipsis;
}

.ws-orderbook__mid {
  grid-column: 2;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  min-width: 0;
  height: 100%;
  padding: 0 4px;
}

.ws-orderbook__mid-dist {
  color: var(--app-text-strong);
  font-weight: 600;
  font-size: 10px;
}

.ws-orderbook__mid-cum {
  color: var(--app-text);
  font-weight: 600;
  font-size: 10px;
  margin-left: auto;
}

.ws-orderbook__price {
  grid-column: 3;
  padding-right: 8px;
  text-align: right;
}

.ws-orderbook__row_ask .ws-orderbook__price {
  color: color-mix(in srgb, var(--app-danger), var(--app-text) 35%);
}

.ws-orderbook__row_bid .ws-orderbook__price {
  color: color-mix(in srgb, var(--app-success), var(--app-text) 35%);
}

.ws-orderbook__row_empty .ws-orderbook__price {
  color: color-mix(in srgb, var(--app-muted), transparent 30%);
}

.ws-orderbook__row_best.ws-orderbook__row_ask {
  background: color-mix(in srgb, var(--app-danger), transparent 55%);
}

.ws-orderbook__row_best.ws-orderbook__row_bid {
  background: color-mix(in srgb, var(--app-success), transparent 55%);
}

.ws-orderbook__row_best .ws-orderbook__vol,
.ws-orderbook__row_best .ws-orderbook__price {
  color: var(--app-text);
  font-weight: 600;
}
</style>
