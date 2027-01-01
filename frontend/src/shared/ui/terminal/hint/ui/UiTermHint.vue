<script setup lang="ts">
import UiTermTooltip, { type UiTermTooltipPlacement } from '../../tooltip/ui/UiTermTooltip.vue'

withDefaults(defineProps<{
  text: string
  placement?: UiTermTooltipPlacement
}>(), {
  placement: 'bottom-start',
})
</script>

<template>
  <UiTermTooltip
    :text="text"
    :placement="placement"
  >
    <span
      class="ui-term-hint"
      aria-label="Подсказка"
    >?</span>
  </UiTermTooltip>
</template>

<style scoped lang="scss">
.ui-term-hint {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
  border: 1px solid var(--grid-separator-color);
  border-radius: 50%;
  background: transparent;
  color: var(--app-muted);
  font-size: 10px;
  font-weight: 400;
  line-height: 1;
  text-transform: none;
  cursor: help;
}
</style>
