<script setup lang="ts">
import { ref, watch } from 'vue'
import type { TrendAlertDirection } from '@/shared/lib/charts/drawings'

interface Props {
  drawingId: string
  symbol: string
  exchangeLabel: string
  initialDirection: TrendAlertDirection | null
  hasAlert: boolean
}

const props = defineProps<Props>()

const emit = defineEmits<{
  (event: 'save', payload: { drawingId: string; direction: TrendAlertDirection }): void
  (event: 'remove', drawingId: string): void
  (event: 'close'): void
}>()

const direction = ref<TrendAlertDirection>(props.initialDirection ?? 'cross_up')

watch(
  () => props.drawingId,
  () => {
    direction.value = props.initialDirection ?? 'cross_up'
  },
)

const onSave = (): void => {
  emit('save', { drawingId: props.drawingId, direction: direction.value })
}

const onRemove = (): void => {
  emit('remove', props.drawingId)
}

const onClose = (): void => {
  emit('close')
}
</script>

<template>
  <div
    class="trend-alert-modal"
    @click.self="onClose"
  >
    <div class="trend-alert-modal__content">
      <button
        type="button"
        class="trend-alert-modal__close"
        @click="onClose"
      >
        ×
      </button>
      <div class="trend-alert-modal__head">
        <h2 class="trend-alert-modal__title">
          Алерт на трендовой
        </h2>
        <div class="trend-alert-modal__meta">
          <span class="trend-alert-modal__symbol">{{ props.symbol }}</span>
          <span class="trend-alert-modal__sep">·</span>
          <span class="trend-alert-modal__exchange">{{ props.exchangeLabel }}</span>
        </div>
      </div>
      <div class="trend-alert-modal__options">
        <label
          class="trend-alert-modal__option"
          :class="{ 'trend-alert-modal__option_active': direction === 'cross_up' }"
        >
          <input
            v-model="direction"
            type="radio"
            value="cross_up"
            class="trend-alert-modal__radio"
          >
          <span class="trend-alert-modal__arrow trend-alert-modal__arrow_up">↗</span>
          <span class="trend-alert-modal__option-text">Пересечение вверх</span>
        </label>
        <label
          class="trend-alert-modal__option"
          :class="{ 'trend-alert-modal__option_active': direction === 'cross_down' }"
        >
          <input
            v-model="direction"
            type="radio"
            value="cross_down"
            class="trend-alert-modal__radio"
          >
          <span class="trend-alert-modal__arrow trend-alert-modal__arrow_down">↘</span>
          <span class="trend-alert-modal__option-text">Пересечение вниз</span>
        </label>
      </div>
      <div class="trend-alert-modal__footer">
        <button
          v-if="props.hasAlert"
          type="button"
          class="trend-alert-modal__btn trend-alert-modal__btn_danger"
          @click="onRemove"
        >
          Удалить алерт
        </button>
        <div class="trend-alert-modal__footer-right">
          <button
            type="button"
            class="trend-alert-modal__btn trend-alert-modal__btn_secondary"
            @click="onClose"
          >
            Отмена
          </button>
          <button
            type="button"
            class="trend-alert-modal__btn trend-alert-modal__btn_primary"
            @click="onSave"
          >
            Сохранить
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.trend-alert-modal {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgb(0 0 0 / 60%);

  &__content {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 16px;
    width: min(100%, 440px);
    padding: 24px;
    border: 1px solid rgb(var(--app-overlay-rgb) / 8%);
    border-radius: 16px;
    background: var(--app-bg-soft);
  }

  &__close {
    position: absolute;
    top: 10px;
    right: 10px;
    width: 28px;
    height: 28px;
    border: none;
    border-radius: 50%;
    background: transparent;
    color: var(--app-muted);
    font-size: 1.2rem;
    cursor: pointer;

    &:hover {
      color: var(--app-text);
    }
  }

  &__head {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  &__title {
    margin: 0;
    color: var(--app-text);
    font-family: sans-serif;
    font-size: 1.15rem;
    font-weight: 700;
  }

  &__meta {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--app-muted);
    font-family: sans-serif;
    font-size: 0.85rem;
    font-variant-numeric: tabular-nums;
  }

  &__symbol {
    color: var(--app-text);
    font-weight: 600;
  }

  &__sep {
    opacity: 0.5;
  }

  &__options {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  &__option {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 14px 16px;
    border: 1.5px solid rgb(var(--app-overlay-rgb) / 8%);
    border-radius: 12px;
    background: rgb(var(--app-overlay-rgb) / 2%);
    cursor: pointer;
    transition: border-color 0.12s ease, background-color 0.12s ease;

    &:hover {
      border-color: rgb(var(--app-overlay-rgb) / 22%);
    }
  }

  &__option_active {
    border-color: var(--app-accent);
    background: color-mix(in srgb, var(--app-accent), transparent 92%);
  }

  &__radio {
    appearance: none;
    width: 0;
    height: 0;
    margin: 0;
    padding: 0;
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }

  &__arrow {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    font-size: 22px;
    font-weight: 700;
    line-height: 1;
  }

  &__arrow_up {
    color: #22c55e;
  }

  &__arrow_down {
    color: #ef4444;
  }

  &__option-text {
    color: var(--app-text);
    font-family: sans-serif;
    font-size: 0.92rem;
    font-weight: 500;
  }

  &__footer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    margin-top: 4px;
  }

  &__footer-right {
    display: flex;
    gap: 8px;
    margin-left: auto;
  }

  &__btn {
    padding: 9px 16px;
    border: 1px solid rgb(var(--app-overlay-rgb) / 8%);
    border-radius: 10px;
    background: transparent;
    color: var(--app-text);
    font-family: sans-serif;
    font-size: 0.88rem;
    font-weight: 600;
    cursor: pointer;
  }

  &__btn_primary {
    background: var(--app-accent);
    border-color: var(--app-accent);
    color: #0a0a0b;

    &:hover {
      background: var(--app-accent-strong);
    }
  }

  &__btn_secondary {
    background: transparent;
    color: var(--app-text);

    &:hover {
      color: var(--app-text);
      border-color: rgb(var(--app-overlay-rgb) / 22%);
    }
  }

  &__btn_danger {
    background: transparent;
    color: var(--app-danger, #ef4444);
    border-color: color-mix(in srgb, var(--app-danger, #ef4444), transparent 70%);

    &:hover {
      background: color-mix(in srgb, var(--app-danger, #ef4444), transparent 88%);
      border-color: var(--app-danger, #ef4444);
    }
  }
}
</style>
