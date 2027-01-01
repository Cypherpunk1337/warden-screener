<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, toRef, watch } from 'vue'
import { twapPanelFilters } from '../model/twapPanelFilters'
import { apiClient } from '@/shared/api'
import type { TwapItem, TwapSliceItem, TwapStatus, UserPosition } from '@/shared/api/types'
import { useRealtimeTwaps } from '@/shared/composables/useRealtimeTwaps'
import type { TwapMarkerEntry, TwapSliceMarkerPoint } from '@/shared/ui/candles-chart/model/twapSliceMarker'

interface Props {
  coin: string
  currentPrice?: number | null
  showChartMarkers?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  currentPrice: null,
  showChartMarkers: true,
})

const emit = defineEmits<{
  entriesChange: [entries: TwapMarkerEntry[]]
  'update:filterActive': [value: boolean]
}>()

const coinRef = toRef(props, 'coin')

const { activeTwaps, recentlyClosed, slices: wsSlices, seedActiveTwaps } = useRealtimeTwaps({ coin: coinRef })

const history = ref<TwapItem[]>([])
const historyLoading = ref(false)
const historyError = ref<string | null>(null)
const selectedTwapId = ref<number | null>(null)
const sliceLoading = ref(false)
const restSlices = ref<Map<number, TwapSliceItem[]>>(new Map())
const inflightSliceLoad = new Set<number>()
const failedSliceLoad = new Set<number>()
const positions = ref<Map<string, UserPosition>>(new Map())
const inflightPositionLoad = new Set<string>()

const filterMinNotional = toRef(twapPanelFilters, 'minNotional')
const filterMaxMinutes = toRef(twapPanelFilters, 'maxMinutes')
const filterOpen = defineModel<boolean>('filterOpen', { default: false })

const filterActive = computed(() => filterMinNotional.value > 0 || filterMaxMinutes.value > 0)

watch(filterActive, (v) => emit('update:filterActive', v), { immediate: true })

const matchesFilter = (t: TwapItem): boolean => {
  if (filterMinNotional.value > 0 && t.total_ntl_at_detect < filterMinNotional.value) return false
  if (filterMaxMinutes.value > 0 && t.minutes > filterMaxMinutes.value) return false
  return true
}

const resetFilters = (): void => {
  filterMinNotional.value = 0
  filterMaxMinutes.value = 0
}


const positionKey = (user: string, coin: string): string => `${user.toLowerCase()}:${coin.toUpperCase()}`

const ensurePosition = async (user: string, coin: string, refresh = false): Promise<void> => {
  const key = positionKey(user, coin)
  if (inflightPositionLoad.has(key)) return
  if (!refresh && positions.value.has(key)) return
  inflightPositionLoad.add(key)
  try {
    const pos = await apiClient.getUserPosition(user, coin)
    const next = new Map(positions.value)
    next.set(key, pos)
    positions.value = next
  } catch {
    // ignore; UI will fall back to local PnL
  } finally {
    inflightPositionLoad.delete(key)
  }
}

const positionFor = (t: TwapItem): UserPosition | null =>
  positions.value.get(positionKey(t.user, t.coin)) ?? null

const sliceKey = (s: TwapSliceItem): string => `${s.time}:${s.px}:${s.sz}`

const ensureRestSlices = async (twapId: number): Promise<void> => {
  if (restSlices.value.has(twapId) || inflightSliceLoad.has(twapId) || failedSliceLoad.has(twapId)) return
  inflightSliceLoad.add(twapId)
  try {
    const list = await apiClient.getTwapSlices(twapId)
    const next = new Map(restSlices.value)
    next.set(twapId, list)
    restSlices.value = next
  } catch {
    failedSliceLoad.add(twapId)
    // ignore; WS slices remain
  } finally {
    inflightSliceLoad.delete(twapId)
  }
}

const mergedSlicesFor = (twapId: number): TwapSliceItem[] => {
  const rest = restSlices.value.get(twapId) ?? []
  const ws = wsSlices.value.get(twapId) ?? []
  if (rest.length === 0) return ws
  if (ws.length === 0) return rest
  const seen = new Set(rest.map(sliceKey))
  const extras: TwapSliceItem[] = []
  for (const s of ws) {
    const k = sliceKey(s)
    if (seen.has(k)) continue
    seen.add(k)
    extras.push(s)
  }
  return extras.length === 0 ? rest : [...rest, ...extras]
}

