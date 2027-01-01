<script setup lang="ts">
import { computed } from 'vue'
import { formatColor, isColorParsable, parseColor } from '../model/color'
import type { VarDescriptor } from '../model/uiKitVars'

const props = defineProps<{
  descriptor: VarDescriptor
  value?: string
}>()

const emit = defineEmits<{
  update: [value: string]
  reset: []
}>()

const current = computed<string>(() => props.value ?? props.descriptor.fallback)

const isChanged = computed<boolean>(() => props.value !== undefined)

const numeric = computed<number>(() => {
  const parsed = Number.parseFloat(current.value)
  return Number.isFinite(parsed) ? parsed : 0
})

const color = computed(() => parseColor(isColorParsable(current.value) ? current.value : '#000000'))

const onColorInput = (event: Event): void => {
  emit('update', formatColor({ hex: (event.target as HTMLInputElement).value, alpha: color.value.alpha }))
}

const onAlphaInput = (event: Event): void => {
  const alpha = Number((event.target as HTMLInputElement).value) / 100
  emit('update', formatColor({ hex: color.value.hex, alpha }))
}

const onLengthInput = (event: Event): void => {
  emit('update', `${(event.target as HTMLInputElement).value}px`)
}

const onNumberInput = (event: Event): void => {
  emit('update', (event.target as HTMLInputElement).value)
}

const onTextInput = (event: Event): void => {
  emit('update', (event.target as HTMLInputElement).value)
}
</script>

<template>
  <div
    class="ui-kit-var"
    :class="{ 'ui-kit-var_changed': isChanged }"
  >
    <span class="ui-kit-var__label">{{ descriptor.label }}</span>

    <template v-if="descriptor.kind === 'color'">
      <input
        type="color"
        class="ui-kit-var__color"
        :value="color.hex"
        @input="onColorInput"
      >
      <input
        type="range"
        class="ui-kit-var__range"
        min="0"
        max="100"
        :value="Math.round(color.alpha * 100)"
        @input="onAlphaInput"
      >
      <span class="ui-kit-var__value">{{ Math.round(color.alpha * 100) }}%</span>
    </template>

    <template v-else-if="descriptor.kind === 'length'">
      <input
        type="range"
        class="ui-kit-var__range ui-kit-var__range_wide"
        :min="descriptor.min ?? 0"
        :max="descriptor.max ?? 32"
        :value="numeric"
        @input="onLengthInput"
      >
      <span class="ui-kit-var__value">{{ numeric }}px</span>
    </template>

    <template v-else-if="descriptor.kind === 'number'">
      <input
        type="range"
        class="ui-kit-var__range ui-kit-var__range_wide"
        :min="descriptor.min ?? 0"
        :max="descriptor.max ?? 100"
        :step="descriptor.step ?? 1"
        :value="numeric"
        @input="onNumberInput"
      >
      <span class="ui-kit-var__value">{{ numeric }}</span>
    </template>

    <input
      v-else
      type="text"
      class="ui-kit-var__text"
      :value="current"
      @input="onTextInput"
    >

    <button
      type="button"
      class="ui-kit-var__reset"
      :disabled="!isChanged"
      aria-label="Сбросить"
      @click="emit('reset')"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2.4"
        stroke-linecap="round"
        aria-hidden="true"
      >
        <path d="M6 18L18 6M6 6l12 12" />
      </svg>
    </button>
  </div>
</template>

<style scoped lang="scss">
.ui-kit-var {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 24px;
}

.ui-kit-var__label {
  width: 108px;
  flex-shrink: 0;
  overflow: hidden;
  color: var(--app-muted);
  font-family: var(--app-font-mono);
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ui-kit-var_changed .ui-kit-var__label {
  color: var(--app-accent);
}

.ui-kit-var__color {
  width: 26px;
  height: 20px;
  padding: 0;
  flex-shrink: 0;
  border: 1px solid var(--app-border);
  border-radius: 4px;
  background: transparent;
  cursor: pointer;
}

.ui-kit-var__range {
  width: 68px;
  flex-shrink: 0;
  accent-color: var(--app-accent);
}

.ui-kit-var__range_wide {
  width: 100px;
}

.ui-kit-var__value {
  width: 42px;
  flex-shrink: 0;
  color: var(--app-text);
  font-family: var(--app-font-mono);
  font-size: 11px;
}

.ui-kit-var__text {
  flex: 1;
  min-width: 0;
  height: 22px;
  padding: 0 6px;
  border: 1px solid var(--app-border);
  border-radius: 4px;
  background: var(--app-bg-soft);
  color: var(--app-text);
  font-family: var(--app-font-mono);
  font-size: 11px;
}

.ui-kit-var__reset {
  width: 18px;
  height: 18px;
  padding: 0;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;

  & > svg {
    width: 10px;
    height: 10px;
  }

  &:hover:not(:disabled) {
    color: var(--app-text);
    background: var(--app-surface-strong);
  }

  &:disabled {
    opacity: 0;
    cursor: default;
  }
}
</style>
