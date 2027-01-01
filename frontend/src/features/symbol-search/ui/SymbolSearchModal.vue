<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { Exchange } from '@/shared/api'
import { UiTermEmptyState, UiTermTextInput } from '@/shared/ui/terminal'
import type { SearchableSymbolGroup } from '@/shared/composables/useSymbolsData'
import type { WatchlistGroup } from '@/shared/composables/useWatchlist'
import { convertToQwerty } from '../model/qwerty'
import { useRecentMarkets } from '../model/useRecentMarkets'
import { useSymbolSearch, type SymbolSearchMarket } from '../model/useSymbolSearch'
import SymbolSearchAssetList from './SymbolSearchAssetList.vue'
import SymbolSearchMarketList from './SymbolSearchMarketList.vue'

const props = defineProps<{
  modelValue: boolean
  exchange: Exchange
  searchIndex: SearchableSymbolGroup[]
  watchlist: Record<string, WatchlistGroup>
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  'select': [payload: { symbol: string; exchange: Exchange }]
}>()

const query = ref('')
const activeAssetIndex = ref(0)
const activeMarketIndex = ref(0)
const activePane = ref<'assets' | 'markets'>('assets')
const inputRef = ref<InstanceType<typeof UiTermTextInput> | null>(null)
const modalRef = ref<HTMLElement | null>(null)

const isOpen = computed({
  get: () => props.modelValue,
  set: (value) => emit('update:modelValue', value),
})

const { rememberMarket } = useRecentMarkets()

const { sections, flatAssets, watchGroupOf, assetWatchGroup, defaultMarket } = useSymbolSearch({
  searchIndex: computed(() => props.searchIndex),
  query,
  exchange: computed(() => props.exchange),
  watchlist: computed(() => props.watchlist),
})

const activeAsset = computed(() => flatAssets.value[activeAssetIndex.value] ?? null)
const activeMarkets = computed<SymbolSearchMarket[]>(() => activeAsset.value?.markets ?? [])
const hasResults = computed(() => flatAssets.value.length > 0)
const isSearching = computed(() => query.value.trim().length > 0)

const scrollActiveIntoView = async (): Promise<void> => {
  await nextTick()
  const root = modalRef.value
  if (!root) return
  const selector = activePane.value === 'assets'
    ? `[data-asset-index="${activeAssetIndex.value}"]`
    : `[data-market-index="${activeMarketIndex.value}"]`
  root.querySelector(selector)?.scrollIntoView({ block: 'nearest' })
}

const handleClose = (): void => {
  isOpen.value = false
  query.value = ''
}

const handleSelect = (market: SymbolSearchMarket): void => {
  rememberMarket(market.symbol, market.exchange)
  emit('select', { symbol: market.symbol, exchange: market.exchange })
  isOpen.value = false
  query.value = ''
}

const openAsset = (index: number): void => {
  const asset = flatAssets.value[index]
  if (!asset) return
  const market = defaultMarket(asset)
  if (market) handleSelect(market)
}

const onAssetSelect = (index: number): void => {
  activeAssetIndex.value = index
  activePane.value = 'assets'
  void scrollActiveIntoView()
}

const onMarketSelect = (index: number): void => {
  const market = activeMarkets.value[index]
  if (market) handleSelect(market)
}

const onQueryUpdate = (value: string): void => {
  query.value = convertToQwerty(value).toUpperCase()
}

const moveAsset = (delta: number): void => {
  if (flatAssets.value.length === 0) return
  const next = activeAssetIndex.value + delta
  activeAssetIndex.value = Math.min(Math.max(next, 0), flatAssets.value.length - 1)
  void scrollActiveIntoView()
}

const moveMarket = (delta: number): void => {
  if (activeMarkets.value.length === 0) return
  const next = activeMarketIndex.value + delta
  activeMarketIndex.value = Math.min(Math.max(next, 0), activeMarkets.value.length - 1)
  void scrollActiveIntoView()
}

const focusMarkets = (): void => {
  if (activeMarkets.value.length === 0) return
  activePane.value = 'markets'
  activeMarketIndex.value = 0
  void scrollActiveIntoView()
}

const focusAssets = (): void => {
  activePane.value = 'assets'
  void scrollActiveIntoView()
}

const onKeydown = (event: KeyboardEvent): void => {
  const input = event.target instanceof HTMLInputElement ? event.target : null
  const caretAtStart = input === null || (input.selectionStart === 0 && input.selectionEnd === 0)
  const caretAtEnd = input === null
    || (input.selectionStart === input.value.length && input.selectionEnd === input.value.length)

  if (event.key === 'Escape') {
    event.stopPropagation()
    handleClose()
    return
  }

  if (event.key === 'ArrowDown') {
    event.preventDefault()
    if (activePane.value === 'assets') moveAsset(1)
    else moveMarket(1)
    return
  }

  if (event.key === 'ArrowUp') {
    event.preventDefault()
    if (activePane.value === 'assets') moveAsset(-1)
    else moveMarket(-1)
    return
  }

  if (event.key === 'Tab') {
    event.preventDefault()
    if (event.shiftKey) focusAssets()
    else focusMarkets()
    return
  }

  if (event.key === 'ArrowRight' && caretAtEnd && activePane.value === 'assets') {
    event.preventDefault()
    focusMarkets()
    return
  }

  if (event.key === 'ArrowLeft' && caretAtStart && activePane.value === 'markets') {
    event.preventDefault()
    focusAssets()
    return
  }

  if (event.key === 'Enter') {
    event.preventDefault()
    if (activePane.value === 'markets') onMarketSelect(activeMarketIndex.value)
    else openAsset(activeAssetIndex.value)
  }
}

