<script setup lang="ts">
import { computed } from 'vue'
import type { AlertNotification } from '@/shared/composables/useRealtimeAlerts'
import type { CustomAlertNotification } from '@/shared/composables/useRealtimeCustomAlerts'
import type { BigTradeNotification } from '@/shared/composables/useRealtimeBigTrades'
import type { ImpulseNotification } from '@/shared/composables/useRealtimeImpulses'
import type { UptickNotification } from '@/shared/composables/useRealtimeUpticks'
import { getDensityMarketTypeLabel } from '@/shared/density'
import { DENSITY_EXCHANGES } from '../model/density/exchanges'
import { formatCustomAlertDetails, formatNotificationVolume } from '../model/notificationFormat'
import type { DensityNotification, DensitySignalNotification } from '../model/useRealtimeDensityNotifications'
import type { TwapNotification } from '../model/useRealtimeTwapNotifications'

const props = defineProps<{
  impulseNotifications: ImpulseNotification[]
  bigTradeNotifications: BigTradeNotification[]
  densityNotifications: DensityNotification[]
  densitySignalNotifications: DensitySignalNotification[]
  twapNotifications: TwapNotification[]
  alertNotifications: AlertNotification[]
  customAlertNotifications: CustomAlertNotification[]
  uptickNotifications: UptickNotification[]
}>()

const emit = defineEmits<{
  dismissImpulse: [id: string]
  dismissBigTrade: [id: string]
  dismissDensity: [id: string]
  dismissDensitySignal: [id: string]
  dismissTwap: [id: string]
  dismissAlert: [id: string]
  dismissCustomAlert: [id: string]
  dismissUptick: [id: string]
  dismissAll: []
  selectSymbol: [symbol: string, exchange: string, marketType: string]
  selectBaseAsset: [baseAsset: string]
}>()

type MergedItem =
  | { kind: 'impulse'; data: ImpulseNotification }
  | { kind: 'density'; data: DensityNotification }
  | { kind: 'density-signal'; data: DensitySignalNotification }
  | { kind: 'twap'; data: TwapNotification }
  | { kind: 'alert'; data: AlertNotification }
  | { kind: 'custom-alert'; data: CustomAlertNotification }
  | { kind: 'uptick'; data: UptickNotification }
  | { kind: 'bigtrade'; data: BigTradeNotification }

const exchangeLogoIndex = new Map<string, string>()
for (const ex of DENSITY_EXCHANGES) {
  exchangeLogoIndex.set(ex.id, ex.logo)
}

const ALERT_COLOR = 'rgb(245, 158, 11)'
const CUSTOM_ALERT_COLOR = 'rgb(129, 140, 248)'

const queue = computed((): MergedItem[] => {
  const items: MergedItem[] = [
    ...props.impulseNotifications.map((data): MergedItem => ({ kind: 'impulse', data })),
    ...props.densityNotifications.map((data): MergedItem => ({ kind: 'density', data })),
    ...props.densitySignalNotifications.map((data): MergedItem => ({ kind: 'density-signal', data })),
    ...props.twapNotifications.map((data): MergedItem => ({ kind: 'twap', data })),
    ...props.alertNotifications.map((data): MergedItem => ({ kind: 'alert', data })),
    ...props.customAlertNotifications.map((data): MergedItem => ({ kind: 'custom-alert', data })),
    ...props.uptickNotifications.map((data): MergedItem => ({ kind: 'uptick', data })),
    ...props.bigTradeNotifications.map((data): MergedItem => ({ kind: 'bigtrade', data })),
  ]
  items.sort((a, b) => b.data.receivedAt - a.data.receivedAt)
  return items
})

const current = computed((): MergedItem | null => queue.value[0] ?? null)

const pendingCount = computed((): number => Math.max(0, queue.value.length - 1))

