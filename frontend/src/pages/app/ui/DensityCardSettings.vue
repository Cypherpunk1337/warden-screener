<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive } from 'vue'
import IconEye from '@/shared/ui/icon-eye/ui/IconEye.vue'
import { UiTermFillSlider, UiTermNumberInput, UiTermTooltip } from '@/shared/ui/terminal'
import { DENSITY_EXCHANGES } from '../model/density/exchanges'
import { densityVolMax, type SymbolOverride } from '../model/density/legacySettings'

const VOL_STEP = 100_000

const props = defineProps<{
  override: SymbolOverride
  serverBaseSize: number
  isHeavyweight: boolean
  globalTier1Multiplier: number
  globalTier2Multiplier: number
}>()

const emit = defineEmits<{
  save: [override: SymbolOverride]
  'delete': []
  'close': []
}>()

const draft = reactive<SymbolOverride>({
  baseAsset: props.override.baseAsset,
  minSizeSpot: props.override.minSizeSpot,
  minSizeFutures: props.override.minSizeFutures,
  visible: props.override.visible,
  exchanges: [...props.override.exchanges],
  tier1Multiplier: props.override.tier1Multiplier,
  tier2Multiplier: props.override.tier2Multiplier,
})

const onTierMultInput = (tier: 1 | 2, value: number | null): void => {
  if (value === null) {
    if (tier === 1) draft.tier1Multiplier = null
    else draft.tier2Multiplier = null
    return
  }
  if (value <= 0) return
  const clamped = Math.max(1, Math.round(value))
  if (tier === 1) draft.tier1Multiplier = clamped
  else draft.tier2Multiplier = clamped
}

