<script setup lang="ts">
import { computed } from 'vue'
import type { Exchange } from '@/shared/api'
import { UiTermMultiSelect, type UiTermMultiSelectOption } from '@/shared/ui/terminal'
import { EXCHANGE_LABELS, EXCHANGE_LOGOS } from '@/shared/lib/exchange'

const props = defineProps<{
  exchanges: readonly Exchange[]
  modelValue: readonly string[]
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string[]]
}>()

const options = computed<UiTermMultiSelectOption[]>(() => props.exchanges.map((key) => ({
  value: key,
  label: EXCHANGE_LABELS[key],
  icon: EXCHANGE_LOGOS[key],
})))
</script>

<template>
  <UiTermMultiSelect
    :model-value="modelValue"
    :options="options"
    placeholder="Все биржи"
    data-testid="scalping-exchanges"
    @update:model-value="emit('update:modelValue', $event)"
  />
</template>