const getDescription = (item: MergedItem): string => {
  if (item.kind === 'density') {
    if (item.data.cluster) {
      if (item.data.tier === 'tier_2') return 'Новый крупный завал'
      if (item.data.tier === 'tier_1') return 'Новый средний завал'
      return 'Новый малый завал'
    }
    if (item.data.mode === 'legacy') {
      if (item.data.tier === 'tier_2') return 'Новая Большая плотность'
      if (item.data.tier === 'tier_1') return 'Новая Средняя плотность'
      return 'Новая Базовая плотность'
    }
    if (item.data.tier === 'tier_2') return 'Новая крупная плотность'
    if (item.data.tier === 'tier_1') return 'Новая средняя плотность'
    return 'Новая малая плотность'
  }
  if (item.kind === 'density-signal') {
    if (item.data.cluster) {
      const clusterSize = item.data.tier === 'tier_2' ? 'крупному' : item.data.tier === 'tier_1' ? 'среднему' : 'малому'
      return `Подход к ${clusterSize} завалу`
    }
    const size = item.data.mode === 'legacy'
      ? (item.data.tier === 'tier_2' ? 'Большой' : item.data.tier === 'tier_1' ? 'Средней' : 'Базовой')
      : (item.data.tier === 'tier_2' ? 'крупной' : item.data.tier === 'tier_1' ? 'средней' : 'малой')
    return item.data.kind === 'approach' ? `Подход к ${size} плотности` : `Разъедание ${size} плотности`
  }
  if (item.kind === 'alert') {
    if (item.data.direction) {
      const arrow = item.data.direction === 'cross_up' ? '↗' : '↘'
      return `Пересечение трендовой ${arrow}`
    }
    return 'Ценовой алерт сработал'
  }
  if (item.kind === 'custom-alert') {
    if (item.data.mutedLimit !== null) {
      return `Правило приостановлено: больше ${item.data.mutedLimit} срабатываний за час`
    }
    return item.data.name
  }
  if (item.kind === 'twap') {
    if (item.data.kind === 'milestone' && item.data.milestone !== null) {
      return `TWAP · пройдено ${item.data.milestone}%`
    }
    if (item.data.kind === 'finished') return 'TWAP завершён'
    if (item.data.kind === 'terminated') return 'TWAP прерван'
    return 'Запущен TWAP'
  }
  if (item.kind === 'uptick') {
    return 'Аптик'
  }
  if (item.kind === 'bigtrade') {
    return item.data.side === 'buy' ? 'Участник покупает' : 'Участник продаёт'
  }
  if (item.data.kind === 'aggtrade') return 'Импульс 1сек'
  if (item.data.interval === '1m') return 'Импульс свечей 1m'
  return 'Импульс свечей 5m'
}

const getExchangeLogo = (item: MergedItem): string => {
  if (item.kind === 'density' || item.kind === 'density-signal') return item.data.exchangeLogo
  if (item.kind === 'twap') return ''
  return exchangeLogoIndex.get(item.data.exchange) ?? ''
}

const getMarketTypeLabel = (item: MergedItem): string => {
  if (item.kind === 'density' || item.kind === 'density-signal') return item.data.marketTypeLabel
  if (item.kind === 'alert' || item.kind === 'custom-alert') return getDensityMarketTypeLabel(item.data.market)
  if (item.kind === 'twap') return 'HL'
  return getDensityMarketTypeLabel(item.data.marketType)
}

const getCategoryColor = (item: MergedItem): string => {
  if (item.kind === 'density') return item.data.tierColor
  if (item.kind === 'density-signal') return item.data.color
  if (item.kind === 'alert') return ALERT_COLOR
  if (item.kind === 'custom-alert') return CUSTOM_ALERT_COLOR
  if (item.kind === 'twap') return item.data.side === 'buy' ? 'rgb(34, 197, 94)' : 'rgb(239, 68, 68)'
  if (item.kind === 'uptick') return item.data.direction === 'up' ? 'rgb(34, 197, 94)' : 'rgb(239, 68, 68)'
  if (item.kind === 'bigtrade') return item.data.side === 'buy' ? 'rgb(34, 197, 94)' : 'rgb(239, 68, 68)'
  return item.data.direction === 'long' ? 'rgb(34, 197, 94)' : 'rgb(239, 68, 68)'
}