const loadActive = async (): Promise<void> => {
  try {
    const list = await apiClient.getTwaps({
      coin: props.coin,
      status: 'active',
    })
    seedActiveTwaps(list)
  } catch {
    // ignore; WS stream will fill in eventually
  }
}

const loadHistory = async (): Promise<void> => {
  historyLoading.value = true
  historyError.value = null
  try {
    history.value = await apiClient.getTwaps({
      coin: props.coin,
      status: 'finished,terminated,error',
      limit: 50,
    })
  } catch (err) {
    historyError.value = err instanceof Error ? err.message : 'Failed to load'
  } finally {
    historyLoading.value = false
  }
}

watch(coinRef, () => {
  selectedTwapId.value = null
  restSlices.value = new Map()
  failedSliceLoad.clear()
  void loadActive()
  void loadHistory()
}, { immediate: true })

watch(
  [activeTwaps, () => props.currentPrice != null, () => props.showChartMarkers],
  ([list, withPnl, showMarkers]) => {
    for (const t of list) {
      if (showMarkers) void ensureRestSlices(t.twap_id)
      if (withPnl) void ensurePosition(t.user, t.coin)
    }
  },
  { immediate: true },
)

const closedFromRealtime = computed(() => {
  const ids = new Set(history.value.map((t) => t.twap_id))
  return recentlyClosed.value.filter((t) => !ids.has(t.twap_id))
})

const allHistory = computed<TwapItem[]>(() => [...closedFromRealtime.value, ...history.value])

const filteredActive = computed<TwapItem[]>(() => activeTwaps.value.filter(matchesFilter))
const filteredHistory = computed<TwapItem[]>(() => allHistory.value.filter(matchesFilter))

const buildEntry = (t: TwapItem): TwapMarkerEntry => {
  const merged = mergedSlicesFor(t.twap_id)
  const points: TwapSliceMarkerPoint[] = merged.map((s) => ({ timeMs: s.time, price: s.px }))
  return {
    twapId: t.twap_id,
    side: t.side,
    startedAtMs: t.started_at,
    endAtMs: t.started_at + t.minutes * 60 * 1000,
    slices: points,
  }
}

const entries = computed<TwapMarkerEntry[]>(() => {
  if (!props.showChartMarkers) return []
  if (selectedTwapId.value !== null) {
    const id = selectedTwapId.value
    const found =
      activeTwaps.value.find((t) => t.twap_id === id)
      ?? allHistory.value.find((t) => t.twap_id === id)
    return found ? [buildEntry(found)] : []
  }
  return filteredActive.value.map(buildEntry)
})

watch(entries, (v) => emit('entriesChange', v), { immediate: true, deep: true })

const onSelect = async (twap: TwapItem): Promise<void> => {
  if (selectedTwapId.value === twap.twap_id) {
    selectedTwapId.value = null
    return
  }
  selectedTwapId.value = twap.twap_id
  sliceLoading.value = true
  void ensurePosition(twap.user, twap.coin, true)
  failedSliceLoad.delete(twap.twap_id)
  try {
    await ensureRestSlices(twap.twap_id)
  } finally {
    sliceLoading.value = false
  }
}

const selectedSlicesCount = computed<number>(() =>
  selectedTwapId.value === null ? 0 : mergedSlicesFor(selectedTwapId.value).length,
)

const formatProgress = (t: TwapItem): string => {
  if (t.sz <= 0) return '0%'
  const pct = (t.executed_sz / t.sz) * 100
  return `${pct.toFixed(1)}%`
}

const formatNotional = (n: number): string => {
  if (n >= 1_000_000) return `$${(n / 1_000_000).toFixed(2)}M`
  if (n >= 1_000) return `$${(n / 1_000).toFixed(1)}K`
  return `$${n.toFixed(0)}`
}

const formatUserShort = (user: string): string => `${user.slice(0, 6)}…${user.slice(-4)}`

