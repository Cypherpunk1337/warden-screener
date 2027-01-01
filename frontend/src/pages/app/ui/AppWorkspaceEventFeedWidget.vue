<script setup lang="ts">
import { computed, inject } from 'vue'
import { DensityWorkspaceContextKey, widgetDensityMode, type DensityOpenPayload } from '../model/density/workspaceContext'
import { createDefaultSettings } from '../model/density/settings'
import { createDensityView, createV2DensityView, type DensityView } from '../model/density/view'
import {
  useEventFeed,
  FEED_CATEGORIES,
  FEED_CATEGORY_LABELS,
  type FeedAccent,
  type FeedCategory,
  type FeedEvent,
} from '../model/useEventFeed'
import { getDensityExchangeLogo } from '@/shared/density'
import { useCoinActionMenu } from '../model/useCoinActionMenu'
import type { WidgetInstance } from '../model/useWorkspaces'
import AppCoinActionMenu from './AppCoinActionMenu.vue'
import { UiTermEmptyState } from '@/shared/ui/terminal'
import { useEventMergeSettings, type EventMergeSettings } from '@/shared/composables/useEventMergeSettings'
import {
  hasExchangeFilter,
  readCategoryExchanges,
  paramsKeyOf,
  readCategoryParams,
  readMergeSettings,
} from '../model/eventFeedConfig'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  'update:config': [patch: Record<string, unknown>]
  'open-chart': [payload: DensityOpenPayload]
  'open-tigertrade': [payload: DensityOpenPayload]
  'open-vataga': [payload: DensityOpenPayload]
}>()

const { menu, openMenu, closeMenu } = useCoinActionMenu()

const ctx = inject(DensityWorkspaceContextKey)

const densityView = computed<DensityView>(() => {
  if (!ctx) return createV2DensityView(createDefaultSettings())
  const mode = widgetDensityMode(props.widget.config, ctx.mode.value)
  return createDensityView(mode, ctx.globalSettings.value, ctx.globalLegacySettings.value)
})

const coin = computed<string>(() => {
  const ba = props.widget.config?.baseAsset
  return typeof ba === 'string' ? ba.toUpperCase() : ''
})

const enabledCategories = computed<FeedCategory[]>(() => {
  const raw = props.widget.config?.categories
  if (!Array.isArray(raw)) return [...FEED_CATEGORIES]
  const filtered = FEED_CATEGORIES.filter((c) => raw.includes(c))
  return filtered.length > 0 ? filtered : [...FEED_CATEGORIES]
})

const { settings: globalMergeSettings } = useEventMergeSettings()

const mergeSettings = computed<EventMergeSettings>(() =>
  readMergeSettings(props.widget.config, globalMergeSettings))

const { events } = useEventFeed({ enabledCategories, densityView, mergeOverride: mergeSettings })

const passesFilters = (event: FeedEvent): boolean => {
  if (
    hasExchangeFilter(event.category)
    && !readCategoryExchanges(props.widget.config, event.category).includes(event.exchange)
  ) return false

  const params = readCategoryParams(props.widget.config, paramsKeyOf(event.category, event.impulseKind))
  if (params.minAmount > 0 && (event.amount ?? 0) < params.minAmount) return false
  if (params.minPercent > 0 && Math.abs(event.movePercent ?? 0) < params.minPercent) return false
  if (params.maxDistance > 0 && Math.abs(event.movePercent ?? 0) > params.maxDistance) return false
  if (params.minLevels > 0 && (event.levels ?? 0) < params.minLevels) return false
  if (
    params.maxDurationMin > 0
    && event.durationMinutes !== undefined
    && event.durationMinutes > params.maxDurationMin
  ) return false
  if (event.category === 'level' && event.subtype !== undefined && !params.subtypes.includes(event.subtype)) return false
  return true
}

const visibleEvents = computed<FeedEvent[]>(() => {
  const c = coin.value
  const filtered = events.value.filter(passesFilters)
  if (!c) return filtered
  return filtered.filter((e) => e.baseAsset.toUpperCase() === c)
})

const isCategoryOn = (category: FeedCategory): boolean => enabledCategories.value.includes(category)

const toggleCategory = (category: FeedCategory): void => {
  const current = enabledCategories.value
  const next = current.includes(category)
    ? current.filter((c) => c !== category)
    : [...current, category]
  if (next.length === 0) return
  emit('update:config', { categories: next })
}

const mergedLogos = (event: FeedEvent): string[] => {
  const merged = event.mergedExchanges
  if (!merged || merged.length < 2) return []
  return merged
    .filter((exchange) => exchange !== event.exchange)
    .map((exchange) => getDensityExchangeLogo(exchange))
    .filter((logo) => logo !== '')
}

const accentClass = (accent: FeedAccent): string =>
  accent === 'up'
    ? 'ws-event-feed__accent_up'
    : accent === 'down'
      ? 'ws-event-feed__accent_down'
      : 'ws-event-feed__accent_neutral'

