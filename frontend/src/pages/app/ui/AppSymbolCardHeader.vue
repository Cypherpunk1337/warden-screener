<script setup lang="ts">
import type { Exchange } from '@/shared/api'
import { computed, inject, onBeforeUnmount, onMounted, ref } from 'vue'
import { ChevronDownIcon } from '@heroicons/vue/24/outline'
import { UiTermMenuItem, UiTermPopover, UiTermSelect, type UiTermSelectOption } from '@/shared/ui/terminal'
import { isSpotExchange } from '@/shared/lib/exchange'
import { chartFont } from '@/shared/lib/charts/fonts'
import { WATCHLIST_GROUP_COLORS, type WatchlistGroup } from '@/shared/composables/useWatchlist'
import WatchGroupPicker from '@/shared/ui/watch-group-picker/ui/WatchGroupPicker.vue'
import FloatingTooltip from '@/shared/ui/tooltip/ui/FloatingTooltip.vue'
import { useFloatingTooltip } from '@/shared/ui/tooltip/model/useFloatingTooltip'
import type { Timeframe } from '../model/state'
import type { AppGridItem } from '../model/types'



interface Props {
  item: AppGridItem
  exchange: Exchange
  isExpanded: boolean
  watchGroup: WatchlistGroup | null
  isImpulsesActive: boolean
  isTwapsActive: boolean
  isTapeActive: boolean
  minImpulseVolumeUsd: number
  getExchangeLabel: (value: Exchange) => string
  getExchangeLogo: (value: Exchange) => string
  hideImpulseControls?: boolean
  hideExpandToggle?: boolean
  showTimeframeSelector?: boolean
  timeframeOptions?: Timeframe[]
  activeTimeframe?: Timeframe
  getTimeframeLabel?: (value: Timeframe) => string
  exchangeOptions?: Exchange[]
  showChartActions?: boolean
}

const props = defineProps<Props>()

const emit = defineEmits<{
  toggleExpand: []
  setWatchGroup: [group: WatchlistGroup | null]
  toggleImpulses: []
  toggleTwaps: []
  toggleTape: []
  'update:minImpulseVolumeUsd': [value: number]
  timeframeChange: [value: Timeframe]
  exchangeChange: [value: Exchange]
  openIndicators: []
  openChartSettings: []
}>()


const symbolCopied = ref(false)
let symbolCopyTimer: ReturnType<typeof setTimeout> | null = null

const exchangeTriggerRef = ref<HTMLElement | null>(null)
const isExchangeMenuOpen = ref(false)
const exchangeRect = ref<{ top: number; left: number; width: number }>({ top: 0, left: 0, width: 0 })

const marketTypeLabel = (value: Exchange): string => (isSpotExchange(value) ? 'Spot' : 'Futures')

const toggleExchangeMenu = (): void => {
  if (isExchangeMenuOpen.value) {
    isExchangeMenuOpen.value = false
    return
  }
  const trigger = exchangeTriggerRef.value
  if (trigger) {
    const rect = trigger.getBoundingClientRect()
    exchangeRect.value = { top: rect.bottom + 4, left: rect.left, width: rect.width }
  }
  isExchangeMenuOpen.value = true
}

const onExchangeOptionSelect = (option: Exchange): void => {
  isExchangeMenuOpen.value = false
  if (option === props.exchange) return
  emit('exchangeChange', option)
}

const onCopySymbol = async (): Promise<void> => {
  try {
    await navigator.clipboard.writeText(props.item.symbol)
    symbolCopied.value = true
    if (symbolCopyTimer) clearTimeout(symbolCopyTimer)
    symbolCopyTimer = setTimeout(() => {
      symbolCopied.value = false
      symbolCopyTimer = null
    }, 900)
  } catch {}
}

const TF_BTN_PADDING_X = 4
const TF_BTN_BORDER = 1
const TF_FONT = chartFont(500, 13)
const TF_BTN_GAP = 0
const HEAD_PADDING = 10
const ACTIONS_GAP = 8
const COMPACT_TF_HALF_WIDTH = 32

