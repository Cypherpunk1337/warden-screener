<script setup lang="ts">
import { computed } from 'vue'
import AppTwapPanel from './AppTwapPanel.vue'
import type { WidgetInstance } from '../model/useWorkspaces'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  'update:config': [patch: Record<string, unknown>]
}>()

const coin = computed<string>(() => {
  const ba = props.widget.config?.baseAsset
  return typeof ba === 'string' && ba.length > 0 ? ba : 'BTC'
})

const filterOpen = computed<boolean>(() => props.widget.config?.twapFilterOpen === true)

const onUpdateFilterOpen = (value: boolean): void => {
  emit('update:config', { twapFilterOpen: value })
}
</script>

<template>
  <div class="ws-twap-symbol-view">
    <AppTwapPanel
      :coin="coin"
      :current-price="null"
      :show-chart-markers="false"
      :filter-open="filterOpen"
      @update:filter-open="onUpdateFilterOpen"
    />
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-twap-symbol-view {
    width: 100%;
    height: 100%;
    display: flex;
    min-width: 0;

    & > .twap-panel {
      flex: 1;
      min-width: 0;
    }
  }
}
</style>
