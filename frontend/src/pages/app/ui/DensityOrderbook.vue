<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { UiTermMenuItem, UiTermPopover } from '@/shared/ui/terminal'
import IconEye from '@/shared/ui/icon-eye/ui/IconEye.vue'
import { formatLifetime, type DensityLegacyCardContext, type OrderbookCard, type OrderbookCardRow } from '../model/density/orderbook'
import type { SymbolOverride } from '../model/density/legacySettings'
import { UiTermBadge, UiTermTooltip } from '@/shared/ui/terminal'
import DensityCardSettings from './DensityCardSettings.vue'
import { useIsMobile } from '@/shared/composables/useIsMobile'

const props = defineProps<{
  cards: OrderbookCard[]
  legacy?: DensityLegacyCardContext | null
}>()

const isMobile = useIsMobile()

interface OpenPayload {
  baseAsset: string
  sourceExchange: string
  sourceMarketType: string
  sourceSymbol: string
}

const emit = defineEmits<{
  'hide-asset': [baseAsset: string]
  'toggle-favorite': [baseAsset: string]
  'save-override': [override: SymbolOverride]
  'delete-override': [baseAsset: string]
  'open-chart': [payload: OpenPayload]
  'open-tigertrade': [payload: OpenPayload]
  'open-vataga': [payload: OpenPayload]
}>()

const contextMenu = ref<{
  cardKey: string
  rowKey: string
  x: number
  y: number
} | null>(null)


const contextMenuCard = computed<OrderbookCard | null>(() => {
  const cm = contextMenu.value
  if (!cm) return null
  return props.cards.find((c) => c.key === cm.cardKey) ?? null
})

const contextMenuRow = computed<OrderbookCardRow | null>(() => {
  const cm = contextMenu.value
  const card = contextMenuCard.value
  if (!cm || !card) return null
  return card.rows.find((r) => r.key === cm.rowKey) ?? null
})

const lifetimeNowSec = ref(Date.now() / 1000)
let lifetimeTimer: ReturnType<typeof setInterval> | null = null

const stopLifetimeTimer = (): void => {
  if (lifetimeTimer !== null) {
    clearInterval(lifetimeTimer)
    lifetimeTimer = null
  }
}

watch(contextMenu, (cm) => {
  if (cm) {
    lifetimeNowSec.value = Date.now() / 1000
    if (lifetimeTimer === null) {
      lifetimeTimer = setInterval(() => {
        lifetimeNowSec.value = Date.now() / 1000
      }, 1000)
    }
  } else {
    stopLifetimeTimer()
  }
})

const contextMenuLifetimeText = computed(() => {
  const row = contextMenuRow.value
  if (!row) return '—'
  return formatLifetime(lifetimeNowSec.value - row.lifetimeStartTs)
})

const onRowContextMenu = (e: MouseEvent, row: OrderbookCardRow, cardKey: string): void => {
  e.preventDefault()
  contextMenu.value = {
    cardKey,
    rowKey: row.key,
    x: e.clientX,
    y: e.clientY,
  }
}

const closeContextMenu = (): void => {
  contextMenu.value = null
}

const buildContextPayload = (): OpenPayload | null => {
  const card = contextMenuCard.value
  const row = contextMenuRow.value
  if (!card || !row) return null
  return {
    baseAsset: card.baseAsset,
    sourceExchange: row.exchange,
    sourceMarketType: row.marketType,
    sourceSymbol: row.symbol,
  }
}

const onContextOpenTigerTrade = (): void => {
  const payload = buildContextPayload()
  if (!payload) return
  emit('open-tigertrade', payload)
  closeContextMenu()
}

const onContextOpenVataga = (): void => {
  const payload = buildContextPayload()
  if (!payload) return
  emit('open-vataga', payload)
  closeContextMenu()
}

const onContextOpenChart = (): void => {
  const payload = buildContextPayload()
  if (!payload) return
  emit('open-chart', payload)
  closeContextMenu()
}