const headerRef = ref<HTMLElement | null>(null)
const symbolWrapRef = ref<HTMLElement | null>(null)
const actionsRef = ref<HTMLElement | null>(null)
const headerWidth = ref(0)
const symbolWrapWidth = ref(0)
const actionsWidth = ref(0)
let headerResizeObserver: ResizeObserver | null = null

const measureHeader = (): void => {
  headerWidth.value = headerRef.value?.clientWidth ?? 0
  symbolWrapWidth.value = symbolWrapRef.value?.offsetWidth ?? 0
  actionsWidth.value = actionsRef.value?.offsetWidth ?? 0
}

onMounted(() => {
  headerResizeObserver = new ResizeObserver(measureHeader)
  for (const el of [headerRef.value, symbolWrapRef.value, actionsRef.value]) {
    if (el) headerResizeObserver.observe(el)
  }
  measureHeader()
})

const hasTimeframeSelector = computed(() => Boolean(
  props.showTimeframeSelector && props.timeframeOptions && props.activeTimeframe && props.getTimeframeLabel,
))

let measureContext: CanvasRenderingContext2D | null = null

const measureLabel = (label: string): number => {
  if (!measureContext) measureContext = document.createElement('canvas').getContext('2d')
  if (!measureContext) return label.length * 8
  measureContext.font = TF_FONT
  return Math.ceil(measureContext.measureText(label).width)
}

const timeframeRowWidth = computed(() => {
  const options = props.timeframeOptions ?? []
  const buttons = options.reduce((sum, tf) =>
    sum + measureLabel(props.getTimeframeLabel?.(tf) ?? tf) + 2 * (TF_BTN_PADDING_X + TF_BTN_BORDER), 0)
  return buttons + Math.max(0, options.length - 1) * TF_BTN_GAP
})

const isCompactTimeframe = computed(() => {
  if (props.isExpanded || !hasTimeframeSelector.value || headerWidth.value === 0) return false
  const sideWidth = HEAD_PADDING / 2 + Math.max(symbolWrapWidth.value, actionsWidth.value) + ACTIONS_GAP
  return headerWidth.value < 2 * sideWidth + timeframeRowWidth.value
})

const isCompactTimeframeInline = computed(() =>
  HEAD_PADDING / 2 + symbolWrapWidth.value + ACTIONS_GAP > headerWidth.value / 2 - COMPACT_TF_HALF_WIDTH)

const compactTimeframeOptions = computed<UiTermSelectOption[]>(() =>
  (props.timeframeOptions ?? []).map((value) => ({ value, label: props.getTimeframeLabel?.(value) ?? value })))

const onCompactTimeframeChange = (value: string): void => {
  const next = props.timeframeOptions?.find((tf) => tf === value)
  if (next) emit('timeframeChange', next)
}

onBeforeUnmount(() => {
  if (symbolCopyTimer) clearTimeout(symbolCopyTimer)
  headerResizeObserver?.disconnect()
  headerResizeObserver = null
})

const { tooltip, showTooltip, hideTooltip } = useFloatingTooltip()

const watchPicker = ref<{ x: number; y: number } | null>(null)

const watchBtnStyle = computed<{ color: string } | undefined>(() =>
  props.watchGroup ? { color: WATCHLIST_GROUP_COLORS[props.watchGroup] } : undefined,
)

const onWatchBtnClick = (e: MouseEvent): void => {
  if (watchPicker.value) {
    watchPicker.value = null
    return
  }
  const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
  watchPicker.value = { x: rect.left, y: rect.bottom + 4 }
}

const onWatchPickerSelect = (group: WatchlistGroup | null): void => {
  emit('setWatchGroup', group)
  watchPicker.value = null
}
</script>

