<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { apiClient } from '@/shared/api'
import { UiTermSegmented } from '@/shared/ui/terminal'
import type { UiTermSegment } from '@/shared/ui/terminal'
import { useRealtimeTwaps } from '@/shared/composables/useRealtimeTwaps'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import type { TwapItem } from '@/shared/api/types'
import { useRealtimeTwapNotifications } from '../model/useRealtimeTwapNotifications'
import { useCoinActionMenu } from '../model/useCoinActionMenu'
import { formatVolumeShort } from '../model/format'
import type { WidgetInstance } from '../model/useWorkspaces'
import type { DensityOpenPayload } from '../model/density/workspaceContext'
import AppCoinActionMenu from './AppCoinActionMenu.vue'

type TwapTab = 'active' | 'feed'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  'update:config': [patch: Record<string, unknown>]
  'open-chart': [payload: DensityOpenPayload]
  'open-tigertrade': [payload: DensityOpenPayload]
  'open-vataga': [payload: DensityOpenPayload]
}>()

const { findSymbolByBaseAsset } = useSymbolsData()
const { menu, openMenu, closeMenu } = useCoinActionMenu()

const buildPayload = (coin: string): DensityOpenPayload => ({
  baseAsset: coin,
  sourceExchange: 'binance',
  sourceMarketType: 'futures',
  sourceSymbol: findSymbolByBaseAsset('binance_futures', coin) ?? '',
})

const onRowClick = (event: MouseEvent, coin: string): void => {
  openMenu(event, buildPayload(coin))
}

const activeTab = computed<TwapTab>(() => {
  const t = props.widget.config?.twapTab
  return t === 'feed' ? 'feed' : 'active'
})

const TWAP_TABS: readonly UiTermSegment[] = [
  { value: 'active', label: 'Активные' },
  { value: 'feed', label: 'Лента' },
]

const setTab = (tab: TwapTab): void => {
  emit('update:config', { twapTab: tab })
}

const filterMinNotional = computed<number>(() => {
  const v = props.widget.config?.twapMinNotional
  return typeof v === 'number' && Number.isFinite(v) && v >= 0 ? v : 0
})

const filterMaxMinutes = computed<number>(() => {
  const v = props.widget.config?.twapMaxMinutes
  return typeof v === 'number' && Number.isFinite(v) && v >= 0 ? v : 0
})

const matchesFilter = (t: TwapItem): boolean => {
  if (filterMinNotional.value > 0 && t.total_ntl_at_detect < filterMinNotional.value) return false
  if (filterMaxMinutes.value > 0 && t.minutes > filterMaxMinutes.value) return false
  return true
}

const { activeTwaps, seedActiveTwaps } = useRealtimeTwaps({ dropClosed: true })
const { notifications } = useRealtimeTwapNotifications()

const loadActive = async (): Promise<void> => {
  try {
    const list = await apiClient.getTwaps({ status: 'active' })
    seedActiveTwaps(list)
  } catch {
    // ignore — WS-стрим дозаполнит
  }
}

const filteredActive = computed<TwapItem[]>(() => activeTwaps.value.filter(matchesFilter))

const filteredNotifications = computed(() =>
  notifications.value.filter((n) => {
    if (filterMinNotional.value > 0 && n.totalNtl < filterMinNotional.value) return false
    if (filterMaxMinutes.value > 0 && n.minutes > filterMaxMinutes.value) return false
    return true
  }),
)

const nowMs = ref(Date.now())
let nowTimer: ReturnType<typeof setInterval> | null = null
onMounted(() => {
  void loadActive()
  nowTimer = setInterval(() => { nowMs.value = Date.now() }, 1000)
})
onBeforeUnmount(() => {
  if (nowTimer) clearInterval(nowTimer)
})

const formatNtl = (value: number): string => `$${formatVolumeShort(value)}`

const formatUserShort = (user: string): string =>
  user.length > 12 ? `${user.slice(0, 6)}…${user.slice(-4)}` : user

const explorerUrl = (address: string): string => `https://hypurrscan.io/address/${address}`

const formatDuration = (minutes: number): string => {
  if (minutes < 60) return `${minutes}м`
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  return m === 0 ? `${h}ч` : `${h}ч ${m}м`
}