const formatDuration = (minutes: number): string => {
  if (minutes < 60) return `${minutes}min`
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  return m === 0 ? `${h}h` : `${h}h ${m}m`
}

const nowMs = ref(Date.now())
let nowTimer: ReturnType<typeof setInterval> | null = null

onMounted(() => {
  nowTimer = setInterval(() => { nowMs.value = Date.now() }, 1000)
})

onBeforeUnmount(() => {
  if (nowTimer) clearInterval(nowTimer)
})

const formatRemainingTime = (t: TwapItem): string => {
  const endMs = t.started_at + t.minutes * 60 * 1000
  const remainingMs = Math.max(0, endMs - nowMs.value)
  if (remainingMs <= 0) return '0m'
  const totalMin = Math.floor(remainingMs / 60_000)
  if (totalMin < 60) return `${totalMin}m`
  const h = Math.floor(totalMin / 60)
  const m = totalMin % 60
  return m === 0 ? `${h}h` : `${h}h ${m}m`
}

const formatPrice = (p: number): string => {
  if (!Number.isFinite(p) || p <= 0) return '—'
  if (p >= 1000) return p.toFixed(2)
  if (p >= 1) return p.toFixed(4)
  return p.toPrecision(4)
}

const formatAvgPrice = (t: TwapItem): string => {
  if (t.executed_sz <= 0) return '—'
  return formatPrice(t.executed_ntl / t.executed_sz)
}

const formatRemainingNtl = (t: TwapItem): string => {
  const remaining = Math.max(0, t.total_ntl_at_detect - t.executed_ntl)
  return formatNotional(remaining)
}

const computeTags = (t: TwapItem): string[] => {
  const tags: string[] = []
  if (t.randomize) tags.push('RND')
  if (t.reduce_only) tags.push('REDUCE')
  if (tags.length === 0) tags.push('FIXED')
  return tags
}

const explorerUrl = (address: string): string => `https://hypurrscan.io/address/${address}`

const computeUnrealizedPnl = (t: TwapItem): number | null => {
  const pos = positionFor(t)
  if (pos && typeof pos.unrealized_pnl === 'number' && pos.has_open) return pos.unrealized_pnl
  const mid = props.currentPrice
  if (!mid || mid <= 0 || t.executed_sz <= 0) return null
  const avg = t.executed_ntl / t.executed_sz
  if (!Number.isFinite(avg) || avg <= 0) return null
  const direction = t.side === 'buy' ? 1 : -1
  return (mid - avg) * t.executed_sz * direction
}

const formatSize = (size: number, coin: string): string => {
  const abs = Math.abs(size)
  const sign = size >= 0 ? '' : '-'
  if (abs >= 1_000_000) return `${sign}${(abs / 1_000_000).toFixed(2)}M ${coin}`
  if (abs >= 1_000) return `${sign}${(abs / 1_000).toFixed(2)}K ${coin}`
  if (abs >= 1) return `${sign}${abs.toFixed(2)} ${coin}`
  return `${sign}${abs.toPrecision(4)} ${coin}`
}

const formatPnl = (value: number): string => {
  const abs = Math.abs(value)
  const sign = value >= 0 ? '+' : '−'
  if (abs >= 1_000_000) return `${sign}$${(abs / 1_000_000).toFixed(2)}M`
  if (abs >= 1_000) return `${sign}$${(abs / 1_000).toFixed(1)}K`
  return `${sign}$${abs.toFixed(0)}`
}

const statusLabel: Record<TwapStatus, string> = {
  activated: 'active',
  finished: 'finished',
  terminated: 'terminated',
  error: 'error',
}
</script>

