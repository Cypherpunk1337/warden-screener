<script setup lang="ts">
import { BIG_TRADE_MIN_NOTIONAL_USD, useBigTradeNotificationSettings } from '@/shared/composables/useBigTradeNotificationSettings'
import { UiTermTooltip } from '@/shared/ui/terminal'

const { settings } = useBigTradeNotificationSettings()

const onVolumeChange = (event: Event): void => {
  const raw = Number((event.target as HTMLInputElement).value)
  settings.chart_min_notional_usd = Math.max(BIG_TRADE_MIN_NOTIONAL_USD, Math.floor(Number.isFinite(raw) ? raw : 0))
}

const onMoveChange = (event: Event): void => {
  const raw = Number((event.target as HTMLInputElement).value)
  settings.chart_min_move_percent = Math.max(0, Number.isFinite(raw) ? raw : 0)
}
</script>

<template>
  <div class="bigtrade-controls">
    <UiTermTooltip
      text="Боксы крупных сделок на графике: показываются сделки от указанного объёма и движения цены"
      placement="bottom-end"
    >
      <span class="bigtrade-controls__title">Участники</span>
    </UiTermTooltip>
    <label class="bigtrade-controls__field">
      <span class="bigtrade-controls__label">Объём ≥ $</span>
      <input
        class="bigtrade-controls__input"
        type="number"
        inputmode="numeric"
        :min="BIG_TRADE_MIN_NOTIONAL_USD"
        step="1000"
        :value="settings.chart_min_notional_usd"
        @change="onVolumeChange"
      >
    </label>
    <label class="bigtrade-controls__field">
      <span class="bigtrade-controls__label">Движ. ≥ %</span>
      <input
        class="bigtrade-controls__input bigtrade-controls__input_narrow"
        type="number"
        inputmode="decimal"
        min="0"
        step="0.05"
        :value="settings.chart_min_move_percent"
        @change="onMoveChange"
      >
    </label>
  </div>
</template>

<style scoped lang="scss">
.bigtrade-controls {
  display: flex;
  align-items: center;
  gap: 3px;
  padding: 3px;
  border: 1px solid var(--app-border);
  border-radius: 3px;
  background: color-mix(in srgb, var(--app-surface-solid), transparent 10%);
  pointer-events: auto;
}

.bigtrade-controls__title {
  padding: 0 6px 0 5px;
  color: var(--app-text);
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
  cursor: help;
}

.bigtrade-controls__field {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 22px;
  padding: 0 0 0 6px;
  cursor: text;
}

.bigtrade-controls__label {
  color: color-mix(in srgb, var(--app-text), transparent 25%);
  font-size: 11px;
  white-space: nowrap;
}

.bigtrade-controls__input {
  box-sizing: border-box;
  width: 66px;
  height: 20px;
  padding: 0 6px 2px;
  line-height: 1;
  border: 1px solid transparent;
  border-radius: 2px;
  background: color-mix(in srgb, var(--app-text) 12%, var(--app-surface-solid));
  color: var(--app-text-strong);
  font: inherit;
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  text-align: right;
  appearance: textfield;
  -moz-appearance: textfield;
  transition: border-color 0.12s ease;

  &::-webkit-outer-spin-button,
  &::-webkit-inner-spin-button {
    margin: 0;
    -webkit-appearance: none;
  }

  &:hover {
    border-color: rgb(var(--app-overlay-rgb) / 16%);
  }

  &:focus {
    outline: none;
    border-color: rgb(var(--app-overlay-rgb) / 30%);
    background: color-mix(in srgb, var(--app-text) 16%, var(--app-surface-solid));
  }
}

.bigtrade-controls__input_narrow {
  width: 46px;
}
</style>
