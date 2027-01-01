<script setup lang="ts">
import type { SearchableSymbolGroup } from '@/shared/composables/useSymbolsData'
import { UiTermModal } from '@/shared/ui/terminal'
import AppSettingsCustomAlertsSection from './AppSettingsCustomAlertsSection.vue'

const props = defineProps<{
  isOpen: boolean
  searchIndex: SearchableSymbolGroup[]
  telegramLinked: boolean
}>()

const emit = defineEmits<{
  close: []
}>()
</script>

<template>
  <UiTermModal
    :open="props.isOpen"
    title="Комбо-алерты"
    width="900px"
    @close="emit('close')"
  >
    <AppSettingsCustomAlertsSection
      :search-index="props.searchIndex"
      :telegram-linked="props.telegramLinked"
    />
  </UiTermModal>
</template>