<template>
  <div class="twap-panel">
    <div
      v-if="filterOpen"
      class="twap-panel__filter-form"
    >
      <label class="twap-panel__filter-field">
        <span>Объём от, $</span>
        <input
          v-model.number="filterMinNotional"
          type="number"
          min="0"
          step="1000"
          placeholder="0"
          inputmode="numeric"
        >
      </label>
      <label class="twap-panel__filter-field">
        <span>Длительность до, мин</span>
        <input
          v-model.number="filterMaxMinutes"
          type="number"
          min="0"
          step="1"
          placeholder="0"
          inputmode="numeric"
        >
      </label>
      <button
        type="button"
        class="twap-panel__filter-reset"
        :disabled="!filterActive"
        @click="resetFilters"
      >
        Сбросить
      </button>
    </div>

    <section class="twap-panel__section twap-panel__section_split">
      <div class="twap-panel__section-head">
        Активные
        <span class="twap-panel__section-count">{{ filteredActive.length }}</span>
      </div>
      <div
        v-if="filteredActive.length === 0"
        class="twap-panel__empty"
      >
        {{ activeTwaps.length === 0 ? "Нет активных TWAP'ов" : 'Нет активных под фильтр' }}
      </div>
      <ul
        v-else
        class="twap-panel__list custom-scrollbar"
      >
        <li
          v-for="t in filteredActive"
          :key="`active-${t.twap_id}-${t.hash}`"
          class="twap-panel__item"
          :class="{
            'twap-panel__item_active': selectedTwapId === t.twap_id,
            'twap-panel__item_buy': t.side === 'buy',
            'twap-panel__item_sell': t.side === 'sell',
          }"
          @click="onSelect(t)"
        >
          <div class="twap-panel__row">
            <span class="twap-panel__side">{{ t.side === 'buy' ? 'BUY' : 'SELL' }}</span>
            <span class="twap-panel__amount">{{ t.sz.toFixed(2) }} {{ t.coin }}</span>
            <span class="twap-panel__notional">{{ formatNotional(t.total_ntl_at_detect) }}</span>
          </div>
          <div class="twap-panel__row twap-panel__row_meta">
            <a
              class="twap-panel__user-link"
              :href="explorerUrl(t.user)"
              target="_blank"
              rel="noopener noreferrer"
              @click.stop
            >{{ formatUserShort(t.user) }}</a>
            <span>{{ formatDuration(t.minutes) }}</span>
            <span class="twap-panel__progress">{{ formatProgress(t) }}</span>
          </div>
          <div class="twap-panel__tags">
            <span
              v-for="tag in computeTags(t)"
              :key="tag"
              class="twap-panel__tag"
            >{{ tag }}</span>
          </div>
          <div class="twap-panel__bar">
            <div
              class="twap-panel__bar-fill"
              :style="{ width: `${Math.min(100, (t.executed_sz / Math.max(t.sz, 1)) * 100)}%` }"
            />
          </div>
          <div class="twap-panel__row twap-panel__row_meta">
            <span>осталось {{ formatRemainingTime(t) }}</span>
            <span>avg {{ formatAvgPrice(t) }}</span>
            <span>{{ formatRemainingNtl(t) }} осталось</span>
          </div>
          <div
            v-if="computeUnrealizedPnl(t) !== null"
            class="twap-panel__row twap-panel__row_meta"
          >
            <span
              class="twap-panel__pnl"
              :class="(computeUnrealizedPnl(t) ?? 0) >= 0 ? 'twap-panel__pnl_pos' : 'twap-panel__pnl_neg'"
            >PnL {{ formatPnl(computeUnrealizedPnl(t) ?? 0) }}</span>
          </div>
        </li>
      </ul>
    </section>

    <section class="twap-panel__section twap-panel__section_split">
      <div class="twap-panel__section-head">
        История
        <button
          type="button"
          class="twap-panel__refresh"
          :disabled="historyLoading"
          @click="void loadHistory()"
        >
          {{ historyLoading ? '…' : '↻' }}
        </button>
      </div>
      <div v-if="historyError" class="twap-panel__empty twap-panel__empty_error">
        {{ historyError }}
      </div>
      <div v-else-if="filteredHistory.length === 0 && !historyLoading" class="twap-panel__empty">
        {{ allHistory.length === 0 ? 'Пусто' : 'Нет истории под фильтр' }}
      </div>
      <ul v-else class="twap-panel__list custom-scrollbar">
        <li
          v-for="t in filteredHistory"
          :key="`history-${t.twap_id}`"
          class="twap-panel__item twap-panel__item_history"
          :class="{
            'twap-panel__item_active': selectedTwapId === t.twap_id,
            'twap-panel__item_buy': t.side === 'buy',
            'twap-panel__item_sell': t.side === 'sell',
          }"
          @click="onSelect(t)"
        >
          <div class="twap-panel__row">
            <span class="twap-panel__side">{{ t.side === 'buy' ? 'BUY' : 'SELL' }}</span>
            <span class="twap-panel__amount">{{ t.sz.toFixed(2) }} {{ t.coin }}</span>
            <span class="twap-panel__status" :class="`twap-panel__status_${t.status}`">
              {{ statusLabel[t.status] }}
            </span>
          </div>
          <div class="twap-panel__row twap-panel__row_meta">
            <a
              class="twap-panel__user-link"
              :href="explorerUrl(t.user)"
              target="_blank"
              rel="noopener noreferrer"
              @click.stop
            >{{ formatUserShort(t.user) }}</a>
            <span>{{ formatProgress(t) }}</span>
            <span>{{ formatNotional(t.executed_ntl) }}</span>
          </div>
          <div class="twap-panel__tags">
            <span
              v-for="tag in computeTags(t)"
              :key="tag"
              class="twap-panel__tag"
            >{{ tag }}</span>
          </div>
          <div
            v-if="positionFor(t)"
            class="twap-panel__row twap-panel__row_meta"
          >
            <template v-if="positionFor(t)?.has_open">
              <span>open {{ formatSize(positionFor(t)?.size ?? 0, t.coin) }}</span>
              <span
                v-if="typeof positionFor(t)?.unrealized_pnl === 'number'"
                class="twap-panel__pnl"
                :class="(positionFor(t)?.unrealized_pnl ?? 0) >= 0 ? 'twap-panel__pnl_pos' : 'twap-panel__pnl_neg'"
              >PnL {{ formatPnl(positionFor(t)?.unrealized_pnl ?? 0) }}</span>
            </template>
            <span v-else class="twap-panel__pnl_neutral">closed</span>
          </div>
        </li>
      </ul>
      <div v-if="sliceLoading" class="twap-panel__hint">Загружаем slice fills…</div>
      <div v-else-if="selectedTwapId !== null" class="twap-panel__hint">
        Slice fills: {{ selectedSlicesCount }}
      </div>
    </section>
  </div>