const copiedCardKey = ref<string | null>(null)
let copiedTimer: ReturnType<typeof setTimeout> | null = null

const onCopySymbol = async (card: OrderbookCard): Promise<void> => {
  try {
    await navigator.clipboard.writeText(card.primarySymbol)
    copiedCardKey.value = card.key
    if (copiedTimer) clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => {
      copiedCardKey.value = null
      copiedTimer = null
    }, 900)
  } catch {}
}

const openSettingsCard = ref<string | null>(null)

const toggleCardSettings = (baseAsset: string): void => {
  openSettingsCard.value = openSettingsCard.value === baseAsset ? null : baseAsset
}

const settingsOverride = computed<SymbolOverride | null>(() => {
  const legacy = props.legacy
  const baseAsset = openSettingsCard.value
  if (!legacy || !baseAsset) return null
  const existing = legacy.overrides.find((o) => o.baseAsset === baseAsset)
  if (existing) return existing
  const serverMin = legacy.serverBaseSizes.get(baseAsset) ?? legacy.serverDefaultBaseSize
  const globalMax = legacy.selectedExchanges.reduce((max, key) => Math.max(max, legacy.globalMinSizes[key] ?? 0), 0)
  const seed = Math.max(serverMin, globalMax) || 100_000
  return {
    baseAsset,
    minSizeSpot: seed,
    minSizeFutures: seed,
    visible: true,
    exchanges: [...legacy.selectedExchanges],
    tier1Multiplier: null,
    tier2Multiplier: null,
  }
})

const onSaveOverride = (override: SymbolOverride): void => {
  emit('save-override', override)
  openSettingsCard.value = null
}

const onDeleteOverride = (baseAsset: string): void => {
  emit('delete-override', baseAsset)
  openSettingsCard.value = null
}

onMounted(() => document.addEventListener('click', closeContextMenu))
onBeforeUnmount(() => {
  document.removeEventListener('click', closeContextMenu)
  if (copiedTimer) clearTimeout(copiedTimer)
  stopLifetimeTimer()
})
</script>

