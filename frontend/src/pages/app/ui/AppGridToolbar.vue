<script setup lang="ts">
import { ref, watch } from 'vue'
import { ArrowPathIcon, BellAlertIcon, ChevronDownIcon, FunnelIcon } from '@heroicons/vue/24/outline'
import { UiTermMenuItem, UiTermPager, UiTermPopover, UiTermTooltip } from '@/shared/ui/terminal'
import { isSpotExchange } from '@/shared/lib/exchange'
import type { Exchange } from '@/shared/api'
import type { SortRefreshMode, Timeframe } from '../model/state'

interface Props {
  activeToolbarExchange: Exchange
  exchangeOptions: Exchange[]
  isExchangeMenuOpen: boolean
  sortRefreshMode: SortRefreshMode
  sortRefreshOptions: SortRefreshMode[]
  isSortRefreshMenuOpen: boolean
  getSortRefreshLabel: (mode: SortRefreshMode) => string
  timeframeOptions: Timeframe[]
  activeToolbarTimeframe: Timeframe
  isTimeframeLocked: boolean
  canGoPrev: boolean
  canGoNext: boolean
  pageLabel: string
  isSidebarCollapsed: boolean
  sidebarSymbolCount: number
  sidebarFilterCount: number
  sidebarWatchlistOnly: boolean
  getTimeframeLabel: (value: Timeframe) => string
  getExchangeLabel: (value: Exchange) => string
  getExchangeLogo: (value: Exchange) => string
}

const props = defineProps<Props>()

interface MenuRect {
  top: number
  left: number
  width: number
}

const exchangeTriggerRef = ref<HTMLElement | null>(null)
const sortRefreshTriggerRef = ref<HTMLElement | null>(null)
const exchangeRect = ref<MenuRect>({ top: 0, left: 0, width: 0 })
const sortRefreshRect = ref<MenuRect>({ top: 0, left: 0, width: 0 })

const rectOf = (el: HTMLElement | null): MenuRect => {
  if (!el) return { top: 0, left: 0, width: 0 }
  const rect = el.getBoundingClientRect()
  return { top: rect.bottom + 4, left: rect.left, width: rect.width }
}

watch(() => props.isExchangeMenuOpen, (isOpen) => {
  if (isOpen) exchangeRect.value = rectOf(exchangeTriggerRef.value)
})

watch(() => props.isSortRefreshMenuOpen, (isOpen) => {
  if (isOpen) sortRefreshRect.value = rectOf(sortRefreshTriggerRef.value)
})

const emit = defineEmits<{
  exchangeDropdownToggle: []
  exchangeOptionSelect: [option: Exchange]
  sortRefreshDropdownToggle: []
  sortRefreshOptionSelect: [option: SortRefreshMode]
  manualSortRefresh: []
  timeframeChange: [value: Timeframe]
  prevPage: []
  nextPage: []
  sidebarToggle: []
  searchOpen: []
  customAlertsOpen: []
}>()

</script>

