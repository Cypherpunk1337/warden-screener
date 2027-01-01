<script setup lang="ts">
import { UiTermCoinSelect, UiTermMenuItem, UiTermPopover } from '@/shared/ui/terminal'
import { computed, ref } from 'vue'
import { orderBookSettingsOpen } from '../model/orderbook/uiState'
import {
  OB_MARKETS,
  obMarketDef,
  obMarketKey,
  useOrderBookSymbols,
  type ObExchangeId,
  type ObMarket,
  type ObMarketKey,
} from '../model/orderbook/markets'
import binanceLogo from '@/shared/assets/exchanges/binance-icon.svg'
import type { WidgetInstance } from '../model/useWorkspaces'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  remove: []
  'update:config': [patch: Record<string, unknown>]
  'start-link': []
  duplicate: []
}>()

const MARKET_LABEL: Record<ObMarket, string> = { futures: 'Фьючерсы', spot: 'Спот' }
const MARKET_LETTER: Record<ObMarket, string> = { futures: 'F', spot: 'S' }

const coin = computed<string>(() => {
  const ba = props.widget.config?.baseAsset
  return typeof ba === 'string' && ba.length > 0 ? ba : ''
})

const isLinked = computed<boolean>(() => props.widget.linkedTo !== null)

const settingsOpen = computed<boolean>(() => orderBookSettingsOpen[props.widget.id] === true)

const toggleSettings = (): void => {
  orderBookSettingsOpen[props.widget.id] = !orderBookSettingsOpen[props.widget.id]
}

const obSymbols = useOrderBookSymbols()

const activeKey = computed<ObMarketKey | ''>(() => {
  const ex = props.widget.config?.exchange
  return typeof ex === 'string' ? (ex as ObMarketKey) : ''
})

const activeDef = computed(() => (activeKey.value ? obMarketDef(activeKey.value) : undefined))
const currentMarket = computed<ObMarket>(() => activeDef.value?.market ?? 'futures')
const currentExchange = computed<ObExchangeId>(() => activeDef.value?.exchange ?? 'binance')

const availableKeys = computed<ObMarketKey[]>(() =>
  coin.value ? obSymbols.availableMarketKeys(coin.value) : [],
)

const availableMarkets = computed<ObMarket[]>(() => {
  const set = new Set<ObMarket>()
  for (const key of availableKeys.value) {
    const def = obMarketDef(key)
    if (def) set.add(def.market)
  }
  return (['futures', 'spot'] as ObMarket[]).filter((m) => set.has(m))
})

const availableExchanges = computed(() =>
  OB_MARKETS.filter((m) => m.market === currentMarket.value && availableKeys.value.includes(m.key)),
)

const exchangeLogo = computed<string>(() => activeDef.value?.logo ?? binanceLogo)

const setMarket = (market: ObMarket): void => {
  if (market === currentMarket.value) return
  const key = obMarketKey(currentExchange.value, market)
  if (key) emit('update:config', { exchange: key })
}

const otherMarket = computed<ObMarket>(() => (currentMarket.value === 'futures' ? 'spot' : 'futures'))
const canToggleMarket = computed<boolean>(() => availableMarkets.value.includes(otherMarket.value))
const marketLetter = computed<string>(() => MARKET_LETTER[currentMarket.value])

const toggleMarket = (): void => {
  if (canToggleMarket.value) setMarket(otherMarket.value)
}

const exchangeBtnRef = ref<HTMLButtonElement | null>(null)
const exchangeOpen = ref(false)
const exchangeRect = ref<{ top: number; left: number } | null>(null)

const openExchangeDropdown = (): void => {
  const btn = exchangeBtnRef.value
  if (!btn) return
  const rect = btn.getBoundingClientRect()
  exchangeRect.value = { top: rect.bottom + 4, left: rect.left }
  exchangeOpen.value = true
}

const closeExchangeDropdown = (): void => {
  exchangeOpen.value = false
  exchangeRect.value = null
}

const onSelectExchange = (exchangeId: ObExchangeId): void => {
  const key = obMarketKey(exchangeId, currentMarket.value)
  if (key && key !== activeKey.value) emit('update:config', { exchange: key })
  closeExchangeDropdown()
}

</script>

