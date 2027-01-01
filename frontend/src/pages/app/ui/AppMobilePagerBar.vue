<script setup lang="ts">
import { UiTermPager } from '@/shared/ui/terminal'

defineProps<{
  label: string
  canGoPrev: boolean
  canGoNext: boolean
}>()

const emit = defineEmits<{
  prev: []
  next: []
}>()
</script>

<template>
  <div class="app-mobile-pager-bar">
    <UiTermPager
      :label="label"
      :can-go-prev="canGoPrev"
      :can-go-next="canGoNext"
      @prev="emit('prev')"
      @next="emit('next')"
    />
  </div>
</template>

<style scoped lang="scss">
.app-mobile-pager-bar {
  --ui-term-pager-gap: 8px;
  --ui-term-pager-button-size: 36px;
  --ui-term-pager-icon-size: 16px;
  --ui-term-pager-font-size: 13px;
  --ui-term-pager-label-width: 72px;
  --ui-term-pager-color: var(--app-text);

  display: flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  height: 40px;
  margin: 0 3px 3px;
  border: 1px solid var(--app-border);
  border-radius: 3px;
  background: var(--app-surface-solid);
}
</style>