const dismiss = (item: MergedItem): void => {
  if (item.kind === 'bigtrade') emit('dismissBigTrade', item.data.id)
  else if (item.kind === 'impulse') emit('dismissImpulse', item.data.id)
  else if (item.kind === 'density') emit('dismissDensity', item.data.id)
  else if (item.kind === 'density-signal') emit('dismissDensitySignal', item.data.id)
  else if (item.kind === 'twap') emit('dismissTwap', item.data.id)
  else if (item.kind === 'custom-alert') emit('dismissCustomAlert', item.data.id)
  else if (item.kind === 'uptick') emit('dismissUptick', item.data.id)
  else emit('dismissAlert', item.data.id)
}

const onClick = (item: MergedItem): void => {
  if (item.kind === 'alert' || item.kind === 'custom-alert') {
    emit('selectSymbol', item.data.symbol, item.data.exchange, item.data.market)
  } else if (item.kind === 'twap') {
    emit('selectBaseAsset', item.data.baseAsset)
  } else {
    emit('selectSymbol', item.data.symbol, item.data.exchange, item.data.marketType)
  }
  dismiss(item)
}

const formatDistance = (d: number): string =>
  `${d > 0 ? '+' : ''}${d.toFixed(2)}%`

const formatImb = (v: number): string => `x${Math.round(v)}`

const formatDensityDistance = (d: number, side: 'bid' | 'ask'): string => {
  const prefix = side === 'ask' ? '+' : '-'
  return `${prefix}${Math.abs(d).toFixed(1)}%`
}