<template>
  <div class="ws-orderbook-header">
    <button
      v-if="availableExchanges.length > 0"
      ref="exchangeBtnRef"
      type="button"
      class="ws-orderbook-header__exchange"
      data-ws-tooltip="Биржа"
      data-ws-tooltip-placement="bottom-start"
      aria-label="Биржа"
      @mousedown.stop
      @click="openExchangeDropdown"
    >
      <img
        :src="exchangeLogo"
        alt=""
        class="ws-orderbook-header__exchange-logo"
      >
    </button>

    <button
      v-if="availableKeys.length > 0"
      type="button"
      class="ws-orderbook-header__market"
      :class="{ 'ws-orderbook-header__market_disabled': !canToggleMarket }"
      :data-ws-tooltip="canToggleMarket ? `Переключить на ${MARKET_LABEL[otherMarket]}` : MARKET_LABEL[currentMarket]"
      data-ws-tooltip-placement="bottom-start"
      @mousedown.stop
      @click="toggleMarket"
    >{{ marketLetter }}</button>

    <UiTermCoinSelect
      :model-value="coin"
      :search="obSymbols.searchBaseAssets"
      @update:model-value="emit('update:config', { baseAsset: $event })"
    >
      <template #trigger="{ open }">
        <button
          type="button"
          class="ws-orderbook-header__coin"
          data-ws-tooltip="Сменить монету"
          data-ws-tooltip-placement="bottom-start"
          aria-label="Сменить монету"
          @click="open"
        >
          <span
            v-if="coin"
            class="ws-orderbook-header__coin-value"
          >{{ coin }}</span>
          <span
            v-else
            class="ws-orderbook-header__coin-placeholder"
          >Монета</span>
        </button>
      </template>
    </UiTermCoinSelect>

    <span class="ws-orderbook-header__spacer"></span>

    <button
      type="button"
      class="ws-orderbook-header__btn"
      :class="{ 'ws-orderbook-header__btn_active': isLinked }"
      :data-ws-tooltip="isLinked ? 'Сменить связь' : 'Связать с виджетом'"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Связать с виджетом"
      @mousedown.stop
      @click="emit('start-link')"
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
        <path d="M10 13a5 5 0 0 0 7.07 0l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
        <path d="M14 11a5 5 0 0 0-7.07 0l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
      </svg>
    </button>
    <button
      type="button"
      class="ws-orderbook-header__btn"
      data-ws-tooltip="Дублировать виджет"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Дублировать виджет"
      @mousedown.stop
      @click="emit('duplicate')"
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
        <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
        <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
      </svg>
    </button>
    <button
      type="button"
      class="ws-orderbook-header__btn"
      :class="{ 'ws-orderbook-header__btn_active': settingsOpen }"
      data-ws-tooltip="Настройки"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Настройки"
      @mousedown.stop
      @click="toggleSettings"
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
      class="ws-orderbook-header__btn"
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
      :open="exchangeOpen && exchangeRect !== null"
      :top="exchangeRect?.top ?? 0"
      :left="exchangeRect?.left ?? 0"
      @close="closeExchangeDropdown"
    >
      <UiTermMenuItem
        v-for="opt in availableExchanges"
        :key="opt.key"
        :active="opt.key === activeKey"
        @click="onSelectExchange(opt.exchange)"
      >
        <img
          :src="opt.logo"
          alt=""
          class="ws-orderbook-exchange-dropdown__logo"
        >
        <span>{{ opt.label }}</span>
      </UiTermMenuItem>
    </UiTermPopover>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-orderbook-header {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 100%;
    padding-left: 4px;
  }

  & .ws-orderbook-header__coin {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 8px;
    border: none;
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    border-radius: var(--app-radius-sm);
    font: inherit;
    line-height: 1;
    position: relative;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 0.06);
    }
  }

  & .ws-orderbook-header__coin-value {
    font-size: 13px;
    font-weight: 600;
  }

  & .ws-orderbook-header__coin-placeholder {
    font-size: 13px;
    font-weight: 600;
    color: var(--app-muted);
  }

  & .ws-orderbook-header__coin-label {
    font-size: 11px;
    color: var(--app-muted);
  }

  & .ws-orderbook-header__exchange {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    padding: 4px;
    border: none;
    border-radius: var(--app-radius-sm);
    background: transparent;
    cursor: pointer;
    position: relative;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 0.06);
    }
  }

  & .ws-orderbook-header__exchange-logo {
    width: 18px;
    height: 18px;
    object-fit: contain;
    display: block;
  }

  & .ws-orderbook-header__market {
    min-width: 22px;
    padding: 2px 6px;
    border: 1px solid var(--app-border);
    border-radius: 5px;
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    font: inherit;
    font-size: 11px;
    font-weight: 600;
    position: relative;

    &:hover {
      color: var(--app-accent);
      border-color: var(--app-accent);
    }
  }

  & .ws-orderbook-header__market_disabled {
    color: var(--app-muted);
    cursor: default;

    &:hover {
      color: var(--app-muted);
      border-color: var(--app-border);
    }
  }

  & .ws-orderbook-header__spacer {
    flex: 1;
  }

  & .ws-orderbook-header__btn {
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

  & .ws-orderbook-header__btn_active {
    color: var(--app-accent);
  }
}





.ws-orderbook-exchange-dropdown__logo {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
  display: block;
  object-fit: contain;
}
</style>