<template>
  <header
    ref="headerRef"
    class="app-page__cell-head"
    :class="{ 'app-page__cell-head_expanded': props.isExpanded }"
  >
    <div class="app-page__cell-head-main">
      <div
        ref="symbolWrapRef"
        class="app-page__symbol-wrap"
      >
        <div
          v-if="props.exchangeOptions && props.exchangeOptions.length > 0"
          class="app-page__symbol-exchange"
        >
          <button
            ref="exchangeTriggerRef"
            type="button"
            class="app-page__symbol-exchange-trigger"
            :class="{ 'app-page__symbol-exchange-trigger_open': isExchangeMenuOpen }"
            :aria-label="`Выбрать биржу. Сейчас ${props.getExchangeLabel(props.exchange)}`"
            :title="props.getExchangeLabel(props.exchange)"
            @click.stop="toggleExchangeMenu"
          >
            <img
              class="app-page__symbol-exchange-logo"
              :src="props.getExchangeLogo(props.exchange)"
              :alt="props.getExchangeLabel(props.exchange)"
              draggable="false"
            >
            <span class="app-page__symbol-exchange-type">{{ marketTypeLabel(props.exchange) }}</span>
            <ChevronDownIcon class="app-page__symbol-exchange-chevron" />
          </button>
          <UiTermPopover
            :open="isExchangeMenuOpen"
            :top="exchangeRect.top"
            :left="exchangeRect.left"
            :min-width="`${exchangeRect.width}px`"
            :padded="false"
            @close="isExchangeMenuOpen = false"
          >
            <UiTermMenuItem
              v-for="option in props.exchangeOptions"
              :key="option"
              :active="option === props.exchange"
              :aria-label="props.getExchangeLabel(option)"
              @click="onExchangeOptionSelect(option)"
            >
              <img
                class="app-page__symbol-exchange-logo"
                :src="props.getExchangeLogo(option)"
                :alt="props.getExchangeLabel(option)"
                draggable="false"
              >
              <span class="app-page__symbol-exchange-option">{{ props.getExchangeLabel(option) }}</span>
            </UiTermMenuItem>
          </UiTermPopover>
        </div>
        <img
          v-else
          class="app-page__symbol-exchange-logo"
          :src="props.getExchangeLogo(props.exchange)"
          :alt="props.getExchangeLabel(props.exchange)"
          draggable="false"
        >
        <button
          type="button"
          class="app-page__symbol"
          :class="{ 'app-page__symbol_copied': symbolCopied }"
          :title="`Скопировать ${props.item.symbol}`"
          @click.stop="void onCopySymbol()"
        >{{ symbolCopied ? 'Скопировано' : props.item.baseAsset }}</button>
      </div>
    </div>
    <div
      v-if="hasTimeframeSelector && isCompactTimeframe"
      class="app-page__cell-head-tf-compact"
      :class="{ 'app-page__cell-head-tf-compact_inline': isCompactTimeframeInline }"
    >
      <UiTermSelect
        :model-value="props.activeTimeframe ?? ''"
        :options="compactTimeframeOptions"
        dense
        @update:model-value="onCompactTimeframeChange"
      />
    </div>
    <div
      v-else-if="hasTimeframeSelector && props.timeframeOptions && props.getTimeframeLabel"
      class="app-page__cell-head-tf tf-switch"
    >
      <button
        v-for="option in props.timeframeOptions"
        :key="option"
        type="button"
        class="tf-switch__btn"
        :class="{ 'tf-switch__btn_active': option === props.activeTimeframe }"
        @click="emit('timeframeChange', option)"
      >
        <span>{{ props.getTimeframeLabel(option) }}</span>
      </button>
    </div>
    <div
      ref="actionsRef"
      class="app-page__cell-head-actions"
    >
      <template v-if="props.isExpanded && !props.hideImpulseControls">
        <button
          type="button"
          class="app-page__chart-toggle-btn"
          :class="{ 'app-page__chart-toggle-btn_active': props.isTwapsActive }"
          aria-label="Toggle twap panel"
          @click="emit('toggleTwaps')"
        >
          TWAP
        </button>
        <button
          v-if="props.exchange === 'binance_futures'"
          type="button"
          class="app-page__chart-toggle-btn"
          :class="{ 'app-page__chart-toggle-btn_active': props.isTapeActive }"
          aria-label="Toggle trade tape"
          @click="emit('toggleTape')"
        >
          Лента
        </button>
      </template>
      <template v-if="props.showChartActions">
        <button
          type="button"
          class="app-page__chart-action-btn"
          aria-label="Настройки индикаторов"
          @click="emit('openIndicators')"
        >
          <svg
            class="app-page__chart-action-icon"
            viewBox="0 0 32 32"
            fill="currentColor"
            aria-hidden="true"
          >
            <polygon points="26 18 24 18 22 21.897 20 18 18 18 20.905 23 18 28 20 28 22 24.201 24 28 26 28 23.098 23 26 18" />
            <path d="M19,6V4H13.9133a1.9906,1.9906,0,0,0-1.9919,1.8188L11.2686,13H7v2h4.0867l-1,11H5v2h5.0867a1.9906,1.9906,0,0,0,1.9919-1.8188L13.0952,15H18V13H13.2769l.6364-7Z" />
          </svg>
          <span>Индикаторы</span>
        </button>
        <button
          type="button"
          class="app-page__chart-action-btn"
          aria-label="Настройки графика"
          @click="emit('openChartSettings')"
        >
          <svg
            class="app-page__chart-action-icon"
            viewBox="0 0 24 24"
            fill="currentColor"
            aria-hidden="true"
          >
            <path
              fill-rule="evenodd"
              clip-rule="evenodd"
              d="M11.078 2.25c-.917 0-1.699.663-1.85 1.567L9.05 4.889c-.02.12-.115.26-.297.348a7.493 7.493 0 0 0-.986.57c-.166.115-.334.126-.45.083L6.3 5.508a1.875 1.875 0 0 0-2.282.819l-.922 1.597a1.875 1.875 0 0 0 .432 2.385l.84.692c.095.078.17.229.154.43a7.598 7.598 0 0 0 0 1.139c.015.2-.059.352-.153.43l-.841.692a1.875 1.875 0 0 0-.432 2.385l.922 1.597a1.875 1.875 0 0 0 2.282.818l1.019-.382c.115-.043.283-.031.45.082.312.214.641.405.985.57.182.088.277.228.297.35l.178 1.071c.151.904.933 1.567 1.85 1.567h1.844c.916 0 1.699-.663 1.85-1.567l.178-1.072c.02-.12.114-.26.297-.349.344-.165.673-.356.985-.57.167-.114.335-.125.45-.082l1.02.382a1.875 1.875 0 0 0 2.28-.819l.923-1.597a1.875 1.875 0 0 0-.432-2.385l-.84-.692c-.095-.078-.17-.229-.154-.43a7.614 7.614 0 0 0 0-1.139c-.016-.2.059-.352.153-.43l.84-.692c.708-.582.891-1.59.433-2.385l-.922-1.597a1.875 1.875 0 0 0-2.282-.818l-1.02.382c-.114.043-.282.031-.449-.083a7.49 7.49 0 0 0-.985-.57c-.183-.087-.277-.227-.297-.348l-.179-1.072a1.875 1.875 0 0 0-1.85-1.567h-1.843ZM12 15.75a3.75 3.75 0 1 0 0-7.5 3.75 3.75 0 0 0 0 7.5Z"
            />
          </svg>
          <span>Настройки графика</span>
        </button>
      </template>
      <button
        type="button"
        class="app-page__watch-btn"
        :class="{ 'app-page__watch-btn_active': props.watchGroup !== null }"
        :style="watchBtnStyle"
        :aria-label="props.watchGroup ? 'Change watchlist group' : 'Add to watchlist'"
        @mouseenter="showTooltip($event, props.watchGroup ? 'Изменить группу' : 'В избранное')"
        @mouseleave="hideTooltip"
        @click.stop="hideTooltip(); onWatchBtnClick($event)"
      >
        <svg
          class="app-page__watch-icon"
          viewBox="0 0 24 24"
          aria-hidden="true"
        >
          <path
            v-if="props.watchGroup"
            fill="currentColor"
            d="M11.48 3.499a.562.562 0 0 1 1.04 0l2.125 5.111a.563.563 0 0 0 .475.345l5.518.442c.499.04.701.663.321.988l-4.204 3.602a.563.563 0 0 0-.182.557l1.285 5.385a.562.562 0 0 1-.84.61l-4.725-2.885a.562.562 0 0 0-.586 0L6.982 20.54a.562.562 0 0 1-.84-.61l1.285-5.386a.562.562 0 0 0-.182-.557l-4.204-3.602a.562.562 0 0 1 .321-.988l5.518-.442a.563.563 0 0 0 .475-.345L11.48 3.5Z"
          />
          <path
            v-else
            fill="none"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
            d="M11.48 3.499a.562.562 0 0 1 1.04 0l2.125 5.111a.563.563 0 0 0 .475.345l5.518.442c.499.04.701.663.321.988l-4.204 3.602a.563.563 0 0 0-.182.557l1.285 5.385a.562.562 0 0 1-.84.61l-4.725-2.885a.562.562 0 0 0-.586 0L6.982 20.54a.562.562 0 0 1-.84-.61l1.285-5.386a.562.562 0 0 0-.182-.557l-4.204-3.602a.562.562 0 0 1 .321-.988l5.518-.442a.563.563 0 0 0 .475-.345L11.48 3.5Z"
          />
        </svg>
      </button>
      <FloatingTooltip
        v-if="tooltip"
        :text="tooltip.text"
        :x="tooltip.x"
        :y="tooltip.y"
      />
      <WatchGroupPicker
        v-if="watchPicker"
        :x="watchPicker.x"
        :y="watchPicker.y"
        :group="props.watchGroup"
        @select="onWatchPickerSelect"
        @close="watchPicker = null"
      />
      <button
        v-if="!props.hideExpandToggle"
        type="button"
        class="app-page__expand-btn"
        :aria-label="props.isExpanded ? 'Close fullscreen chart' : 'Expand chart'"
        @mouseenter="showTooltip($event, props.isExpanded ? 'Свернуть график' : 'Развернуть график')"
        @mouseleave="hideTooltip"
        @click="hideTooltip(); emit('toggleExpand')"
      >
        <svg
          v-if="props.isExpanded"
          class="app-page__expand-icon"
          viewBox="0 0 24 24"
          fill="none"
          aria-hidden="true"
        >
          <path
            d="M9 9L9 4.5M9 9L4.5 9M9 9L3.75 3.75M9 15L9 19.5M9 15L4.5 15M9 15L3.75 20.25M15 9H19.5M15 9V4.5M15 9L20.25 3.75M15 15H19.5M15 15L15 19.5M15 15L20.25 20.25"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
        <svg
          v-else
          class="app-page__expand-icon"
          viewBox="0 0 24 24"
          fill="none"
          aria-hidden="true"
        >
          <path
            d="M3.75 3.75V8.25M3.75 3.75H8.25M3.75 3.75L9 9M3.75 20.25V15.75M3.75 20.25H8.25M3.75 20.25L9 15M20.25 3.75L15.75 3.75M20.25 3.75V8.25M20.25 3.75L15 9M20.25 20.25H15.75M20.25 20.25V15.75M20.25 20.25L15 15"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </button>
    </div>
  </header>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__cell-head {
    position: relative;
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 2px 4px 2px 6px;
    flex-shrink: 0;
    background: var(--app-header-bg);
  }

  & .app-page__cell-head_expanded {
    padding: 4px 6px 4px 8px;

    & .app-page__chart-toggle-btn,
    & .app-page__chart-action-btn,
    & .app-page__symbol-exchange-trigger {
      height: 24px;
      font-size: 12px;
      color: var(--app-text);
    }

    & .app-page__symbol-exchange-trigger {
      padding: 1px 10px 0;
      gap: 7px;
    }

    & .app-page__symbol-exchange-logo {
      width: 16px;
      height: 16px;
    }

    & .app-page__symbol-exchange-chevron {
      width: 13px;
      height: 13px;
    }

    & .app-page__chart-toggle-btn,
    & .app-page__chart-action-btn {
      display: inline-flex;
      align-items: center;
      padding: 0 10px 1px;
      line-height: 1;
    }

    & .app-page__cell-head-tf {
      --tf-switch-height: 24px;
    }

    & .app-page__chart-action-icon {
      width: 15px;
      height: 15px;
    }

    & .app-page__expand-btn,
    & .app-page__watch-btn {
      width: 24px;
      height: 24px;
    }

    & .app-page__expand-icon,
    & .app-page__watch-icon {
      width: 16px;
      height: 16px;
    }

    & .app-page__impulse-vol-control {
      height: 24px;
    }
  }


  & .app-page__cell-head-main {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  & .app-page__cell-head-tf {
    position: absolute;
    left: 50%;
    top: 50%;
    transform: translate(-50%, -50%);
    z-index: 1;
  }

  & .app-page__cell-head-tf-compact {
    --ui-term-select-height: 22px;
    --ui-term-select-font-size: 13px;
    --ui-term-select-border-color: transparent;
    --ui-term-select-border-focus: rgb(var(--app-overlay-rgb) / 16%);
    --ui-term-select-bg: transparent;
    --ui-term-select-bg-hover: rgb(var(--app-overlay-rgb) / 7%);

    position: absolute;
    left: 50%;
    top: 50%;
    transform: translate(-50%, -50%);
    z-index: 1;
  }

  & .app-page__cell-head-tf-compact_inline {
    position: static;
    transform: none;
    margin: 0 auto 0 4px;
  }

  & .app-page__cell-head:not(.app-page__cell-head_expanded) .app-page__cell-head-tf {
    --tf-switch-height: 22px;
    --tf-switch-padding-x: 4px;
    --tf-switch-gap: 0;
  }

  & .app-page__cell-head-actions {
    display: flex;
    align-items: center;
    gap: 4px;
    flex-shrink: 0;
  }

  & .app-page__symbol {
    display: inline-flex;
    align-items: center;
    height: 22px;
    font-family: var(--app-font-terminal);
    font-size: 13px;
    font-weight: 800;
    line-height: 1;
    color: var(--app-text);
    white-space: nowrap;
    background: none;
    border: none;
    padding: 0;
    margin: 0;
    cursor: pointer;
    text-align: left;
    transition: color 0.15s;

    &:hover {
      color: var(--app-accent);
    }
  }

  & .app-page__symbol_copied {
    color: rgb(80 220 150);
  }

  & .app-page__symbol-wrap {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }

  & .app-page__symbol-exchange {
    display: inline-flex;
    align-items: center;
    flex-shrink: 0;
  }

  & .app-page__symbol-exchange-trigger {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 20px;
    padding: 0 7px;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-text);
    font-family: inherit;
    font-size: 11px;
    cursor: pointer;
    outline: none;
    white-space: nowrap;
    transition: background-color 0.15s;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 7%);
    }
  }

  & .app-page__symbol-exchange-trigger_open {
    background: rgb(var(--app-overlay-rgb) / 10%);
  }

  & .app-page__symbol-exchange-type {
    font-size: inherit;
    line-height: 1;
    color: inherit;
    white-space: nowrap;
  }

  & .app-page__symbol-exchange-chevron {
    width: 12px;
    height: 12px;
    flex-shrink: 0;
    pointer-events: none;
    color: var(--app-muted);
  }

  & .app-page__symbol-exchange-option {
    font-size: 12px;
    line-height: 1;
    white-space: nowrap;
  }

  & .app-page__symbol-exchange-logo {
    width: 16px;
    height: 16px;
    display: block;
    object-fit: contain;
    object-position: center;
    flex-shrink: 0;
    user-select: none;
    -webkit-user-select: none;
    pointer-events: none;
  }


  & .app-page__expand-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    padding: 0;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 7%);
      color: var(--app-text);
    }
  }

  & .app-page__expand-icon {
    display: block;
    width: 14px;
    height: 14px;
  }

  & .app-page__impulse-vol-control {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 110px;
    height: 20px;
    padding: 0 6px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: color-mix(in srgb, var(--app-surface), black 8%);
    overflow: hidden;
    user-select: none;
    -webkit-user-select: none;

    &:focus-within {
      border-color: color-mix(in srgb, var(--app-accent), white 22%);
      box-shadow: 0 0 0 1px color-mix(in srgb, var(--app-accent), transparent 72%);
    }
  }

  & .app-page__impulse-vol-bar {
    position: absolute;
    inset: 0 auto 0 0;
    background: var(--app-accent);
    pointer-events: none;
  }

  & .app-page__impulse-vol-label {
    position: relative;
    z-index: 1;
    font-size: 11px;
    color: var(--app-text);
    white-space: nowrap;
    pointer-events: none;
  }

  & .app-page__impulse-vol-value {
    position: relative;
    z-index: 1;
    font-size: 11px;
    color: var(--app-text);
    white-space: nowrap;
    pointer-events: none;
  }

  & .app-page__impulse-vol-range {
    position: absolute;
    inset: 0;
    z-index: 2;
    width: 100%;
    height: 100%;
    margin: 0;
    border: 0;
    opacity: 0;
    cursor: ew-resize;
    appearance: none;
    -webkit-appearance: none;
    background: transparent;

    &:focus {
      outline: none;
    }
  }

  & .app-page__chart-action-btn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 20px;
    padding: 0 7px;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-muted);
    font-size: 11px;
    cursor: pointer;
    user-select: none;
    white-space: nowrap;
    transition: background-color 0.15s;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 7%);
    }
  }

  & .app-page__chart-action-icon {
    width: 13px;
    height: 13px;
    flex-shrink: 0;
  }

  & .app-page__chart-toggle-btn {
    height: 20px;
    padding: 0 6px;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-muted);
    font-size: 11px;
    cursor: pointer;
    user-select: none;
    white-space: nowrap;
    transition: background-color 0.15s;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 7%);
    }
  }

  & .app-page__chart-toggle-btn_active {
    border-color: rgb(var(--app-overlay-rgb) / 12%);
    background: color-mix(in srgb, var(--app-text) 20%, var(--app-surface-solid));
    color: var(--app-text-strong);

    &:hover {
      background: color-mix(in srgb, var(--app-text) 24%, var(--app-surface-solid));
    }
  }

  & .app-page__watch-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    padding: 0;
    flex-shrink: 0;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 7%);
      color: var(--app-text);
    }
  }

  & .app-page__watch-btn_active {
    color: #f59e0b;

    &:hover {
      color: #fbbf24;
    }
  }

  & .app-page__watch-icon {
    width: 16px;
    height: 16px;
    display: block;
    pointer-events: none;
  }
}