<template>
  <article class="density-orderbook">
    <div
      v-if="cards.length === 0"
      class="density-orderbook__empty"
    >
      Нет плотностей
    </div>

    <div
      v-else
      class="density-orderbook__grid"
    >
      <article
        v-for="card in cards"
        :key="card.key"
        class="density-orderbook__card"
        data-testid="density-card"
        :data-asset="card.baseAsset"
      >
        <header class="density-orderbook__card-head">
          <button
            type="button"
            class="density-orderbook__card-symbol"
            :class="{ 'density-orderbook__card-symbol_copied': copiedCardKey === card.key }"
            :title="`Скопировать ${card.primarySymbol}`"
            @click.stop="void onCopySymbol(card)"
          >{{ copiedCardKey === card.key ? 'Скопировано' : card.baseAsset }}</button>
          <UiTermTooltip
            :text="card.favorite ? 'Убрать из избранного' : 'В избранное'"
            placement="bottom-start"
          >
            <button
              type="button"
              class="density-orderbook__fav-btn"
              :class="{ 'density-orderbook__fav-btn_active': card.favorite }"
              @click="emit('toggle-favorite', card.baseAsset)"
            >
              <svg
                viewBox="0 0 24 24"
                class="density-orderbook__fav-icon"
              >
                <path
                  :fill="card.favorite ? 'currentColor' : 'none'"
                  stroke="currentColor"
                  stroke-width="1.5"
                  d="M12 2l3.09 6.26L22 9.27l-5 4.87 1.18 6.88L12 17.77l-6.18 3.25L7 14.14 2 9.27l6.91-1.01L12 2z"
                />
              </svg>
            </button>
          </UiTermTooltip>
          <UiTermTooltip
            text="Скрыть монету"
            placement="bottom-center"
          >
            <button
              type="button"
              class="density-orderbook__hide-btn"
              data-testid="density-card-hide"
              @click="emit('hide-asset', card.baseAsset)"
            >
              <IconEye
                closed
                class="density-orderbook__hide-icon"
              />
            </button>
          </UiTermTooltip>
          <UiTermTooltip
            v-if="props.legacy"
            text="Настройки"
            placement="bottom-end"
          >
            <button
              type="button"
              class="density-orderbook__settings-btn"
              data-testid="density-card-settings"
              @click.stop="toggleCardSettings(card.baseAsset)"
            >
              <svg
                viewBox="0 0 24 24"
                class="density-orderbook__settings-icon"
              >
                <path
                  fill="currentColor"
                  d="M19.14 12.94c.04-.3.06-.61.06-.94 0-.32-.02-.64-.07-.94l2.03-1.58a.49.49 0 0 0 .12-.61l-1.92-3.32a.49.49 0 0 0-.59-.22l-2.39.96c-.5-.38-1.03-.7-1.62-.94l-.36-2.54a.484.484 0 0 0-.48-.41h-3.84c-.24 0-.43.17-.47.41l-.36 2.54c-.59.24-1.13.57-1.62.94l-2.39-.96a.49.49 0 0 0-.59.22L2.74 8.87c-.12.21-.08.47.12.61l2.03 1.58c-.05.3-.07.62-.07.94s.02.64.07.94l-2.03 1.58a.49.49 0 0 0-.12.61l1.92 3.32c.12.22.37.29.59.22l2.39-.96c.5.38 1.03.7 1.62.94l.36 2.54c.05.24.24.41.48.41h3.84c.24 0 .44-.17.47-.41l.36-2.54c.59-.24 1.13-.56 1.62-.94l2.39.96c.22.08.47 0 .59-.22l1.92-3.32c.12-.22.07-.47-.12-.61l-2.01-1.58zM12 15.6A3.6 3.6 0 1 1 12 8.4a3.6 3.6 0 0 1 0 7.2z"
                />
              </svg>
            </button>
          </UiTermTooltip>
        </header>

        <div class="density-orderbook__card-body">
          <div
            v-for="row in card.rows"
            :key="row.key"
            class="density-orderbook__row"
            :style="row.tierColor ? {
              '--ob-fill-pct': `${row.fillPercent}%`,
              '--ob-tier-color': row.tierColor,
            } : undefined"
            @click.stop="onRowContextMenu($event, row, card.key)"
            @contextmenu.prevent.stop="onRowContextMenu($event, row, card.key)"
          >
            <span class="density-orderbook__volume">{{ row.volumeText }}</span>
            <span class="density-orderbook__label">
              <UiTermTooltip
                v-if="row.isCluster"
                :text="`Завал ${row.clusterRangeText}, ${row.clusterLevels.length} уровней. Нажмите, чтобы увидеть состав`"
                placement="top-start"
              >
                <UiTermBadge
                  class="density-orderbook__cluster-badge"
                  data-testid="density-cluster-badge"
                >Завал</UiTermBadge>
              </UiTermTooltip>
            </span>
            <span class="density-orderbook__exchange">
              <img
                v-if="row.exchangeLogo"
                :src="row.exchangeLogo"
                alt=""
                class="density-orderbook__exchange-logo"
              >
            </span>
            <span class="density-orderbook__market-type">{{ row.marketTypeLabel }}</span>
            <span class="density-orderbook__price">{{ row.priceText }}</span>
            <span
              class="density-orderbook__distance"
              :class="row.side === 'bid' ? 'density-orderbook__distance_bid' : 'density-orderbook__distance_ask'"
            >{{ row.distanceText }}</span>
          </div>
        </div>
      </article>
    </div>

    <Transition name="modal">
      <DensityCardSettings
        v-if="props.legacy && openSettingsCard && settingsOverride"
        :override="settingsOverride"
        :server-base-size="props.legacy.serverBaseSizes.get(openSettingsCard) ?? props.legacy.serverDefaultBaseSize"
        :is-heavyweight="props.legacy.serverBaseSizes.has(openSettingsCard)"
        :global-tier1-multiplier="props.legacy.globalTier1Multiplier"
        :global-tier2-multiplier="props.legacy.globalTier2Multiplier"
        @save="onSaveOverride"
        @delete="onDeleteOverride(openSettingsCard)"
        @close="openSettingsCard = null"
      />
    </Transition>

    <UiTermPopover
      class="density-orderbook__context-menu"
      :open="contextMenu !== null && contextMenuRow !== null"
      :top="contextMenu?.y ?? 0"
      :left="contextMenu?.x ?? 0"
      :padded="false"
      @close="contextMenu = null"
    >
      <div class="density-orderbook__context-header">
        <span class="density-orderbook__context-header-label">Время жизни</span>
        <span class="density-orderbook__context-header-value">{{ contextMenuLifetimeText }}</span>
      </div>
      <div
        v-if="contextMenuRow?.isCluster"
        class="density-orderbook__cluster-levels custom-scrollbar"
        data-testid="density-cluster-levels"
      >
        <span class="density-orderbook__context-header-label">Завал {{ contextMenuRow.clusterRangeText }} · {{ contextMenuRow.clusterLevels.length }} ур.</span>
        <div
          v-for="level in contextMenuRow.clusterLevels"
          :key="level.priceText"
          class="density-orderbook__cluster-level"
        >
          <span>{{ level.priceText }}</span>
          <span class="density-orderbook__cluster-level-volume">{{ level.volumeText }}</span>
        </div>
      </div>
      <UiTermMenuItem
        :disabled="!contextMenuCard"
        @click="onContextOpenChart"
      >
        Открыть график
      </UiTermMenuItem>
      <UiTermMenuItem
        v-if="!isMobile"
        class="density-orderbook__context-item--tigertrade"
        @click="onContextOpenTigerTrade"
      >
        <svg
          class="density-orderbook__context-item-icon"
          viewBox="101 116 309 280"
          aria-hidden="true"
        >
          <path d="M248.587 178.404L155.887 116H355.107L262.402 178.404C258.227 181.215 252.763 181.215 248.587 178.404Z" fill="currentColor" />
          <path d="M410.086 268.73V214.835L368.368 242.928C361.549 247.52 357.46 255.2 357.46 263.417V317.312L399.178 289.219C405.998 284.627 410.086 276.947 410.086 268.73Z" fill="currentColor" />
          <path d="M264.286 336.789L323.542 396H187.544L246.801 336.789C251.629 331.964 259.457 331.964 264.286 336.789Z" fill="currentColor" />
          <path d="M153.521 317.247V263.352C153.521 255.135 149.432 247.455 142.612 242.863L101 214.841V268.736C101 276.954 105.089 284.633 111.908 289.226L153.521 317.247Z" fill="currentColor" />
          <path d="M410.086 169.901V116.006L288.719 197.735C277.637 205.197 270.993 217.677 270.993 231.03V283.838C270.993 290.391 273.598 296.675 278.235 301.309L326.628 349.665V342.823H326.609V255.624C326.609 245.371 331.726 235.786 340.27 230.036L399.178 190.39C405.998 185.798 410.086 178.118 410.086 169.901Z" fill="currentColor" />
          <path d="M240.084 283.847C240.084 290.4 237.479 296.685 232.842 301.319L184.448 349.675V281.066L184.372 281.014V270.984L184.448 271.035V255.634C184.448 245.384 179.334 235.801 170.795 230.051L111.908 190.397C105.089 185.805 101 178.125 101 169.907V116.013L222.358 197.735C233.44 205.197 240.084 217.677 240.084 231.03V283.847Z" fill="currentColor" />
        </svg>
        Открыть в TigerTrade
      </UiTermMenuItem>
      <UiTermMenuItem
        v-if="!isMobile"
        class="density-orderbook__context-item--vataga"
        @click="onContextOpenVataga"
      >
        <svg
          class="density-orderbook__context-item-icon"
          viewBox="0 0 355 403"
          aria-hidden="true"
        >
          <path
            fill-rule="evenodd"
            clip-rule="evenodd"
            d="M351.493 115.575L192.497 389.827C187.761 397.98 179.025 403 169.571 403C160.118 403 151.381 397.98 146.646 389.827L102.54 314.031C97.7998 305.859 97.7998 295.786 102.54 287.613L261.41 13.1732C266.146 5.02021 274.882 0 284.336 0C293.789 0 302.526 5.02021 307.261 13.1732L351.409 89.1575C356.167 97.3173 356.199 107.385 351.493 115.575ZM150.031 141.846C154.723 133.678 154.696 123.639 149.96 115.496C145.225 107.353 136.497 102.339 127.052 102.335H26.4156C16.9824 102.361 8.27495 107.384 3.55473 115.523C-1.16549 123.662 -1.18612 133.688 3.50056 141.846L53.7454 229.269C58.4585 237.484 67.2271 242.554 76.7235 242.554C86.2199 242.554 94.9885 237.484 99.7016 229.269L150.031 141.846Z"
            fill="currentColor"
          />
        </svg>
        Открыть в Vataga.Terminal
      </UiTermMenuItem>
    </UiTermPopover>
  </article>
