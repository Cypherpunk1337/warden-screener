<script setup lang="ts">
import { EXCHANGE_LABELS, EXCHANGE_LOGOS } from '@/shared/lib/exchange'
import { exchangeOptions } from '../model/state'
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import type { Exchange } from '@/shared/api'
import { convertToQwerty } from '@/shared/lib/keyboardLayout'
import binanceExchangeLogo from '@/shared/assets/exchanges/binance-icon.svg'
import { UiTermMenuItem, UiTermPopover, UiTermTooltip } from '@/shared/ui/terminal'
import {
  useSidebarWeights,
  SIDEBAR_WEIGHT_KEYS,
  SIDEBAR_WEIGHT_LABELS,
  SIDEBAR_WEIGHT_OPS,
  SIDEBAR_WEIGHT_OP_SYMBOLS,
  formatWeightValue,
  type WeightedColumnKey,
} from '../model/useSidebarWeights'
import { SIDEBAR_FILTER_RANGES } from '../model/useSidebarFilters'
import SidebarRangeSlider from './SidebarRangeSlider.vue'
import type { WidgetInstance } from '../model/useWorkspaces'

interface ExchangeOption {
  value: Exchange
  label: string
  logo: string
}

const EXCHANGES: ExchangeOption[] = exchangeOptions.map((value) => ({ value, label: EXCHANGE_LABELS[value], logo: EXCHANGE_LOGOS[value] }))

const props = defineProps<{
  widget: WidgetInstance
  searchQuery: string
}>()

const emit = defineEmits<{
  remove: []
  'update:config': [patch: Record<string, unknown>]
  'update:searchQuery': [value: string]
}>()

const isSearchOpen = ref(false)
const searchInputRef = ref<HTMLInputElement | null>(null)

const openSearch = (): void => {
  isSearchOpen.value = true
  void nextTick(() => searchInputRef.value?.focus())
}

const closeSearch = (): void => {
  isSearchOpen.value = false
  if (props.searchQuery !== '') emit('update:searchQuery', '')
}

const toggleSearch = (): void => {
  if (isSearchOpen.value) closeSearch()
  else openSearch()
}

const onSearchInput = (event: Event): void => {
  const value = (event.target as HTMLInputElement).value
  emit('update:searchQuery', convertToQwerty(value).toUpperCase())
}

const exchange = computed<Exchange>(() => {
  const e = props.widget.config?.exchange
  return (typeof e === 'string' && e.length > 0 ? e : 'binance_futures') as Exchange
})

const exchangeLogo = computed<string>(() => {
  const found = EXCHANGES.find((e) => e.value === exchange.value)
  return found?.logo ?? binanceExchangeLogo
})

const exchangeBtnRef = ref<HTMLButtonElement | null>(null)
const dropdownOpen = ref(false)
const dropdownRect = ref<{ top: number; left: number } | null>(null)

const openDropdown = (): void => {
  const btn = exchangeBtnRef.value
  if (!btn) return
  const rect = btn.getBoundingClientRect()
  dropdownRect.value = { top: rect.bottom + 4, left: rect.left }
  dropdownOpen.value = true
}

const closeDropdown = (): void => {
  dropdownOpen.value = false
  dropdownRect.value = null
}

const onSelectExchange = (value: Exchange): void => {
  emit('update:config', { exchange: value })
  closeDropdown()
}

const onDocKeydown = (event: KeyboardEvent): void => {
  if (event.key !== 'Escape') return
  if (dropdownOpen.value) closeDropdown()
  else if (isSettingsOpen.value) closeSettings()
  else if (isSearchOpen.value) closeSearch()
}

const onWindowScroll = (): void => {
  if (dropdownOpen.value) closeDropdown()
}

const { weights, setWeight, getColor, setColor } = useSidebarWeights()

const isSettingsOpen = ref(false)

const openSettings = (): void => {
  isSettingsOpen.value = true
}

const closeSettings = (): void => {
  isSettingsOpen.value = false
}

const onWeightToggle = (key: WeightedColumnKey, event: Event): void => {
  const checked = (event.target as HTMLInputElement).checked
  if (checked) {
    setWeight(key, weights[key] ?? SIDEBAR_FILTER_RANGES[key].indexToValue(0))
  } else {
    setWeight(key, null)
  }
}

const onWeightSlide = (key: WeightedColumnKey, value: number): void => {
  setWeight(key, value)
}

const onColorInput = (key: WeightedColumnKey, event: Event): void => {
  setColor(key, (event.target as HTMLInputElement).value)
}

onMounted(() => {
  document.addEventListener('keydown', onDocKeydown)
  window.addEventListener('scroll', onWindowScroll, true)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onDocKeydown)
  window.removeEventListener('scroll', onWindowScroll, true)
})
</script>