const volMin = computed(() => Math.max(VOL_STEP, Math.ceil(props.serverBaseSize / VOL_STEP) * VOL_STEP))
const volMax = computed(() => densityVolMax(volMin.value, props.isHeavyweight))
const formatVol = (value: number): string => {
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1).replace(/\.0$/, '')}M$`
  return `${Math.round(value / 1_000)}K$`
}

const handleVolInput = (market: 'spot' | 'futures', value: number): void => {
  if (market === 'spot') draft.minSizeSpot = value
  else draft.minSizeFutures = value
}

const toggleExchange = (exchangeId: string, marketType: string): void => {
  const key = `${exchangeId}:${marketType}`
  const idx = draft.exchanges.indexOf(key)
  if (idx >= 0) {
    draft.exchanges.splice(idx, 1)
  } else {
    draft.exchanges.push(key)
  }
}

const isExchangeChecked = (exchangeId: string, marketType: string): boolean =>
  draft.exchanges.includes(`${exchangeId}:${marketType}`)

const handleClose = (): void => {
  emit('save', { ...draft, exchanges: [...draft.exchanges] })
  emit('close')
}

const handleBackdropClick = (event: MouseEvent): void => {
  if ((event.target as HTMLElement).classList.contains('density-card-settings')) {
    emit('close')
  }
}

const handleKeydown = (event: KeyboardEvent): void => {
  if (event.key === 'Escape') {
    emit('close')
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
  <div
    class="density-card-settings"
    @click="handleBackdropClick"
  >
    <div class="density-card-settings__panel">
      <header class="density-card-settings__header">
        <h3 class="density-card-settings__title">
          {{ draft.baseAsset }}
        </h3>
        <div class="density-card-settings__header-actions">
          <UiTermTooltip
            :text="draft.visible ? 'Скрыть монету' : 'Показать монету'"
            placement="bottom-end"
          >
            <button
              type="button"
              class="density-card-settings__close"
              @click="draft.visible = !draft.visible"
            >
              <IconEye
                class="density-card-settings__visibility-icon"
                :closed="!draft.visible"
              />
            </button>
          </UiTermTooltip>
          <button
            type="button"
            class="density-card-settings__close"
            @click="emit('close')"
          >
          <svg
            viewBox="0 0 24 24"
            class="density-card-settings__close-icon"
          >
            <path
              fill="currentColor"
              d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"
            />
          </svg>
        </button>
        </div>
      </header>

      <div class="density-card-settings__body">
        <div class="density-card-settings__field">
          <span class="density-card-settings__label">Базовая плотность</span>
          <div class="density-card-settings__vol-grid">
            <div class="density-card-settings__vol-col">
              <span class="density-card-settings__vol-tag">Спот</span>
              <UiTermFillSlider
                class="density-card-settings__vol-control"
                :model-value="draft.minSizeSpot"
                :min="volMin"
                :max="volMax"
                :step="VOL_STEP"
                :value-label="formatVol(draft.minSizeSpot)"
                @update:model-value="handleVolInput('spot', $event)"
              />
            </div>
            <div class="density-card-settings__vol-col">
              <span class="density-card-settings__vol-tag">Фьючерс</span>
              <UiTermFillSlider
                class="density-card-settings__vol-control"
                :model-value="draft.minSizeFutures"
                :min="volMin"
                :max="volMax"
                :step="VOL_STEP"
                :value-label="formatVol(draft.minSizeFutures)"
                @update:model-value="handleVolInput('futures', $event)"
              />
            </div>
          </div>
        </div>

        <div class="density-card-settings__mults">
          <div class="density-card-settings__field density-card-settings__field_mult">
            <span class="density-card-settings__label">Средняя плотность</span>
            <UiTermNumberInput
              class="density-card-settings__mult-input"
              :model-value="draft.tier1Multiplier"
              :min="1"
              :step="1"
              :placeholder="`×${props.globalTier1Multiplier}`"
              @update:model-value="onTierMultInput(1, $event)"
            />
          </div>
          <div class="density-card-settings__field density-card-settings__field_mult">
            <span class="density-card-settings__label">Большая плотность</span>
            <UiTermNumberInput
              class="density-card-settings__mult-input"
              :model-value="draft.tier2Multiplier"
              :min="1"
              :step="1"
              :placeholder="`×${props.globalTier2Multiplier}`"
              @update:model-value="onTierMultInput(2, $event)"
            />
          </div>
        </div>

        <div class="density-card-settings__section">
          <span class="density-card-settings__label">Биржи</span>
          <div class="density-card-settings__exchanges">
            <div
              v-for="exchange in DENSITY_EXCHANGES"
              :key="exchange.id"
              class="density-card-settings__exchange"
            >
              <img
                :src="exchange.logo"
                :alt="exchange.label"
                class="density-card-settings__logo"
              >
              <label
                v-for="market in exchange.markets"
                :key="market.type"
                class="density-card-settings__market"
              >
                <span
                  class="density-card-settings__checkbox"
                  :class="{ 'density-card-settings__checkbox_checked': isExchangeChecked(exchange.id, market.type) }"
                  @click.prevent="toggleExchange(exchange.id, market.type)"
                >
                  <svg
                    v-if="isExchangeChecked(exchange.id, market.type)"
                    viewBox="0 0 16 16"
                    class="density-card-settings__check-icon"
                  >
                    <path
                      fill="currentColor"
                      d="M13.3 4.3a1 1 0 0 1 0 1.4l-6 6a1 1 0 0 1-1.4 0l-3-3a1 1 0 1 1 1.4-1.4L6.5 9.6l5.3-5.3a1 1 0 0 1 1.4 0z"
                    />
                  </svg>
                </span>
                <span class="density-card-settings__market-label">{{ market.label }}</span>
              </label>
            </div>
          </div>
        </div>
      </div>

      <footer class="density-card-settings__footer">
        <button
          type="button"
          class="density-card-settings__delete"
          @click="emit('delete')"
        >
          Удалить настройку
        </button>
        <button
          type="button"
          class="density-card-settings__save-btn"
          @click="handleClose"
        >
          Сохранить
        </button>
      </footer>
    </div>
  </div>
</template>

<style lang="scss">
.density-card-settings {
  position: fixed;
  inset: 0;
  z-index: 200;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgb(0 0 0 / 55%);
  backdrop-filter: blur(2px);
}

.density-card-settings__panel {
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-lg);
  box-shadow: 0 16px 48px rgb(0 0 0 / 40%);
  display: flex;
  flex-direction: column;
  min-width: 380px;
  max-width: 480px;
  overflow: hidden;
}

.density-card-settings__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 16px;
  border-bottom: 1px solid var(--app-border);
}

.density-card-settings__title {
  margin: 0;
  font-size: 1rem;
  font-weight: 700;
  letter-spacing: 0.04em;
}

.density-card-settings__close {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
}

.density-card-settings__close:hover {
  color: var(--app-text);
  background: var(--app-bg-soft);
}

.density-card-settings__close-icon {
  width: 16px;
  height: 16px;
}

.density-card-settings__header-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.density-card-settings__visibility-icon {
  width: 16px;
  height: 16px;
}

.density-card-settings__body {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.density-card-settings__row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.density-card-settings__section {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.density-card-settings__label {
  font-size: 0.82rem;
  font-weight: 600;
  color: var(--app-text);
}

.density-card-settings__field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.density-card-settings__mults {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.density-card-settings__vol-grid {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.density-card-settings__vol-col {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.density-card-settings__vol-tag {
  font-size: 0.72rem;
  font-weight: 600;
  color: var(--app-muted);
}

.density-card-settings__field_mult {
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.density-card-settings__mult-input {
  --ui-term-number-input-height: 28px;
  --ui-term-number-input-padding: 0 8px;
  --ui-term-number-input-font-size: 0.82rem;
  --ui-term-number-input-bg: color-mix(in srgb, var(--app-surface), #000 8%);
  width: 76px;
}

.density-card-settings__vol-control {
  --ui-term-fill-slider-font-size: 0.82rem;
  --ui-term-fill-slider-bg: color-mix(in srgb, var(--app-surface), #000 8%);
}

.density-card-settings__exchanges {
  display: grid;
  grid-template-columns: repeat(3, auto);
  gap: 8px 20px;
}

.density-card-settings__exchange {
  display: flex;
  align-items: center;
  gap: 6px;
}

.density-card-settings__logo {
  width: 18px;
  height: 18px;
  flex-shrink: 0;
}

.density-card-settings__market {
  display: flex;
  align-items: center;
  gap: 4px;
  cursor: pointer;
  user-select: none;
}

.density-card-settings__checkbox {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-bg-soft);
  color: transparent;
  cursor: pointer;
  transition: background 0.15s, border-color 0.15s, color 0.15s;
}

.density-card-settings__checkbox:hover {
  border-color: var(--app-muted);
}

.density-card-settings__checkbox_checked {
  background: var(--app-accent);
  border-color: var(--app-accent);
  color: #fff;
}

.density-card-settings__check-icon {
  width: 10px;
  height: 10px;
}

.density-card-settings__market-label {
  font-size: 0.72rem;
  font-weight: 600;
  color: var(--app-muted);
  letter-spacing: 0.04em;
}

.density-card-settings__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 16px;
  border-top: 1px solid var(--app-border);
}

.density-card-settings__delete {
  border: none;
  background: transparent;
  color: var(--app-muted);
  font-size: 0.78rem;
  cursor: pointer;
  padding: 4px 0;
}

.density-card-settings__delete:hover {
  color: rgb(230 100 110);
}

.density-card-settings__save-btn {
  height: 30px;
  border: 1px solid var(--app-accent);
  border-radius: var(--app-radius-sm);
  background: var(--app-accent);
  color: #fff;
  padding: 0 16px;
  font-size: 0.82rem;
  font-weight: 600;
  cursor: pointer;
}

.density-card-settings__save-btn:hover {
  background: color-mix(in srgb, var(--app-accent), white 12%);
}
</style>
