<script setup lang="ts">
import { ref } from 'vue'
import type { WidgetInstance } from '../model/useWorkspaces'
import AppWorkspaceSymbolListHeader from './AppWorkspaceSymbolListHeader.vue'
import AppWorkspaceSymbolListWidget from './AppWorkspaceSymbolListWidget.vue'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  remove: []
  'update:config': [patch: Record<string, unknown>]
  'select-symbol': [baseAsset: string]
}>()

const searchQuery = ref('')
</script>

<template>
  <Teleport
    :to="`#ws-symbol-list-header-mount-${widget.id}`"
    defer
  >
    <AppWorkspaceSymbolListHeader
      v-model:search-query="searchQuery"
      :widget="widget"
      @remove="emit('remove')"
      @update:config="(patch) => emit('update:config', patch)"
    />
  </Teleport>
  <Teleport
    :to="`#ws-symbol-list-body-mount-${widget.id}`"
    defer
  >
    <AppWorkspaceSymbolListWidget
      :widget="widget"
      :search-query="searchQuery"
      @update:config="(patch) => emit('update:config', patch)"
      @select-symbol="(baseAsset) => emit('select-symbol', baseAsset)"
    />
  </Teleport>
</template>