</template>

<style lang="scss">
.density-orderbook {
  display: block;
  background: transparent;
  overflow: hidden;
}

.density-orderbook__empty {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 200px;
  color: var(--app-muted);
  font-size: 1rem;
}

.density-orderbook__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 3px;
  padding: 3px;
  align-items: start;
}

.density-orderbook__card {
  position: relative;
  background: var(--app-surface-solid);
  border: 1px solid var(--app-border);
  border-radius: 3px;
}

.density-orderbook__card-head {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 2px 4px 2px 8px;
  border-radius: 2px 2px 0 0;
  background: var(--app-header-bg);
}

.density-orderbook__card-symbol {
  font-size: 13px;
  font-weight: 600;
  letter-spacing: 0.04em;
  color: var(--app-text);
  flex: 1;
  background: none;
  border: none;
  padding: 0;
  text-align: left;
  cursor: pointer;
  font-family: inherit;
  transition: color 0.15s;
}

.density-orderbook__card-symbol:hover {
  color: var(--app-accent);
}

.density-orderbook__card-symbol_copied {
  color: rgb(80 220 150);
}


.density-orderbook__context-menu {
  --ui-term-menu-item-font-size: 12px;
  --ui-term-menu-item-gap: 8px;
}

.density-orderbook__context-item-icon {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
  display: block;
}

