<script setup lang="ts">
withDefaults(defineProps<{
  label: string
  type: 'text' | 'range' | 'select' | 'toggle'
  modelValue: string | number | boolean
  options?: readonly string[]
  min?: number
  max?: number
}>(), {
  options: () => [],
  min: 0,
  max: 100,
})

const emit = defineEmits<{
  'update:modelValue': [value: string | number | boolean]
}>()

const onInput = (event: Event): void => {
  const target = event.target as HTMLInputElement | HTMLSelectElement
  if (target instanceof HTMLInputElement && target.type === 'checkbox') {
    emit('update:modelValue', target.checked)
    return
  }
  emit('update:modelValue', target.value)
}
</script>

<template>
  <label class="ui-kit-control">
    <span class="ui-kit-control__label">{{ label }}</span>
    <select
      v-if="type === 'select'"
      class="ui-kit-control__select"
      :value="modelValue"
      @change="onInput"
    >
      <option
        v-for="option in options"
        :key="option"
        :value="option"
      >{{ option }}</option>
    </select>
    <input
      v-else-if="type === 'toggle'"
      type="checkbox"
      class="ui-kit-control__checkbox"
      :checked="Boolean(modelValue)"
      @change="onInput"
    >
    <span
      v-else-if="type === 'range'"
      class="ui-kit-control__range"
    >
      <input
        type="range"
        :min="min"
        :max="max"
        :value="modelValue"
        @input="onInput"
      >
      <span class="ui-kit-control__value">{{ modelValue }}</span>
    </span>
    <input
      v-else
      type="text"
      class="ui-kit-control__text"
      :value="modelValue"
      @input="onInput"
    >
  </label>
</template>

<style scoped lang="scss">
.ui-kit-control {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 26px;
}

.ui-kit-control__label {
  color: var(--app-muted);
  font-size: 12px;
  white-space: nowrap;
}

.ui-kit-control__select,
.ui-kit-control__text {
  width: 160px;
  height: 24px;
  padding: 0 6px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-bg-soft);
  color: var(--app-text);
  font-family: inherit;
  font-size: 12px;
}

.ui-kit-control__checkbox {
  width: 16px;
  height: 16px;
  margin: 0;
  accent-color: var(--app-accent);
  cursor: pointer;
}

.ui-kit-control__range {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.ui-kit-control__value {
  width: 24px;
  color: var(--app-text);
  font-family: var(--app-font-mono);
  font-size: 11px;
  text-align: right;
}
</style>