const formatTime = (ts: number): string => {
  const d = new Date(ts)
  const pad = (n: number): string => n.toString().padStart(2, '0')
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

const onRowClick = (mouseEvent: MouseEvent, feedEvent: FeedEvent): void => {
  openMenu(mouseEvent, {
    baseAsset: feedEvent.baseAsset,
    sourceExchange: feedEvent.exchange,
    sourceMarketType: feedEvent.marketType,
    sourceSymbol: feedEvent.symbol,
  })
}
</script>

<template>
  <div class="ws-event-feed">
    <div class="ws-event-feed__filters">
      <button
        v-for="category in FEED_CATEGORIES"
        :key="category"
        type="button"
        class="ws-event-feed__chip"
        :class="{ 'ws-event-feed__chip_active': isCategoryOn(category) }"
        @click="toggleCategory(category)"
      >
        {{ FEED_CATEGORY_LABELS[category] }}
      </button>
    </div>
    <div class="ws-event-feed__viewport custom-scrollbar">
      <UiTermEmptyState
        v-if="visibleEvents.length === 0"
        :title="coin ? `Нет событий по ${coin}` : 'Ожидание событий…'"
        variant="inline"
      />
      <div
        v-for="event in visibleEvents"
        :key="event.id"
        class="ws-event-feed__row"
        :style="{ '--feed-color': event.color }"
        @click.stop="onRowClick($event, event)"
      >
        <span class="ws-event-feed__time">{{ formatTime(event.ts) }}</span>
        <span class="ws-event-feed__exchange">
          <img
            v-if="event.exchangeLogo"
            class="ws-event-feed__exchange-logo"
            :src="event.exchangeLogo"
            :alt="event.exchange"
            draggable="false"
          >
          <span
            v-else
            class="ws-event-feed__exchange-fallback"
          >{{ event.marketTypeLabel }}</span>
          <img
            v-for="logo in mergedLogos(event)"
            :key="logo"
            class="ws-event-feed__merged-logo"
            :src="logo"
            alt=""
            draggable="false"
          >
        </span>
        <span class="ws-event-feed__base">{{ event.baseAsset }}</span>
        <span
          class="ws-event-feed__percent"
          :class="accentClass(event.accent)"
        >{{ event.percent }}</span>
        <span class="ws-event-feed__value">{{ event.value }}</span>
        <span class="ws-event-feed__descriptor">{{ event.descriptor }}</span>
        <span class="ws-event-feed__type">{{ event.typeLabel }}</span>
      </div>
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
.ws-event-feed {
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  font-size: 11px;
}

.ws-event-feed__merged-logo {
  width: 11px;
  height: 11px;
  flex-shrink: 0;
  border-radius: 2px;
  opacity: 0.75;
}

.ws-event-feed__filters {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 5px 8px;
  border-bottom: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-surface), black 4%);
  flex-shrink: 0;
}

.ws-event-feed__panel {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 6px 8px;
  flex-shrink: 0;
  border-bottom: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-surface), black 4%);
}

.ws-event-feed__panel-section {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}

.ws-event-feed__panel-title {
  color: var(--app-text);
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-transform: uppercase;
}

.ws-event-feed__settings {
  --ui-term-icon-button-radius: var(--app-radius-md);

  flex-shrink: 0;
}

.ws-event-feed__panel-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
}

.ws-event-feed__panel-chips {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  min-width: 0;
}

.ws-event-feed__panel-label {
  flex-shrink: 0;
  color: var(--app-muted);
  font-size: 10px;
  white-space: nowrap;
}

.ws-event-feed__panel-input {
  width: 62px;
  padding: 2px 6px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-surface);
  color: var(--app-text);
  font: inherit;
  font-size: 10px;
  text-align: center;

  &:focus {
    outline: none;
    border-color: var(--app-accent);
  }
}

.ws-event-feed__panel-switch {
  --ui-term-switch-padding: 0;
  --ui-term-switch-gap: 5px;
  --ui-term-switch-box-size: 12px;
  --ui-term-switch-label-size: 10px;

  display: inline-flex;
  flex-shrink: 0;
}

.ws-event-feed__chip {
  padding: 3px 8px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-md);
  background: transparent;
  color: var(--app-muted);
  font: inherit;
  font-size: 10px;
  cursor: pointer;
  white-space: nowrap;

  &:hover {
    color: var(--app-text);
    border-color: var(--app-text);
  }
}

.ws-event-feed__chip_active {
  color: var(--app-text);
  border-color: var(--app-accent);
  background: color-mix(in srgb, var(--app-accent), transparent 82%);
}

.ws-event-feed__count {
  margin-left: auto;
  color: var(--app-muted);
  font-variant-numeric: tabular-nums;
}

.ws-event-feed__viewport {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
}


.ws-event-feed__row {
  display: grid;
  grid-template-columns: 52px 46px 58px 58px 62px 1fr auto;
  align-items: center;
  gap: 6px;
  padding: 4px 8px 4px 6px;
  border-bottom: 1px solid color-mix(in srgb, var(--app-border), transparent 60%);
  border-left: 2px solid var(--feed-color, transparent);
  font-variant-numeric: tabular-nums;
  color: var(--app-text);
  cursor: pointer;

  &:hover {
    background: color-mix(in srgb, var(--app-text), transparent 94%);
  }

  &:focus-visible {
    outline: none;
    background: color-mix(in srgb, var(--app-text), transparent 90%);
  }
}

.ws-event-feed__time {
  color: var(--app-muted);
  font-size: 10px;
}

.ws-event-feed__exchange {
  display: flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
  height: 18px;
}

.ws-event-feed__exchange-logo {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
  object-fit: contain;
}

.ws-event-feed__exchange-fallback {
  font-size: 9px;
  font-weight: 600;
  color: var(--app-muted);
}

.ws-event-feed__base {
  font-weight: 700;
  letter-spacing: 0.03em;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ws-event-feed__percent {
  font-weight: 600;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.ws-event-feed__value {
  color: var(--app-text);
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.ws-event-feed__descriptor {
  min-width: 0;
  color: var(--app-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ws-event-feed__type {
  flex-shrink: 0;
  text-align: right;
  font-size: 9px;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: var(--app-muted);
  font-weight: 600;
  white-space: nowrap;
}

.ws-event-feed__accent_up { color: var(--app-success); }
.ws-event-feed__accent_down { color: var(--app-danger); }
.ws-event-feed__accent_neutral { color: var(--app-text); }
</style>