.density-orderbook__context-item--tigertrade .density-orderbook__context-item-icon {
  color: #ff8937;
}

.density-orderbook__context-item--vataga .density-orderbook__context-item-icon {
  color: #0f8bfd;
}

.density-orderbook__label {
  display: flex;
  min-width: 0;
}

.density-orderbook__cluster-badge {
  --ui-term-badge-bg: color-mix(in srgb, var(--ob-tier-color, var(--app-accent)) 60%, var(--app-surface-solid));
  --ui-term-badge-color: var(--app-text-strong);
  --ui-term-badge-font-family: var(--app-font-family);
  --ui-term-badge-font-size: 10px;
  --ui-term-badge-line-height: 16px;
  --ui-term-badge-padding-x: 6px;
  --ui-term-badge-text-transform: uppercase;
  --ui-term-badge-letter-spacing: 0.05em;
  font-weight: 700;
}

.density-orderbook__cluster-levels {
  display: flex;
  flex-direction: column;
  gap: 2px;
  max-height: 220px;
  overflow-y: auto;
  padding: 6px 10px;
  border-bottom: 1px solid var(--app-border);
  font-size: 0.72rem;
}

.density-orderbook__cluster-level {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  color: var(--app-text);
  font-variant-numeric: tabular-nums;
}

.density-orderbook__cluster-level-volume {
  color: var(--app-muted);
}

.density-orderbook__context-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  padding: 6px 10px;
  margin-bottom: 2px;
  border-bottom: 1px solid var(--app-border);
  font-size: 0.72rem;
}