const formatTime = (ts: number): string => {
  const date = new Date(ts)
  return date.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

const formatAlertPrice = (v: number): string => {
  if (!Number.isFinite(v)) return ''
  const abs = Math.abs(v)
  if (abs >= 1000) return v.toFixed(2)
  if (abs >= 1) return v.toFixed(4)
  return v.toPrecision(6)
}
</script>

<template>
  <div class="notif-overlay">
    <div
      v-if="current"
      :key="`${current.kind}:${current.data.id}`"
      class="notif-overlay__card"
      :style="{ '--notif-color': getCategoryColor(current) }"
      @click="onClick(current)"
    >
      <div class="notif-overlay__header">
        <span class="notif-overlay__heading">
          Уведомление
          <span
            v-if="pendingCount > 0"
            class="notif-overlay__badge"
          >+{{ pendingCount }}</span>
          <span class="notif-overlay__time">{{ formatTime(current.data.receivedAt) }}</span>
        </span>
        <span class="notif-overlay__actions">
          <button
            v-if="pendingCount > 0"
            type="button"
            class="notif-overlay__dismiss-all"
            @click.stop="emit('dismissAll')"
          >Закрыть все</button>
          <button
            type="button"
            class="notif-overlay__close"
            @click.stop="dismiss(current)"
          >
            <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5">
              <path d="M4 4l8 8M12 4l-8 8" />
            </svg>
          </button>
        </span>
      </div>

      <div class="notif-overlay__data">
        <template v-if="current.kind === 'density'">
          <span class="notif-overlay__symbol">{{ current.data.baseAsset }}</span>
          <span class="notif-overlay__volume">{{ formatNotificationVolume(current.data.volumeUsdt) }}</span>
          <span
            v-if="getExchangeLogo(current)"
            class="notif-overlay__exchange"
          >
            <img
              class="notif-overlay__exchange-logo"
              :src="getExchangeLogo(current)"
              :alt="current.data.exchange"
              draggable="false"
            >
          </span>
          <span class="notif-overlay__market-type">{{ getMarketTypeLabel(current) }}</span>
          <span class="notif-overlay__price">{{ current.data.price }}</span>
          <span
            class="notif-overlay__distance"
            :class="current.data.side === 'bid' ? 'notif-overlay__distance--bid' : 'notif-overlay__distance--ask'"
          >{{ formatDensityDistance(current.data.distancePercent, current.data.side) }}</span>
        </template>

        <template v-else-if="current.kind === 'density-signal'">
          <span class="notif-overlay__symbol">{{ current.data.baseAsset }}</span>
          <span class="notif-overlay__volume">{{ formatNotificationVolume(current.data.volumeUsdt) }}</span>
          <span
            v-if="getExchangeLogo(current)"
            class="notif-overlay__exchange"
          >
            <img
              class="notif-overlay__exchange-logo"
              :src="getExchangeLogo(current)"
              :alt="current.data.exchange"
              draggable="false"
            >
          </span>
          <span class="notif-overlay__market-type">{{ getMarketTypeLabel(current) }}</span>
          <span class="notif-overlay__price">{{ current.data.price }}</span>
          <span
            class="notif-overlay__distance"
            :class="current.data.side === 'bid' ? 'notif-overlay__distance--bid' : 'notif-overlay__distance--ask'"
          >{{ formatDensityDistance(current.data.distancePercent, current.data.side) }}</span>
        </template>

        <template v-else-if="current.kind === 'impulse'">
          <span class="notif-overlay__symbol">{{ current.data.baseAsset }}</span>
          <span
            v-if="current.data.netVolume !== null"
            class="notif-overlay__volume"
          >{{ formatNotificationVolume(current.data.netVolume) }}</span>
          <span
            v-if="getExchangeLogo(current)"
            class="notif-overlay__exchange"
          >
            <img
              class="notif-overlay__exchange-logo"
              :src="getExchangeLogo(current)"
              :alt="current.data.exchange"
              draggable="false"
            >
          </span>
          <span class="notif-overlay__market-type">{{ getMarketTypeLabel(current) }}</span>
          <span
            v-if="current.data.price !== null"
            class="notif-overlay__price"
          >{{ current.data.price }}</span>
          <span
            class="notif-overlay__distance"
            :class="current.data.direction === 'long' ? 'notif-overlay__distance--bid' : 'notif-overlay__distance--ask'"
          >{{ formatDistance(current.data.distance) }}</span>
        </template>

        <template v-else-if="current.kind === 'bigtrade'">
          <span class="notif-overlay__symbol">{{ current.data.baseAsset }}</span>
          <span class="notif-overlay__volume">{{ formatNotificationVolume(current.data.notional) }}</span>
          <span
            v-if="getExchangeLogo(current)"
            class="notif-overlay__exchange"
          >
            <img
              class="notif-overlay__exchange-logo"
              :src="getExchangeLogo(current)"
              :alt="current.data.exchange"
              draggable="false"
            >
          </span>
          <span class="notif-overlay__market-type">{{ getMarketTypeLabel(current) }}</span>
          <span class="notif-overlay__price">{{ current.data.lastPrice }}</span>
          <span
            class="notif-overlay__distance"
            :class="current.data.side === 'buy' ? 'notif-overlay__distance--bid' : 'notif-overlay__distance--ask'"
          >{{ formatDistance(current.data.movePct) }}</span>
        </template>

        <template v-else-if="current.kind === 'uptick'">
          <span class="notif-overlay__symbol">{{ current.data.baseAsset }}</span>
          <span class="notif-overlay__volume">{{ formatNotificationVolume(current.data.wallUsd) }}</span>
          <span
            v-if="getExchangeLogo(current)"
            class="notif-overlay__exchange"
          >
            <img
              class="notif-overlay__exchange-logo"
              :src="getExchangeLogo(current)"
              :alt="current.data.exchange"
              draggable="false"
            >
          </span>
          <span class="notif-overlay__market-type">{{ getMarketTypeLabel(current) }}</span>
          <span class="notif-overlay__price">{{ current.data.price }}</span>
          <span
            class="notif-overlay__distance"
            :class="current.data.direction === 'up' ? 'notif-overlay__distance--bid' : 'notif-overlay__distance--ask'"
          >{{ current.data.direction === 'up' ? '↑' : '↓' }} {{ formatImb(current.data.imb) }}</span>
        </template>

        <template v-else-if="current.kind === 'custom-alert' && current.data.mutedLimit !== null">
          <span class="notif-overlay__symbol">{{ current.data.name }}</span>
        </template>

        <template v-else-if="current.kind === 'custom-alert'">
          <span class="notif-overlay__symbol">{{ current.data.baseAsset }}</span>
          <span
            v-if="getExchangeLogo(current)"
            class="notif-overlay__exchange"
          >
            <img
              class="notif-overlay__exchange-logo"
              :src="getExchangeLogo(current)"
              :alt="current.data.exchange"
              draggable="false"
            >
          </span>
          <span class="notif-overlay__market-type">{{ getMarketTypeLabel(current) }}</span>
          <span
            v-for="line in formatCustomAlertDetails(current.data.details)"
            :key="line"
            class="notif-overlay__volume"
          >{{ line }}</span>
        </template>

        <template v-else-if="current.kind === 'twap'">
          <span class="notif-overlay__symbol">{{ current.data.baseAsset }}</span>
          <span class="notif-overlay__volume">{{ formatNotificationVolume(current.data.totalNtl) }}</span>
          <span class="notif-overlay__market-type">{{ getMarketTypeLabel(current) }}</span>
          <span
            class="notif-overlay__distance"
            :class="current.data.side === 'buy' ? 'notif-overlay__distance--bid' : 'notif-overlay__distance--ask'"
          >{{ current.data.side === 'buy' ? 'BUY' : 'SELL' }}</span>
          <span
            v-if="current.data.kind === 'milestone' && current.data.milestone !== null"
            class="notif-overlay__price"
          >{{ current.data.milestone }}%</span>
          <span
            v-else-if="(current.data.kind === 'finished' || current.data.kind === 'terminated') && current.data.sz > 0"
            class="notif-overlay__price"
          >{{ ((current.data.executedSz / current.data.sz) * 100).toFixed(0) }}%</span>
        </template>

        <template v-else>
          <span class="notif-overlay__symbol">{{ current.data.baseAsset }}</span>
          <span
            v-if="getExchangeLogo(current)"
            class="notif-overlay__exchange"
          >
            <img
              class="notif-overlay__exchange-logo"
              :src="getExchangeLogo(current)"
              :alt="current.data.exchange"
              draggable="false"
            >
          </span>
          <span class="notif-overlay__market-type">{{ getMarketTypeLabel(current) }}</span>
          <span class="notif-overlay__price">{{ formatAlertPrice(current.data.level) }}</span>
          <span class="notif-overlay__price">→ {{ formatAlertPrice(current.data.price) }}</span>
        </template>
      </div>

      <div class="notif-overlay__description">
        {{ getDescription(current) }}
      </div>
    </div>
  </div>
</template>

<style lang="scss">
@keyframes notif-overlay-blink {
  0%,
  100% {
    box-shadow:
      0 0 0 1px rgb(0 0 0 / 70%),
      0 14px 44px rgb(0 0 0 / 70%),
      0 0 18px color-mix(in srgb, var(--notif-color), transparent 75%);
  }

  50% {
    box-shadow:
      0 0 0 1px rgb(0 0 0 / 70%),
      0 14px 44px rgb(0 0 0 / 70%),
      0 0 32px color-mix(in srgb, var(--notif-color), transparent 35%);
  }
}

.notif-overlay {
  position: fixed;
  bottom: 16px;
  right: 16px;
  z-index: 200;
  width: 400px;
  pointer-events: none;

  &__card {
    pointer-events: auto;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    border-radius: 3px;
    background: color-mix(in srgb, var(--app-text) 9%, var(--app-surface-solid));
    box-shadow:
      0 0 0 1px rgb(0 0 0 / 70%),
      0 14px 44px rgb(0 0 0 / 70%),
      0 0 18px color-mix(in srgb, var(--notif-color), transparent 75%);
    cursor: pointer;
    animation: notif-overlay-blink 0.5s ease-in-out 6;
  }

  &__header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 34px;
    padding: 0 6px 0 14px;
    border-bottom: 1px solid rgb(var(--app-overlay-rgb) / 8%);
    line-height: 1;
  }

  &__heading {
    font-size: 13px;
    font-weight: 600;
    color: var(--app-text);
    display: flex;
    align-items: center;
    gap: 8px;
    line-height: 1;

    & > * {
      display: inline-flex;
      align-items: center;
      line-height: 1;
    }
  }

  &__badge {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-height: 18px;
    line-height: 1;
    font-size: 12px;
    font-weight: 600;
    padding: 0 6px;
    border-radius: 3px;
    background: rgb(var(--app-overlay-rgb) / 12%);
    color: var(--app-text-strong);
  }

  &__actions {
    display: flex;
    align-items: center;
    gap: 2px;
    flex-shrink: 0;
  }

  &__dismiss-all {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    height: 22px;
    padding: 0 8px;
    border: none;
    border-radius: 3px;
    background: none;
    color: var(--app-muted);
    font: inherit;
    font-size: 12px;
    line-height: 1;
    cursor: pointer;
    white-space: nowrap;

    &:hover {
      color: var(--app-text);
      background: rgb(var(--app-overlay-rgb) / 7%);
    }
  }

  &__close {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    padding: 0;
    border: none;
    border-radius: 3px;
    background: none;
    color: var(--app-muted);
    cursor: pointer;
    flex-shrink: 0;

    &:hover {
      color: var(--app-text);
      background: rgb(var(--app-overlay-rgb) / 7%);
    }

    svg {
      width: 14px;
      height: 14px;
    }
  }

  &__data {
    position: relative;
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    row-gap: 4px;
    gap: 6px;
    font-size: 15px;
    line-height: 1.2;
    min-width: 0;
    font-family: var(--app-font-terminal);
    font-variant-numeric: tabular-nums;
    color: var(--app-text);
    white-space: nowrap;
    padding: 16px 14px 16px 18px;

    &::before {
      content: '';
      position: absolute;
      inset: 0;
      border-left: 4px solid var(--notif-color);
      background: color-mix(in srgb, var(--notif-color), transparent 78%);
      pointer-events: none;
      z-index: 0;
    }

    & > * {
      line-height: 1;
      position: relative;
      z-index: 1;
    }
  }

  &__symbol {
    font-size: 16px;
    font-weight: 800;
    letter-spacing: 0.02em;
  }

  &__volume {
    min-width: 0;
    overflow-wrap: anywhere;
    font-weight: 600;
  }

  &__exchange {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    background: rgb(0 0 0 / 35%);
    border-radius: var(--app-radius-sm);
    flex-shrink: 0;
  }

  &__exchange-logo {
    width: 15px;
    height: 15px;
    object-fit: contain;
  }

  &__market-type {
    font-size: 14px;
    font-weight: 600;
    color: color-mix(in srgb, var(--app-text), var(--app-muted) 40%);
    letter-spacing: 0.04em;
  }

  &__price {
    color: color-mix(in srgb, var(--app-text), var(--app-muted) 40%);
  }

  &__distance {
    font-weight: 600;

    &--bid {
      color: rgb(80 220 150 / 60%);
    }

    &--ask {
      color: rgb(230 100 110 / 60%);
    }
  }

  &__description {
    font-size: 15px;
    font-weight: 600;
    color: var(--app-text);
  }

  &__time {
    font-size: 12px;
    font-weight: 500;
    color: var(--app-muted);
    font-variant-numeric: tabular-nums;
    transform: translateY(0.5px);
  }
}

.app-page_mobile .notif-overlay {
  left: 8px;
  right: 8px;
  bottom: 8px;
  width: auto;
}
</style>
