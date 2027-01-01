<script setup lang="ts">
import type { TgChartInterval } from '@/shared/api/types'
import { UiTermSegmented } from '@/shared/ui/terminal'

defineProps<{
  modelValue: TgChartInterval
  testId: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: TgChartInterval]
}>()

const options: readonly { value: TgChartInterval; label: string }[] = [
  { value: '1m', label: '1m' },
  { value: '5m', label: '5m' },
  { value: '15m', label: '15m' },
  { value: '1h', label: '1h' },
  { value: '4h', label: '4h' },
]

const onChange = (value: string): void => {
  const option = options.find((item) => item.value === value)
  if (option) emit('update:modelValue', option.value)
}
</script>

<template>
  <UiTermSegmented
    :data-testid="testId"
    :model-value="modelValue"
    :options="options"
    variant="toggle"
    @update:model-value="onChange"
  />
</template>
