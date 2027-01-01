<script setup lang="ts">
import type { Exchange } from '@/shared/api'
import { openInTigerTradeOrNotify } from '@/shared/lib/tigertrade'
import { EXCHANGE_FILTER_MAP } from '@/shared/lib/exchange'

interface Props {
  exchange: Exchange
  symbol: string
  linkGroup: string
  tooltipPlacement?: 'right' | 'bottom-end'
}

const props = defineProps<Props>()
</script>

<template>
  <button
    type="button"
    class="tigertrade-button"
    :class="{ 'tigertrade-button_tooltip-bottom-end': props.tooltipPlacement === 'bottom-end' }"
    data-tooltip="Открыть в TigerTrade"
    @click.stop="void openInTigerTradeOrNotify(EXCHANGE_FILTER_MAP[props.exchange].exchange, EXCHANGE_FILTER_MAP[props.exchange].market_type, props.symbol, props.linkGroup)"
  >
    <svg
      class="tigertrade-button__icon"
      viewBox="101 116 309 280"
      aria-hidden="true"
    >
      <path
        d="M248.587 178.404L155.887 116H355.107L262.402 178.404C258.227 181.215 252.763 181.215 248.587 178.404Z"
        fill="currentColor"
      />
      <path
        d="M410.086 268.73V214.835L368.368 242.928C361.549 247.52 357.46 255.2 357.46 263.417V317.312L399.178 289.219C405.998 284.627 410.086 276.947 410.086 268.73Z"
        fill="currentColor"
      />
      <path
        d="M264.286 336.789L323.542 396H187.544L246.801 336.789C251.629 331.964 259.457 331.964 264.286 336.789Z"
        fill="currentColor"
      />
      <path
        d="M153.521 317.247V263.352C153.521 255.135 149.432 247.455 142.612 242.863L101 214.841V268.736C101 276.954 105.089 284.633 111.908 289.226L153.521 317.247Z"
        fill="currentColor"
      />
      <path
        d="M410.086 169.901V116.006L288.719 197.735C277.637 205.197 270.993 217.677 270.993 231.03V283.838C270.993 290.391 273.598 296.675 278.235 301.309L326.628 349.665V342.823H326.609V255.624C326.609 245.371 331.726 235.786 340.27 230.036L399.178 190.39C405.998 185.798 410.086 178.118 410.086 169.901Z"
        fill="currentColor"
      />
      <path
        d="M240.084 283.847C240.084 290.4 237.479 296.685 232.842 301.319L184.448 349.675V281.066L184.372 281.014V270.984L184.448 271.035V255.634C184.448 245.384 179.334 235.801 170.795 230.051L111.908 190.397C105.089 185.805 101 178.125 101 169.907V116.013L222.358 197.735C233.44 205.197 240.084 217.677 240.084 231.03V283.847Z"
        fill="currentColor"
      />
    </svg>
  </button>
</template>

<style scoped lang="scss">
.tigertrade-button {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  background: var(--app-bg, #18181b);
  border: 1px solid rgba(255, 137, 55, 0.75);
  border-radius: var(--app-radius-sm);
  color: #ff8937;
  cursor: pointer;
  pointer-events: auto;
  transition: border-color 0.15s;

  &:hover {
    border-color: #ff8937;
  }

  &:active {
    background: rgba(255, 137, 55, 0.15);
    border-color: #ff8937;
  }

  &::after {
    content: attr(data-tooltip);
    position: absolute;
    left: calc(100% + 6px);
    top: 50%;
    transform: translateY(-50%);
    padding: 3px 6px;
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong, #2a2a2e);
    border: 1px solid var(--app-border, #333);
    color: var(--app-text, #e2e8f0);
    font-size: 11px;
    white-space: nowrap;
    pointer-events: none;
    opacity: 0;
    z-index: 30;
    transition: opacity 0.1s ease;
  }

  &:hover:not(:focus)::after {
    opacity: 1;
  }

  &__icon {
    width: 13px;
    height: 13px;
    display: block;
  }

  &_tooltip-bottom-end::after {
    left: auto;
    right: 0;
    top: calc(100% + 6px);
    transform: none;
  }

  @container chart-cell (height < 300px) {
    &::after {
      left: 0;
      top: calc(100% + 6px);
      transform: none;
    }
  }
}
</style>
