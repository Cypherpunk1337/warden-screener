<script setup lang="ts">
import { computed } from 'vue'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import type { WidgetInstance } from '../model/useWorkspaces'
import type { DensityOpenPayload } from '../model/density/workspaceContext'
import { UiTermCoinSelect } from '@/shared/ui/terminal'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  remove: []
  'update:config': [patch: Record<string, unknown>]
  'start-link': []
  'open-tigertrade': [payload: DensityOpenPayload]
  'open-vataga': [payload: DensityOpenPayload]
}>()

const coin = computed<string>(() => {
  const ba = props.widget.config?.baseAsset
  return typeof ba === 'string' && ba.length > 0 ? ba : 'BTC'
})

const isLinked = computed<boolean>(() => props.widget.linkedTo !== null)

const filterOpen = computed<boolean>(() => props.widget.config?.twapFilterOpen === true)

const toggleFilter = (): void => {
  emit('update:config', { twapFilterOpen: !filterOpen.value })
}

const { searchIndex, findSymbolByBaseAsset } = useSymbolsData()

const buildPayload = (): DensityOpenPayload => ({
  baseAsset: coin.value,
  sourceExchange: 'binance',
  sourceMarketType: 'futures',
  sourceSymbol: findSymbolByBaseAsset('binance_futures', coin.value) ?? '',
})

const onOpenVataga = (): void => {
  emit('open-vataga', buildPayload())
}

const onOpenTigerTrade = (): void => {
  emit('open-tigertrade', buildPayload())
}

</script>

<template>
  <div class="ws-twap-symbol-header">
    <UiTermCoinSelect
      :model-value="coin"
      :search-index="searchIndex"
      @update:model-value="emit('update:config', { baseAsset: $event })"
    >
      <template #trigger="{ open }">
        <button
          type="button"
          class="ws-twap-symbol-header__coin"
          data-ws-tooltip="Сменить монету"
          data-ws-tooltip-placement="bottom-start"
          aria-label="Сменить монету"
          @click="open"
        >
          <span class="ws-twap-symbol-header__coin-value">{{ coin }}</span>
          <span class="ws-twap-symbol-header__coin-label">TWAP</span>
        </button>
      </template>
    </UiTermCoinSelect>
    <span class="ws-twap-symbol-header__spacer"></span>
    <button
      type="button"
      class="ws-twap-symbol-header__close ws-twap-symbol-header__term ws-twap-symbol-header__term_vataga"
      data-ws-tooltip="Открыть в Vataga.Terminal"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Открыть в Vataga.Terminal"
      @mousedown.stop
      @click="onOpenVataga"
    >
      <svg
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
    </button>
    <button
      type="button"
      class="ws-twap-symbol-header__close ws-twap-symbol-header__term ws-twap-symbol-header__term_tigertrade"
      data-ws-tooltip="Открыть в TigerTrade"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Открыть в TigerTrade"
      @mousedown.stop
      @click="onOpenTigerTrade"
    >
      <svg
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
    </button>
    <button
      type="button"
      class="ws-twap-symbol-header__close"
      :class="{ 'ws-twap-symbol-header__btn_active': isLinked }"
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
      class="ws-twap-symbol-header__close"
      :class="{ 'ws-twap-symbol-header__btn_active': filterOpen }"
      data-ws-tooltip="Фильтры"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Фильтры"
      @mousedown.stop
      @click="toggleFilter"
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
      ><path d="M3 5h18l-7 9v6l-4-2v-4z" /></svg>
    </button>
    <button
      type="button"
      class="ws-twap-symbol-header__close"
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

  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-twap-symbol-header {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 100%;
    padding-left: 4px;
  }

  & .ws-twap-symbol-header__coin {
    display: inline-flex;
    align-items: baseline;
    gap: 6px;
    padding: 4px 8px;
    border: none;
    background: transparent;
    color: var(--app-text);
    cursor: pointer;
    border-radius: var(--app-radius-sm);
    font: inherit;
    position: relative;

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 0.06);
    }
  }

  & .ws-twap-symbol-header__coin-value {
    font-size: 13px;
    font-weight: 600;
  }

  & .ws-twap-symbol-header__coin-label {
    font-size: 11px;
    color: var(--app-muted);
  }

  & .ws-twap-symbol-header__spacer {
    flex: 1;
  }

  & .ws-twap-symbol-header__close {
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

  & .ws-twap-symbol-header__btn_active {
    color: var(--app-accent);
  }

  & .ws-twap-symbol-header__term_vataga {
    color: #0f8bfd;

    &:hover {
      color: #0f8bfd;
    }
  }

  & .ws-twap-symbol-header__term_tigertrade {
    color: #ff8937;

    &:hover {
      color: #ff8937;
    }
  }
}
</style>