.ui-term-popover .app-page__symbol-exchange-logo {
  width: 16px;
  height: 16px;
  display: block;
  object-fit: contain;
}

.ui-term-popover .app-page__symbol-exchange-option {
  line-height: 1;
  white-space: nowrap;
}

.app-page.app-page_mobile {
  & .app-page__cell-head_expanded {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas:
      'main actions'
      'tf tf';
    align-items: center;
    gap: 6px;
    padding: 6px;

    & .app-page__cell-head-main {
      grid-area: main;
      min-width: 0;
      overflow: hidden;
    }

    & .app-page__cell-head-actions {
      grid-area: actions;
      gap: 2px;
    }

    & .app-page__cell-head-tf {
      --tf-switch-height: 30px;
      --tf-switch-padding-x: 2px;
      grid-area: tf;
      position: static;
      transform: none;

      & .tf-switch__btn {
        flex: 1 1 0;
      }
    }

    & .app-page__chart-toggle-btn,
    & .app-page__chart-action-btn,
    & .app-page__symbol-exchange-trigger {
      height: 30px;
    }

    & .app-page__symbol-exchange-trigger {
      padding: 1px 6px 0;
      gap: 5px;
    }

    & .app-page__symbol-exchange-chevron {
      display: none;
    }

    & .app-page__chart-toggle-btn,
    & .app-page__chart-action-btn {
      padding: 0 6px 1px;
    }

    & .app-page__chart-action-btn > span {
      display: none;
    }

    & .app-page__expand-btn,
    & .app-page__watch-btn {
      width: 30px;
      height: 30px;
    }
  }
}
</style>