<template>
  <div class="ws-symbol-list-header">
    <UiTermTooltip
      text="Биржа"
      placement="bottom-start"
      class="ws-symbol-list-header__slot"
    >
      <button
        ref="exchangeBtnRef"
        type="button"
        class="ws-symbol-list-header__exchange"
        aria-label="Биржа"
        @mousedown.stop
        @click="openDropdown"
      >
        <img
          :src="exchangeLogo"
          :alt="exchange"
          class="ws-symbol-list-header__exchange-logo"
        >
      </button>
    </UiTermTooltip>
    <template v-if="!isSearchOpen">
      <span class="ws-symbol-list-header__title">Список монет</span>
      <span class="ws-symbol-list-header__spacer"></span>
    </template>
    <input
      v-else
      ref="searchInputRef"
      :value="props.searchQuery"
      type="text"
      class="ws-symbol-list-header__search"
      placeholder="Поиск монеты"
      spellcheck="false"
      autocomplete="off"
      @mousedown.stop
      @input="onSearchInput"
    >
    <button
      type="button"
      class="ws-symbol-list-header__close"
      :class="{ 'ws-symbol-list-header__close_active': isSearchOpen }"
      data-ws-tooltip="Поиск монеты"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Поиск монеты"
      @mousedown.stop
      @click="toggleSearch"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <circle cx="11" cy="11" r="7" />
        <path d="m21 21-4.35-4.35" />
      </svg>
    </button>
    <button
      type="button"
      class="ws-symbol-list-header__close"
      data-ws-tooltip="Настройки"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Настройки виджета"
      @mousedown.stop
      @click="openSettings"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M9.594 3.94c.09-.542.56-.94 1.11-.94h2.593c.55 0 1.02.398 1.11.94l.213 1.281c.063.374.313.686.645.87.074.04.147.083.22.127.325.196.72.257 1.075.124l1.217-.456a1.125 1.125 0 0 1 1.37.49l1.296 2.247a1.125 1.125 0 0 1-.26 1.431l-1.003.827c-.293.241-.438.613-.43.992a7.723 7.723 0 0 1 0 .255c-.008.378.137.75.43.991l1.004.827c.424.35.534.955.26 1.43l-1.298 2.247a1.125 1.125 0 0 1-1.369.491l-1.217-.456c-.355-.133-.75-.072-1.076.124a6.47 6.47 0 0 1-.22.128c-.331.183-.581.495-.644.869l-.213 1.281c-.09.543-.56.94-1.11.94h-2.594c-.55 0-1.019-.398-1.11-.94l-.213-1.281c-.062-.374-.312-.686-.644-.87a6.52 6.52 0 0 1-.22-.127c-.325-.196-.72-.257-1.076-.124l-1.217.456a1.125 1.125 0 0 1-1.369-.49l-1.297-2.247a1.125 1.125 0 0 1 .26-1.431l1.004-.827c.292-.24.437-.613.43-.991a6.932 6.932 0 0 1 0-.255c.007-.38-.138-.751-.43-.992l-1.004-.827a1.125 1.125 0 0 1-.26-1.43l1.297-2.247a1.125 1.125 0 0 1 1.37-.491l1.216.456c.356.133.751.072 1.076-.124.072-.044.146-.086.22-.128.332-.183.582-.495.644-.869l.213-1.281Z" />
        <path d="M15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z" />
      </svg>
    </button>
    <button
      type="button"
      class="ws-symbol-list-header__close"
      data-ws-tooltip="Удалить виджет"
      data-ws-tooltip-placement="bottom-end"
      aria-label="Удалить виджет"
      @mousedown.stop
      @click="emit('remove')"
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

    <UiTermPopover
      :open="dropdownOpen && dropdownRect !== null"
      :top="dropdownRect?.top ?? 0"
      :left="dropdownRect?.left ?? 0"
      @close="closeDropdown"
    >
      <UiTermMenuItem
        v-for="ex in EXCHANGES"
        :key="ex.value"
        :active="ex.value === exchange"
        @click="onSelectExchange(ex.value)"
      >
        <img
          :src="ex.logo"
          :alt="ex.label"
          class="ws-symbol-list-header-dropdown__logo"
        >
        <span>{{ ex.label }}</span>
      </UiTermMenuItem>
    </UiTermPopover>

    <Teleport to="body">
      <Transition name="modal">
        <div
          v-if="isSettingsOpen"
          class="ws-symbol-list-settings-backdrop"
          @click.self="closeSettings"
        >
          <div class="ws-symbol-list-settings">
            <header class="ws-symbol-list-settings__head">
              <h3 class="ws-symbol-list-settings__title">Выделяемые значения</h3>
              <button
                type="button"
                class="ws-symbol-list-settings__close-btn"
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
            <div class="ws-symbol-list-settings__body">
              <div
                v-for="key in SIDEBAR_WEIGHT_KEYS"
                :key="key"
                class="ws-symbol-list-settings__row"
                :class="{ 'ws-symbol-list-settings__row_disabled': weights[key] === undefined }"
              >
                <label class="ws-symbol-list-settings__toggle">
                  <input
                    type="checkbox"
                    class="ws-symbol-list-settings__check"
                    :checked="weights[key] !== undefined"
                    :aria-label="`Включить ${SIDEBAR_WEIGHT_LABELS[key]}`"
                    @change="onWeightToggle(key, $event)"
                  >
                  <span class="ws-symbol-list-settings__label">
                    {{ SIDEBAR_WEIGHT_LABELS[key] }}
                    <span class="ws-symbol-list-settings__op">{{ SIDEBAR_WEIGHT_OP_SYMBOLS[SIDEBAR_WEIGHT_OPS[key]] }}</span>
                  </span>
                </label>
                <SidebarRangeSlider
                  class="ws-symbol-list-settings__slider"
                  :value="weights[key] ?? null"
                  :range="SIDEBAR_FILTER_RANGES[key]"
                  :format-value="(v) => formatWeightValue(key, v)"
                  @update:value="onWeightSlide(key, $event)"
                />
                <label
                  class="ws-symbol-list-settings__color"
                  :style="{ background: getColor(key) }"
                  :aria-label="`Цвет для ${SIDEBAR_WEIGHT_LABELS[key]}`"
                >
                  <input
                    type="color"
                    class="ws-symbol-list-settings__color-input"
                    :value="getColor(key)"
                    @input="onColorInput(key, $event)"
                  >
                </label>
              </div>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-symbol-list-header {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 100%;
  }

  & .ws-symbol-list-header__slot {
    display: inline-flex;
  }

  & .ws-symbol-list-header__exchange {
    display: inline-flex;
    align-items: center;
    padding: 4px;
    border: none;
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    border-radius: var(--app-radius-sm);

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 0.06);
    }
  }

  & .ws-symbol-list-header__exchange-logo {
    width: 18px;
    height: 18px;
    display: block;
  }

  & .ws-symbol-list-header__title {
    font-size: 13px;
    font-weight: 600;
    color: var(--app-text);
    white-space: nowrap;
  }

  & .ws-symbol-list-header__spacer {
    flex: 1;
  }

  & .ws-symbol-list-header__close {
    width: 22px;
    height: 22px;
    padding: 0;
    border: none;
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    border-radius: 6px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    position: relative;
    flex-shrink: 0;

    & > svg {
      width: 14px;
      height: 14px;
      display: block;
    }

    &:hover {
      color: var(--app-text);
      background: var(--app-surface-strong);
    }
  }

  & .ws-symbol-list-header__close_active {
    color: var(--app-accent);

    &:hover {
      color: var(--app-accent);
    }
  }

  & .ws-symbol-list-header__search {
    flex: 1;
    min-width: 0;
    height: 24px;
    padding: 0 8px;
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
    color: var(--app-text);
    font: inherit;
    font-size: 13px;

    &::placeholder {
      color: var(--app-muted);
    }

    &:focus {
      outline: none;
      border-color: var(--app-accent);
    }
  }
}

