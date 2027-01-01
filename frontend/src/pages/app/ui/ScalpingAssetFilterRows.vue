<script setup lang="ts">
import SymbolListPicker from '@/shared/ui/symbol-list-picker/ui/SymbolListPicker.vue'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'

defineProps<{
  onlyAssets: string[]
  ignoredAssets: string[]
  onlyHint: string
  ignoredHint: string
}>()

const emit = defineEmits<{
  'update:onlyAssets': [value: string[]]
  'update:ignoredAssets': [value: string[]]
}>()

const { searchIndex } = useSymbolsData()
</script>

<template>
  <div
    class="scalping-settings__row scalping-settings__row_picker"
    data-testid="scalping-only-assets"
  >
    <div class="scalping-settings__row-text">
      <span class="scalping-settings__row-label">Только эти монеты</span>
      <span class="scalping-settings__row-hint">{{ onlyHint }}</span>
    </div>
    <SymbolListPicker
      :model-value="onlyAssets"
      :search-index="searchIndex"
      title=""
      placeholder="Найти монету…"
      remove-aria-prefix="Убрать из списка:"
      match-mode="base_asset"
      @update:model-value="emit('update:onlyAssets', $event)"
    />
  </div>
  <div
    class="scalping-settings__row scalping-settings__row_picker"
    data-testid="scalping-ignored-assets"
  >
    <div class="scalping-settings__row-text">
      <span class="scalping-settings__row-label">Чёрный список</span>
      <span class="scalping-settings__row-hint">{{ ignoredHint }}</span>
    </div>
    <SymbolListPicker
      :model-value="ignoredAssets"
      :search-index="searchIndex"
      title=""
      placeholder="Найти монету…"
      remove-aria-prefix="Убрать из чёрного списка:"
      match-mode="base_asset"
      @update:model-value="emit('update:ignoredAssets', $event)"
    />
  </div>
</template>