</template>

<style lang="scss">
.twap-panel {
  display: flex;
  flex-direction: column;
  flex: 1 1 auto;
  min-height: 0;
  background: transparent;
  font-size: 12px;
  overflow: hidden;
}

.twap-panel__section {
  display: flex;
  flex-direction: column;
  border-bottom: 1px solid var(--app-border);
  flex: 1 1 auto;
  min-height: 0;

  &:last-child { border-bottom: none; }
}

.twap-panel__section_split {
  flex: 1 1 0;
  min-height: 0;
}

.twap-panel__section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 9px 12px;
  border-top: 1px solid var(--app-border);
  border-bottom: 1px solid var(--app-border);
  font-size: 11px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.1em;
  color: var(--app-text);
  background: color-mix(in srgb, var(--app-surface), black 18%);
  flex-shrink: 0;
}

.twap-panel__section:first-child .twap-panel__section-head {
  border-top: 0;
}

.twap-panel__section-count {
  background: var(--app-accent);
  color: #fff;
  border-radius: 9px;
  padding: 1px 7px;
  font-weight: 600;
  font-size: 10px;
}

.twap-panel__refresh {
  background: transparent;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  color: var(--app-muted);
  cursor: pointer;
  padding: 0 6px;
  height: 18px;
  font-size: 12px;
}

.twap-panel__list {
  list-style: none;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  flex: 1 1 auto;
  min-height: 0;
}

.twap-panel__empty {
  padding: 14px 10px;
  text-align: center;
  color: var(--app-muted);
}

.twap-panel__empty_error { color: var(--app-danger); }

.twap-panel__item {
  padding: 8px 10px;
  border-bottom: 1px solid var(--app-border);
  cursor: pointer;
  user-select: none;

  &:hover { background: color-mix(in srgb, var(--app-accent), transparent 92%); }
}