const formatRemainingTime = (t: TwapItem): string => {
  const endMs = t.started_at + t.minutes * 60 * 1000
  const remainingMs = Math.max(0, endMs - nowMs.value)
  if (remainingMs <= 0) return '0м'
  const totalMin = Math.floor(remainingMs / 60_000)
  if (totalMin < 60) return `${totalMin}м`
  const h = Math.floor(totalMin / 60)
  const m = totalMin % 60
  return m === 0 ? `${h}ч` : `${h}ч ${m}м`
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

const formatRemainingNtl = (t: TwapItem): string =>
  formatNtl(Math.max(0, t.total_ntl_at_detect - t.executed_ntl))

const computeTags = (t: TwapItem): string[] => {
  const tags: string[] = []
  if (t.randomize) tags.push('RND')
  if (t.reduce_only) tags.push('REDUCE')
  if (tags.length === 0) tags.push('FIXED')
  return tags
}

const progressPercent = (executed: number, total: number): number => {
  if (total <= 0) return 0
  return Math.min(100, Math.max(0, (executed / total) * 100))
}

const formatTimeAgo = (ms: number): string => {
  const diff = Math.max(0, nowMs.value - ms)
  const sec = Math.floor(diff / 1000)
  if (sec < 60) return `${sec}с`
  const min = Math.floor(sec / 60)
  if (min < 60) return `${min}м`
  return `${Math.floor(min / 60)}ч`
}

const kindLabel = (kind: string): string => {
  switch (kind) {
    case 'started': return 'начат'
    case 'milestone': return 'пройдено'
    case 'finished': return 'завершён'
    case 'terminated': return 'прерван'
    default: return kind
  }
}
</script>

<template>
  <div class="ws-twap-all-view">
    <UiTermSegmented
      class="ws-twap-all-view__tabs"
      variant="underline"
      block
      :model-value="activeTab"
      :options="TWAP_TABS"
      @update:model-value="setTab($event === 'feed' ? 'feed' : 'active')"
    />

    <div class="ws-twap-all-view__body custom-scrollbar">
      <template v-if="activeTab === 'active'">
        <div
          v-if="filteredActive.length === 0"
          class="ws-twap-all-view__empty"
        >Нет активных TWAP</div>
        <div
          v-for="t in filteredActive"
          :key="t.twap_id || t.hash"
          class="ws-twap-all-view__row ws-twap-all-view__row_clickable"
          @click.stop="onRowClick($event, t.coin)"
        >
          <div class="ws-twap-all-view__row-top">
            <span
              class="ws-twap-all-view__side"
              :class="t.side === 'buy' ? 'ws-twap-all-view__side_buy' : 'ws-twap-all-view__side_sell'"
            >{{ t.side === 'buy' ? 'BUY' : 'SELL' }}</span>
            <span class="ws-twap-all-view__coin">{{ t.coin }}</span>
            <span class="ws-twap-all-view__ntl">{{ formatNtl(t.total_ntl_at_detect) }}</span>
          </div>
          <div class="ws-twap-all-view__row-sub">
            <a
              class="ws-twap-all-view__user"
              :href="explorerUrl(t.user)"
              target="_blank"
              rel="noopener noreferrer"
              @mousedown.stop
              @click.stop
            >{{ formatUserShort(t.user) }}</a>
            <span class="ws-twap-all-view__dot">·</span>
            <span>{{ formatDuration(t.minutes) }}</span>
            <span
              v-for="tag in computeTags(t)"
              :key="tag"
              class="ws-twap-all-view__tag"
            >{{ tag }}</span>
          </div>
          <div class="ws-twap-all-view__bar">
            <div
              class="ws-twap-all-view__bar-fill"
              :class="t.side === 'buy' ? 'ws-twap-all-view__bar-fill_buy' : 'ws-twap-all-view__bar-fill_sell'"
              :style="{ width: `${progressPercent(t.executed_sz, t.sz)}%` }"
            ></div>
          </div>
          <div class="ws-twap-all-view__row-meta">
            <span>ост: {{ formatRemainingTime(t) }}</span>
            <span>avg: {{ formatAvgPrice(t) }}</span>
            <span>ост: {{ formatRemainingNtl(t) }}</span>
            <span>{{ progressPercent(t.executed_sz, t.sz).toFixed(0) }}%</span>
          </div>
        </div>
      </template>

      <template v-else>
        <div
          v-if="filteredNotifications.length === 0"
          class="ws-twap-all-view__empty"
        >Лента пуста</div>
        <div
          v-for="n in filteredNotifications"
          :key="n.id"
          class="ws-twap-all-view__row ws-twap-all-view__row_clickable"
          @click.stop="onRowClick($event, n.baseAsset)"
        >
          <div class="ws-twap-all-view__row-top">
            <span
              class="ws-twap-all-view__side"
              :class="n.side === 'buy' ? 'ws-twap-all-view__side_buy' : 'ws-twap-all-view__side_sell'"
            >{{ n.side === 'buy' ? 'BUY' : 'SELL' }}</span>
            <span class="ws-twap-all-view__coin">{{ n.baseAsset }}</span>
            <span class="ws-twap-all-view__kind">{{ kindLabel(n.kind) }}</span>
            <span
              v-if="n.milestone !== null"
              class="ws-twap-all-view__milestone"
            >{{ n.milestone }}%</span>
            <span class="ws-twap-all-view__ntl">{{ formatNtl(n.totalNtl) }}</span>
            <span class="ws-twap-all-view__time">{{ formatTimeAgo(n.receivedAt) }}</span>
          </div>
        </div>
      </template>
    </div>

    <AppCoinActionMenu
      v-if="menu"
      :x="menu.x"
      :y="menu.y"
      :payload="menu.payload"
      @open-chart="emit('open-chart', $event)"
      @open-tigertrade="emit('open-tigertrade', $event)"
      @open-vataga="emit('open-vataga', $event)"
      @close="closeMenu"
    />
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-twap-all-view {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  & .ws-twap-all-view__tabs {
    --ui-term-segmented-gap: 0;
    --ui-term-segmented-padding: 7px 8px;
    --ui-term-segmented-font-size: 12px;
    --ui-term-segmented-font-weight: 600;
    --ui-term-segmented-color-active: var(--app-accent);
    flex-shrink: 0;
    border-bottom: 1px solid var(--grid-separator-color);
  }

  & .ws-twap-all-view__body {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 4px 0;
  }

  & .ws-twap-all-view__empty {
    padding: 24px;
    text-align: center;
    color: var(--app-muted);
    font-size: 12px;
  }

  & .ws-twap-all-view__row {
    padding: 7px 10px;
    border-bottom: 1px solid color-mix(in srgb, var(--grid-separator-color), transparent 60%);
  }

  & .ws-twap-all-view__row_clickable {
    cursor: pointer;

    &:hover {
      background: color-mix(in srgb, var(--app-text), transparent 94%);
    }
  }

  & .ws-twap-all-view__row-top {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
  }

  & .ws-twap-all-view__side {
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.04em;
  }

  & .ws-twap-all-view__side_buy {
    color: var(--app-positive, #10b981);
  }

  & .ws-twap-all-view__side_sell {
    color: var(--app-negative, #ef4444);
  }

  & .ws-twap-all-view__coin {
    font-weight: 600;
    color: var(--app-text);
  }

  & .ws-twap-all-view__kind {
    font-size: 11px;
    color: var(--app-muted);
  }

  & .ws-twap-all-view__milestone {
    font-size: 11px;
    color: var(--app-accent);
    font-variant-numeric: tabular-nums;
  }

  & .ws-twap-all-view__ntl {
    margin-left: auto;
    font-variant-numeric: tabular-nums;
    color: var(--app-text);
  }

  & .ws-twap-all-view__time {
    font-size: 11px;
    color: var(--app-muted);
    min-width: 28px;
    text-align: right;
  }

  & .ws-twap-all-view__row-sub {
    display: flex;
    align-items: center;
    gap: 5px;
    margin-top: 4px;
    font-size: 11px;
    color: var(--app-muted);
    font-variant-numeric: tabular-nums;
  }

  & .ws-twap-all-view__user {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    color: var(--app-muted);
    text-decoration: none;
    cursor: pointer;

    &:hover {
      color: var(--app-accent);
      text-decoration: underline;
    }
  }

  & .ws-twap-all-view__dot {
    opacity: 0.5;
  }

  & .ws-twap-all-view__tag {
    padding: 1px 5px;
    border-radius: 4px;
    background: rgb(var(--app-overlay-rgb) / 0.08);
    font-size: 9px;
    font-weight: 600;
    letter-spacing: 0.03em;
    color: var(--app-muted);
  }

  & .ws-twap-all-view__bar {
    margin-top: 5px;
    height: 4px;
    border-radius: 2px;
    background: rgb(var(--app-overlay-rgb) / 0.08);
    overflow: hidden;
  }

  & .ws-twap-all-view__bar-fill {
    height: 100%;
    border-radius: 2px;
  }

  & .ws-twap-all-view__bar-fill_buy {
    background: var(--app-positive, #10b981);
  }

  & .ws-twap-all-view__bar-fill_sell {
    background: var(--app-negative, #ef4444);
  }

  & .ws-twap-all-view__row-meta {
    display: flex;
    justify-content: space-between;
    gap: 8px;
    margin-top: 5px;
    font-size: 11px;
    color: var(--app-muted);
    font-variant-numeric: tabular-nums;
  }
}
</style>