watch(() => flatAssets.value, () => {
  activeAssetIndex.value = 0
  activeMarketIndex.value = 0
  activePane.value = 'assets'
})

watch(() => activeAssetIndex.value, () => {
  activeMarketIndex.value = 0
})

watch(() => isOpen.value, async (opened) => {
  query.value = ''
  activeAssetIndex.value = 0
  activeMarketIndex.value = 0
  activePane.value = 'assets'
  if (!opened) return
  await nextTick()
  inputRef.value?.focus()
})
</script>

<template>
  <Teleport to="body">
    <Transition name="modal">
      <div
        v-if="isOpen"
        class="symbol-search-modal__overlay"
        @click="handleClose"
      >
        <div
          ref="modalRef"
          class="symbol-search-modal"
          @click.stop
          @keydown="onKeydown"
        >
          <div class="symbol-search-modal__header">
            <svg
              class="symbol-search-modal__icon"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
            >
              <circle
                cx="11"
                cy="11"
                r="7"
              />
              <path d="M20 20l-3.5-3.5" />
            </svg>
            <UiTermTextInput
              ref="inputRef"
              class="symbol-search-modal__input"
              :model-value="query"
              placeholder="Тикер или базовый актив"
              @update:model-value="onQueryUpdate"
            />
            <button
              class="symbol-search-modal__close"
              type="button"
              @click="handleClose"
            >
              ✕
            </button>
          </div>

          <div
            v-if="hasResults"
            class="symbol-search-modal__panes"
          >
            <SymbolSearchAssetList
              :sections="sections"
              :active-index="activeAssetIndex"
              :asset-watch-group="assetWatchGroup"
              @select="onAssetSelect"
              @open="openAsset"
            />
            <SymbolSearchMarketList
              :markets="activeMarkets"
              :active-index="activeMarketIndex"
              :focused="activePane === 'markets'"
              :current-exchange="exchange"
              :watch-group-of="watchGroupOf"
              @select="onMarketSelect"
            />
          </div>

          <UiTermEmptyState
            v-else-if="isSearching"
            class="symbol-search-modal__empty"
            title="Ничего не найдено"
            hint="Проверьте тикер или очистите фильтр чёрного списка"
          />

          <UiTermEmptyState
            v-else
            class="symbol-search-modal__empty"
            title="Начните вводить тикер"
            hint="Здесь появятся недавние рынки и монеты из вотчлиста"
          />

          <div class="symbol-search-modal__footer">
            <span><span class="symbol-search-modal__key">↑↓</span> актив</span>
            <span><span class="symbol-search-modal__key">→</span> к рынкам</span>
            <span><span class="symbol-search-modal__key">Enter</span> открыть</span>
            <span><span class="symbol-search-modal__key">Esc</span> закрыть</span>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style lang="scss" scoped>
.symbol-search-modal__overlay {
  position: fixed;
  inset: 0;
  z-index: 9999;
  display: flex;
  align-items: flex-start;
  justify-content: center;
  padding-top: 80px;
  background: rgb(0 0 0 / 60%);
  backdrop-filter: blur(2px);
}

.symbol-search-modal {
  width: 100%;
  max-width: 520px;
  margin: 0 16px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-lg);
  box-shadow: var(--app-shadow-hard);
  max-height: 80vh;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.symbol-search-modal__header {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-bottom: 1px solid var(--app-border);
}

.symbol-search-modal__icon {
  width: 15px;
  height: 15px;
  flex: 0 0 auto;
  color: var(--app-muted);
}

.symbol-search-modal__input {
  --ui-term-text-input-height: 30px;
  --ui-term-text-input-font-size: 14px;
  --ui-term-text-input-bg: transparent;
  --ui-term-text-input-border-color: transparent;
  --ui-term-text-input-border-focus: transparent;

  flex: 1 1 auto;
  letter-spacing: 0.04em;
}

.symbol-search-modal__close {
  width: 28px;
  height: 28px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-muted);
  font-size: 14px;
  cursor: pointer;

  &:hover {
    background: var(--app-surface-strong);
    color: var(--app-text);
  }
}

.symbol-search-modal__panes {
  flex: 1 1 auto;
  min-height: 0;
  display: grid;
  grid-template-columns: 180px minmax(0, 1fr);
}

.symbol-search-modal__empty {
  flex: 1 1 auto;
  padding: 32px 16px;
}

.symbol-search-modal__footer {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 8px 12px;
  border-top: 1px solid var(--app-border);
  background: var(--app-bg-soft);
  font-size: 11px;
  color: var(--app-muted);

  span {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
}

.symbol-search-modal__key {
  font-family: var(--app-font-mono);
  font-size: 10px;
  line-height: 1;
  padding: 2px 5px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
}

@media (max-width: 600px) {
  .symbol-search-modal__panes {
    grid-template-columns: 128px minmax(0, 1fr);
  }

  .symbol-search-modal__footer {
    display: none;
  }
}
</style>