.ws-symbol-list-header-dropdown__logo {
  width: 18px;
  height: 18px;
}

.ws-symbol-list-settings-backdrop {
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

.ws-symbol-list-settings {
  --grid-separator-color: color-mix(in srgb, var(--app-border), var(--app-contrast) 14%);
  width: 100%;
  max-width: 460px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: 12px;
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.5);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.ws-symbol-list-settings__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
  border-bottom: 1px solid var(--app-border);
}

.ws-symbol-list-settings__title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text);
}

.ws-symbol-list-settings__close-btn {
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

.ws-symbol-list-settings__body {
  padding: 12px 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.ws-symbol-list-settings__row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 5px 8px;
  margin: 0 -8px;
  border-radius: var(--app-radius-sm);
  transition: background 0.1s ease;

  &:hover {
    background: var(--app-surface-strong);
  }
}

.ws-symbol-list-settings__row_disabled {
  & .ws-symbol-list-settings__label,
  & .ws-symbol-list-settings__slider {
    opacity: 0.45;
    pointer-events: none;
  }
}

.ws-symbol-list-settings__toggle {
  display: inline-flex;
  align-items: center;
  align-self: stretch;
  gap: 10px;
  flex: 1 1 auto;
  min-width: 0;
  margin: -5px 0 -5px -8px;
  padding: 5px 0 5px 8px;
  cursor: pointer;
}

.ws-symbol-list-settings__check {
  width: 16px;
  height: 16px;
  margin: 0;
  flex-shrink: 0;
  accent-color: var(--app-accent);
  cursor: pointer;
}

.ws-symbol-list-settings__label {
  flex: 1;
  font-size: 13px;
  color: var(--app-text);
  white-space: nowrap;
}

.ws-symbol-list-settings__op {
  color: var(--app-muted);
  margin-left: 2px;
}

.ws-symbol-list-settings__slider {
  width: 160px;
  flex-shrink: 0;
}

.ws-symbol-list-settings__color {
  width: 32px;
  height: 32px;
  border-radius: 6px;
  border: 1px solid var(--app-border);
  cursor: pointer;
  flex-shrink: 0;
  position: relative;
  overflow: hidden;
}

.ws-symbol-list-settings__color-input {
  position: absolute;
  inset: 0;
  opacity: 0;
  cursor: pointer;
}
</style>