<template>
  <header class="app-page__toolbar">
    <div class="app-page__toolbar-left">
      <UiTermTooltip
        :text="`${props.isSidebarCollapsed ? 'Показать список монет' : 'Скрыть список монет'}. Карта рынка показывает сетку графиков монет из этого списка с его фильтрами и сортировкой`"
        placement="bottom-start"
      >
        <button
          type="button"
          class="app-page__btn app-page__sidebar-toggle"
          :class="{ 'app-page__sidebar-toggle_open': !props.isSidebarCollapsed }"
          :aria-pressed="!props.isSidebarCollapsed"
          aria-label="Список монет"
          data-testid="grid-sidebar-toggle"
          @click="emit('sidebarToggle')"
        >
          <svg
            class="app-page__sidebar-toggle-icon"
            viewBox="0 0 16 16"
            fill="none"
            aria-hidden="true"
          >
            <rect
              x="1.5"
              y="2.5"
              width="13"
              height="11"
              rx="1.5"
              stroke="currentColor"
            />
            <rect
              class="app-page__sidebar-toggle-pane"
              x="2"
              y="3"
              width="4.5"
              height="10"
              rx="1"
            />
            <path
              d="M6.5 3v10"
              stroke="currentColor"
            />
          </svg>
          <span class="app-page__sidebar-toggle-label">Монеты</span>
          <span class="app-page__sidebar-toggle-count">{{ props.sidebarWatchlistOnly ? '★ ' : '' }}{{ props.sidebarSymbolCount }}</span>
          <span
            v-if="props.sidebarFilterCount > 0"
            class="app-page__sidebar-toggle-filters"
            :aria-label="`Активных фильтров: ${props.sidebarFilterCount}`"
          >
            <FunnelIcon class="app-page__sidebar-toggle-filters-icon" />
            {{ props.sidebarFilterCount }}
          </span>
        </button>
      </UiTermTooltip>
      <div class="app-page__exchange-dropdown">
        <UiTermTooltip
          text="Выбрать биржу"
          placement="bottom-center"
        >
          <button
            ref="exchangeTriggerRef"
            type="button"
            class="app-page__exchange-trigger app-page__exchange-trigger_toolbar"
            :aria-label="`Select exchange. Current: ${props.getExchangeLabel(props.activeToolbarExchange)}`"
            @click="emit('exchangeDropdownToggle')"
          >
            <span class="app-page__exchange-value">
              <img
                class="app-page__exchange-logo"
                :src="props.getExchangeLogo(props.activeToolbarExchange)"
                :alt="props.getExchangeLabel(props.activeToolbarExchange)"
                draggable="false"
              >
              <span class="app-page__exchange-label">{{ isSpotExchange(props.activeToolbarExchange) ? 'Spot' : 'Futures' }}</span>
            </span>
            <ChevronDownIcon class="app-page__exchange-trigger-chevron" />
          </button>
        </UiTermTooltip>
      </div>

      <UiTermPopover
        :open="props.isExchangeMenuOpen"
        :top="exchangeRect.top"
        :left="exchangeRect.left"
        :min-width="`${exchangeRect.width}px`"
        :padded="false"
        @close="emit('exchangeDropdownToggle')"
      >
        <UiTermMenuItem
          v-for="option in props.exchangeOptions"
          :key="option"
          :active="option === props.activeToolbarExchange"
          :aria-label="props.getExchangeLabel(option)"
          @click="emit('exchangeOptionSelect', option)"
        >
          <img
            class="app-page__exchange-logo"
            :src="props.getExchangeLogo(option)"
            :alt="props.getExchangeLabel(option)"
            draggable="false"
          >
          <span class="app-page__exchange-label">{{ props.getExchangeLabel(option) }}</span>
        </UiTermMenuItem>
      </UiTermPopover>
      <UiTermTooltip
        text="Поиск монеты — или просто начните печатать"
        placement="bottom-center"
      >
        <button
          type="button"
          class="app-page__btn app-page__search-btn"
          aria-label="Поиск монеты"
          data-testid="grid-search-open"
          @click="emit('searchOpen')"
        >
          <svg
            class="app-page__search-icon"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            aria-hidden="true"
          >
            <circle
              cx="10.75"
              cy="10.75"
              r="6"
            />
            <path d="M15.25 15.25 19.5 19.5" />
          </svg>
        </button>
      </UiTermTooltip>
    </div>

    <div class="app-page__toolbar-center">
      <div class="app-page__timeframes tf-switch">
        <button
          v-for="option in props.timeframeOptions"
          :key="option"
          type="button"
          class="app-page__tf-btn tf-switch__btn"
          :class="{
            'tf-switch__btn_active': option === props.activeToolbarTimeframe,
          }"
          :disabled="props.isTimeframeLocked"
          @click="emit('timeframeChange', option)"
        >
          <span>{{ props.getTimeframeLabel(option) }}</span>
        </button>
      </div>
    </div>

    <div class="app-page__toolbar-right">
      <UiTermTooltip
        text="Комбо-алерты"
        placement="bottom-center"
      >
        <button
          type="button"
          class="app-page__custom-alerts-btn"
          aria-label="Комбо-алерты"
          @click="emit('customAlertsOpen')"
        >
          <BellAlertIcon class="app-page__custom-alerts-icon" />
        </button>
      </UiTermTooltip>
      <div class="app-page__sort-refresh-group">
        <UiTermTooltip
          text="Обновить список"
          placement="bottom-center"
        >
          <button
            type="button"
            class="app-page__sort-refresh-btn"
            aria-label="Обновить список"
            @click="emit('manualSortRefresh')"
          >
            <ArrowPathIcon class="app-page__sort-refresh-icon" />
          </button>
        </UiTermTooltip>
        <div class="app-page__sort-refresh-dropdown">
          <UiTermTooltip
            text="Выбрать частоту автообновления сортировки"
            placement="bottom-center"
          >
            <button
              ref="sortRefreshTriggerRef"
              type="button"
              class="app-page__sort-refresh-trigger"
              :aria-label="`Автообновление сортировки: ${props.getSortRefreshLabel(props.sortRefreshMode)}`"
              @click="emit('sortRefreshDropdownToggle')"
            >
              <span class="app-page__sort-refresh-trigger-value">{{ props.getSortRefreshLabel(props.sortRefreshMode) }}</span>
              <ChevronDownIcon class="app-page__sort-refresh-trigger-chevron" />
            </button>
          </UiTermTooltip>
        </div>

        <UiTermPopover
          :open="props.isSortRefreshMenuOpen"
          :top="sortRefreshRect.top"
          :left="sortRefreshRect.left"
          :min-width="`${sortRefreshRect.width}px`"
          :padded="false"
          @close="emit('sortRefreshDropdownToggle')"
        >
          <UiTermMenuItem
            v-for="option in props.sortRefreshOptions"
            :key="option"
            :active="option === props.sortRefreshMode"
            @click="emit('sortRefreshOptionSelect', option)"
          >
            {{ props.getSortRefreshLabel(option) }}
          </UiTermMenuItem>
        </UiTermPopover>
      </div>
      <UiTermPager
        class="app-page__pager"
        :label="props.pageLabel"
        :can-go-prev="props.canGoPrev"
        :can-go-next="props.canGoNext"
        prev-title="Перейти на предыдущую страницу"
        next-title="Перейти на следующую страницу"
        @prev="emit('prevPage')"
        @next="emit('nextPage')"
      />
    </div>
  </header>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__toolbar {
    --control-height: 24px;
    position: relative;
    z-index: 70;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
    align-items: center;
    gap: 8px;
    margin: 3px 3px 0;
    padding: 4px 4px;
    flex-shrink: 0;
    border: 1px solid var(--app-border);
    border-radius: 3px;
    background: var(--app-surface-solid);
    font-size: 14px;
  }

  & .app-page__toolbar button,
  & .app-page__toolbar input {
    line-height: 1;
  }

  & .app-page__sidebar-toggle > span,
  & .app-page__sidebar-toggle-icon,
  & .app-page__exchange-label,
  & .app-page__tf-btn > span {
    position: relative;
    top: -1px;
  }

  & .app-page__toolbar-left,
  & .app-page__toolbar-center,
  & .app-page__toolbar-right {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }

  & .app-page__toolbar-left {
    justify-self: start;
  }

  & .app-page__toolbar-center {
    justify-self: center;
  }

  & .app-page__toolbar-right {
    justify-self: end;
  }

  & .app-page__btn,
  & .app-page__sort-btn {
    height: var(--control-height);
    padding: 0 10px;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    white-space: nowrap;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    box-sizing: border-box;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  & .app-page__search-btn {
    width: var(--control-height);
    padding: 0;
  }

  & .app-page__search-icon {
    display: block;
    width: 16px;
    height: 16px;
    color: var(--app-muted);
  }

  & .app-page__search-btn:hover .app-page__search-icon {
    color: var(--app-text);
  }

  & .app-page__sidebar-toggle {
    gap: 6px;
    padding: 0 8px;
    transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
  }

  & .app-page__sidebar-toggle-icon {
    width: 15px;
    height: 15px;
    flex-shrink: 0;
    color: var(--app-muted);
  }

  & .app-page__sidebar-toggle-pane {
    fill: transparent;
    transition: fill 0.15s ease;
  }

  & .app-page__sidebar-toggle-count {
    color: var(--app-muted);
    font-size: 11px;
    font-variant-numeric: tabular-nums;
  }

  & .app-page__sidebar-toggle-filters {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    color: var(--app-muted);
    font-size: 11px;
    font-variant-numeric: tabular-nums;
  }

  & .app-page__sidebar-toggle-filters-icon {
    position: relative;
    top: 1px;
    width: 12px;
    height: 12px;
  }

  & .app-page__sidebar-toggle_open {
    border-color: transparent;
    background: rgb(var(--app-overlay-rgb) / 10%);

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 14%);
    }

    & .app-page__sidebar-toggle-icon {
      color: var(--app-text);
    }

    & .app-page__sidebar-toggle-pane {
      fill: currentColor;
    }

    & .app-page__sidebar-toggle-count {
      color: var(--app-muted);
    }
  }

  & .app-page__sort-btn_active {
    background: var(--app-accent);
    border-color: var(--app-accent);
    color: #fff;

    &:hover {
      background: var(--app-accent-strong);
    }
  }

  & .app-page__timeframes {
    --tf-switch-height: var(--control-height);
  }

  & .app-page__sort-refresh-group {
    display: inline-flex;
    align-items: center;
    gap: 0;
  }

  & .app-page__custom-alerts-btn {
    height: var(--control-height);
    width: var(--control-height);
    padding: 0;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    box-sizing: border-box;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  & .app-page__custom-alerts-icon {
    width: 14px;
    height: 14px;
    flex-shrink: 0;
    pointer-events: none;
  }

  & .app-page__sort-refresh-btn {
    height: var(--control-height);
    width: var(--control-height);
    padding: 0;
    border: 1px solid transparent;
    border-right: 0;
    border-radius: var(--app-radius-sm) 0 0 var(--app-radius-sm);
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    box-sizing: border-box;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  & .app-page__sort-refresh-icon {
    width: 14px;
    height: 14px;
    flex-shrink: 0;
    pointer-events: none;
  }

  & .app-page__sort-refresh-dropdown {
    position: relative;
  }

  & .app-page__sort-refresh-trigger {
    height: var(--control-height);
    padding: 0 8px 0 10px;
    border: 1px solid transparent;
    border-radius: 0 var(--app-radius-sm) var(--app-radius-sm) 0;
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    white-space: nowrap;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    box-sizing: border-box;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  & .app-page__sort-refresh-trigger-value {
    position: relative;
    top: -1px;
    color: var(--app-text);
  }

  & .app-page__sort-refresh-trigger-chevron {
    width: 12px;
    height: 12px;
    flex-shrink: 0;
    pointer-events: none;
    color: var(--app-muted);
  }

  & .app-page__exchange-dropdown {
    position: relative;
    margin-left: 4px;
    --exchange-item-height: var(--control-height);
    --exchange-item-width: 104px;
    width: var(--exchange-item-width);
    height: var(--control-height);
    display: flex;
    align-items: center;
  }

  & .app-page__exchange-dropdown > .ui-term-tooltip {
    width: 100%;
  }

  & .app-page__exchange-trigger {
    width: 100%;
    height: var(--exchange-item-height);
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-text);
    display: inline-flex;
    align-items: center;
    cursor: pointer;
    justify-content: center;
    padding: 0;
    box-sizing: border-box;
    outline: none;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  & .app-page__exchange-trigger_toolbar {
    justify-content: flex-start;
    padding: 0 8px;
    gap: 4px;
    background: transparent;

    &:hover {
      background: var(--app-surface-strong);
    }
  }

  & .app-page__exchange-trigger-chevron {
    width: 12px;
    height: 12px;
    flex-shrink: 0;
    pointer-events: none;
    color: var(--app-muted);
  }

  & .app-page__exchange-value {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr);
    align-items: center;
    column-gap: 8px;
    min-width: 0;
  }

  & .app-page__exchange-trigger_toolbar .app-page__exchange-value {
    grid-template-columns: 16px max-content;
    width: max-content;
    flex: 0 0 auto;
  }

  & .app-page__exchange-value .app-page__exchange-logo {
    width: 16px;
    height: 16px;
  }

  & .app-page__exchange-label {
    font-size: 14px;
    line-height: 1;
    color: var(--app-text);
    white-space: nowrap;
  }

  & .app-page__exchange-logo {
    width: 16px;
    height: 16px;
    display: block;
    object-fit: contain;
    object-position: center;
    user-select: none;
    -webkit-user-select: none;
    pointer-events: none;
  }

  & .app-page__exchange-trigger:focus-visible {
    outline: none;
  }

  & .app-page__tf-btn {
    position: relative;

    &[data-tooltip]:hover::after {
      content: attr(data-tooltip);
      position: absolute;
      top: calc(100% + 6px);
      left: 50%;
      transform: translateX(-50%);
      padding: 4px 8px;
      border-radius: var(--app-radius-sm);
      background: var(--app-surface-strong);
      border: 1px solid var(--app-border);
      color: var(--app-text);
      font-size: 11px;
      line-height: 1.35;
      white-space: nowrap;
      pointer-events: none;
      z-index: 100;
    }
  }

  & .app-page__pager {
    --ui-term-pager-gap: 0;
    --ui-term-pager-radius: 0;
    --ui-term-pager-color: var(--app-text);
    --ui-term-pager-button-size: 20px;
    --ui-term-pager-label-width: 0;
    height: var(--control-height);
    width: 88px;
    min-width: 88px;
    flex: 0 0 88px;
    max-width: 88px;
    border: 1px solid transparent;
    border-radius: var(--app-radius-sm);

    & .ui-term-pager__button {
      align-self: stretch;
      height: 100%;
      flex: 0 0 20px;
    }

    & .ui-term-pager__label {
      flex: 1;
    }
  }
}

.app-page.app-page_mobile {
  & .app-page__toolbar {
    --control-height: 32px;
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas:
      'left right'
      'center center';
    row-gap: 4px;
    column-gap: 6px;
  }

  & .app-page__toolbar-left {
    grid-area: left;
    gap: 2px;
  }

  & .app-page__toolbar-center {
    grid-area: center;
    justify-self: stretch;
  }

  & .app-page__toolbar-right {
    grid-area: right;
  }

  & .app-page__custom-alerts-btn,
  & .app-page__sort-refresh-group,
  & .app-page__pager {
    display: none;
  }

  & .app-page__exchange-dropdown {
    margin-left: 0;
  }

  & .app-page__timeframes {
    --tf-switch-height: 30px;
    width: 100%;

    & .tf-switch__btn {
      flex: 1 1 0;
    }
  }
}

.ui-term-popover .app-page__exchange-label {
  font-size: 14px;
  line-height: 1;
  color: var(--app-text);
  white-space: nowrap;
}

.ui-term-popover .app-page__exchange-logo {
  width: 16px;
  height: 16px;
  display: block;
  object-fit: contain;
  object-position: center;
  user-select: none;
  pointer-events: none;
}
</style>
