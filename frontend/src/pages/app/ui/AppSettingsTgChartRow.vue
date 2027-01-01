<script setup lang="ts">
import type { TgChartInterval, TgChartPreference } from '@/shared/api/types'
import AppSettingsTgChartInterval from './AppSettingsTgChartInterval.vue'

const props = defineProps<{
  modelValue: TgChartPreference
  testId: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: TgChartPreference]
}>()

const onEnabledChange = (event: Event): void => {
  if (event.target instanceof HTMLInputElement) {
    emit('update:modelValue', { ...props.modelValue, enabled: event.target.checked })
  }
}

const onIntervalChange = (interval: TgChartInterval): void => {
  emit('update:modelValue', { ...props.modelValue, interval })
}
</script>

<template>
  <label class="app-page__settings-row">
    <span class="app-page__settings-label">Показывать график в сообщении бота</span>
    <input
      class="app-page__settings-checkbox"
      type="checkbox"
      :data-testid="`${props.testId}-enabled`"
      :checked="props.modelValue.enabled"
      @change="onEnabledChange"
    >
  </label>
  <div
    v-if="props.modelValue.enabled"
    class="app-page__settings-row app-page__settings-row_stack"
  >
    <span class="app-page__settings-label">Таймфрейм графика</span>
    <AppSettingsTgChartInterval
      :model-value="props.modelValue.interval"
      :test-id="`${props.testId}-interval`"
      @update:model-value="onIntervalChange"
    />
  </div>
</template>