.twap-panel__item_active {
  background: color-mix(in srgb, var(--app-accent), transparent 80%);
  &:hover { background: color-mix(in srgb, var(--app-accent), transparent 75%); }
}

.twap-panel__row {
  display: flex;
  justify-content: space-between;
  gap: 6px;
  align-items: center;
}

.twap-panel__row_meta {
  margin-top: 4px;
  color: var(--app-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.twap-panel__side {
  font-weight: 600;
  letter-spacing: 0.04em;
  font-size: 11px;
}

.twap-panel__item_buy .twap-panel__side { color: var(--app-success); }
.twap-panel__item_sell .twap-panel__side { color: var(--app-danger); }

.twap-panel__amount {
  font-variant-numeric: tabular-nums;
  color: var(--app-text);
}

.twap-panel__notional {
  font-variant-numeric: tabular-nums;
  color: var(--app-muted);
}

.twap-panel__progress {
  font-weight: 600;
  color: var(--app-text);
}

.twap-panel__bar {
  margin-top: 5px;
  height: 3px;
  background: var(--app-border);
  border-radius: 2px;
  overflow: hidden;
}

.twap-panel__bar-fill {
  height: 100%;
  background: var(--app-accent);
}

.twap-panel__item_buy .twap-panel__bar-fill { background: var(--app-success); }
.twap-panel__item_sell .twap-panel__bar-fill { background: var(--app-danger); }

.twap-panel__user-link {
  color: var(--app-muted);
  text-decoration: none;
  border-bottom: 1px dotted color-mix(in srgb, var(--app-muted), transparent 50%);

  &:hover {
    color: var(--app-text);
    border-bottom-color: var(--app-text);
  }
}

.twap-panel__tags {
  display: flex;
  gap: 4px;
  margin-top: 4px;
  flex-wrap: wrap;
}

.twap-panel__tag {
  padding: 1px 5px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.06em;
  color: var(--app-muted);
  background: color-mix(in srgb, var(--app-surface), black 10%);
  text-transform: uppercase;
}

.twap-panel__pnl {
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.twap-panel__pnl_pos { color: var(--app-success); }
.twap-panel__pnl_neg { color: var(--app-danger); }
.twap-panel__pnl_neutral { color: var(--app-muted); }

.twap-panel__status {
  text-transform: uppercase;
  font-size: 10px;
  letter-spacing: 0.05em;
  padding: 1px 5px;
  border-radius: var(--app-radius-sm);
}

.twap-panel__status_finished {
  background: color-mix(in srgb, var(--app-success), transparent 70%);
  color: var(--app-success);
}

.twap-panel__status_terminated {
  background: color-mix(in srgb, #f59e0b, transparent 70%);
  color: #f59e0b;
}

.twap-panel__status_error {
  background: color-mix(in srgb, var(--app-danger), transparent 70%);
  color: var(--app-danger);
}

.twap-panel__hint {
  padding: 6px 10px;
  font-size: 11px;
  color: var(--app-muted);
  border-top: 1px solid var(--app-border);
  flex-shrink: 0;
}

.twap-panel__filter-form {
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: 8px;
  align-items: end;
  padding: 10px 10px 12px;
  border-bottom: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-surface), black 6%);
  flex-shrink: 0;
}

.twap-panel__filter-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;

  span {
    color: var(--app-muted);
    font-size: 10px;
    font-weight: 500;
    letter-spacing: 0.04em;
    text-transform: uppercase;
  }

  input {
    width: 100%;
    height: 26px;
    padding: 0 8px;
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface);
    color: var(--app-text);
    font-family: inherit;
    font-size: 12px;
    outline: none;
    transition: border-color 140ms ease;

    &::placeholder {
      color: var(--app-muted);
    }

    &:focus {
      border-color: var(--app-accent);
    }
  }
}

.twap-panel__filter-reset {
  height: 26px;
  padding: 0 10px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-muted);
  font-family: inherit;
  font-size: 11px;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
  transition: color 140ms ease, border-color 140ms ease;

  &:hover:not(:disabled) {
    color: var(--app-text);
    border-color: var(--app-text);
  }

  &:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
}
</style>
