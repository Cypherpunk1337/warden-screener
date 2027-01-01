<script setup lang="ts">
import type { SearchableSymbolGroup } from '@/shared/composables/useSymbolsData'
import SymbolListPicker from '@/shared/ui/symbol-list-picker/ui/SymbolListPicker.vue'

interface Props {
  modelValue: string[]
  searchIndex: SearchableSymbolGroup[]
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:modelValue': [value: string[]]
}>()
</script>

<template>
  <SymbolListPicker
    :model-value="props.modelValue"
    :search-index="props.searchIndex"
    title="Чёрный список"
    tooltip="Монеты из списка не отображаются в списке монет, сетке и поиске. Добавить можно через ПКМ по монете в списке монет или через поле ниже."
    placeholder="Добавить монету"
    remove-aria-prefix="Убрать из чёрного списка:"
    match-mode="symbol"
    @update:model-value="emit('update:modelValue', $event)"
  />
</template>