.density-orderbook__context-header-label {
  color: var(--app-muted);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.density-orderbook__context-header-value {
  color: var(--app-text);
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}

.density-orderbook__fav-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  flex-shrink: 0;
}

.density-orderbook__fav-btn:hover {
  background: rgb(var(--app-overlay-rgb) / 7%);
  color: var(--app-text);
}

.density-orderbook__fav-btn_active {
  color: #e8b835;
}

.density-orderbook__fav-btn_active:hover {
  color: #e8b835;
}

.density-orderbook__fav-icon {
  width: 14px;
  height: 14px;
}

.density-orderbook__settings-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  flex-shrink: 0;
}

.density-orderbook__settings-btn:hover {
  background: rgb(var(--app-overlay-rgb) / 7%);
  color: var(--app-text);
}

.density-orderbook__settings-icon {
  width: 14px;
  height: 14px;
}

.density-orderbook__hide-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  flex-shrink: 0;
}

.density-orderbook__hide-btn:hover {
  background: rgb(var(--app-overlay-rgb) / 7%);
  color: var(--app-text);
}

.density-orderbook__hide-icon {
  width: 14px;
  height: 14px;
}

.density-orderbook__card-body {
  display: flex;
  flex-direction: column;
}

.density-orderbook__row {
  position: relative;
  display: grid;
  grid-template-columns: auto 1fr 20px auto auto auto;
  align-items: center;
  gap: var(--app-space-1);
  padding: 3px 0;
  font-size: 0.72rem;
  line-height: 1.4;
  cursor: pointer;
}

.density-orderbook__row::before {
  content: '';
  grid-row: 1;
  grid-column: 1 / 3;
  justify-self: start;
  align-self: stretch;
  width: var(--ob-fill-pct, 0%);
  margin-block: -3px;
  pointer-events: none;
  z-index: 0;
}

.density-orderbook__row > * {
  position: relative;
  grid-row: 1;
  z-index: 1;
}

.density-orderbook__row > *:nth-child(1) { grid-column: 1; }
.density-orderbook__row > *:nth-child(2) { grid-column: 2; }
.density-orderbook__row > *:nth-child(3) { grid-column: 3; }
.density-orderbook__row > *:nth-child(4) { grid-column: 4; }
.density-orderbook__row > *:nth-child(5) { grid-column: 5; }
.density-orderbook__row > *:nth-child(6) { grid-column: 6; }

.density-orderbook__row[style*="--ob-tier-color"]::before {
  background: color-mix(in srgb, var(--ob-tier-color) 45%, var(--app-surface-solid));
}

.density-orderbook__row + .density-orderbook__row {
  border-top: 1px solid color-mix(in srgb, var(--app-border), transparent 60%);
}

.density-orderbook__volume {
  display: inline-block;
  padding: 1px 6px 1px calc(var(--app-space-2) + 6px);
  border-radius: var(--app-radius-sm);
  font-weight: 600;
  white-space: nowrap;
}

.density-orderbook__row[style*="--ob-tier-color"] .density-orderbook__volume {
  color: var(--app-text);
}

.density-orderbook__exchange {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  background: rgba(0, 0, 0, 0.5);
  border-radius: var(--app-radius-sm);
}

.density-orderbook__exchange-logo {
  width: 14px;
  height: 14px;
  object-fit: contain;
}

.density-orderbook__market-type {
  font-size: 0.66rem;
  font-weight: 600;
  color: color-mix(in srgb, var(--app-text), var(--app-muted) 40%);
  letter-spacing: 0.04em;
}

.density-orderbook__price {
  white-space: nowrap;
  color: color-mix(in srgb, var(--app-text), var(--app-muted) 40%);
}

.density-orderbook__distance {
  white-space: nowrap;
  text-align: right;
  padding-right: var(--app-space-2);
}

.density-orderbook__distance_bid {
  color: rgb(80 220 150 / 60%);
}

.density-orderbook__distance_ask {
  color: rgb(230 100 110 / 60%);
}

</style>
