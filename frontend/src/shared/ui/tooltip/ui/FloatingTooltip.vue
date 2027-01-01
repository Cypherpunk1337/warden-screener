<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from 'vue'

const EDGE_GAP = 8

const props = defineProps<{
  text: string
  x: number
  y: number
}>()

const tooltipRef = ref<HTMLElement | null>(null)
const left = ref(props.x)

const clampToViewport = async (): Promise<void> => {
  left.value = props.x
  await nextTick()
  const width = tooltipRef.value?.offsetWidth ?? 0
  left.value = Math.max(EDGE_GAP, Math.min(props.x, window.innerWidth - width - EDGE_GAP))
}

onMounted(() => {
  void clampToViewport()
})

watch(() => [props.x, props.text], () => {
  void clampToViewport()
})
</script>

<template>
  <Teleport to="body">
    <div
      ref="tooltipRef"
      class="floating-tooltip"
      role="tooltip"
      :style="{ left: `${left}px`, top: `${y}px` }"
    >{{ text }}</div>
  </Teleport>
</template>

<style scoped lang="scss">
.floating-tooltip {
  position: fixed;
  z-index: 300;
  max-width: 240px;
  padding: 4px 8px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: var(--app-surface-strong);
  color: var(--app-text);
  font-size: 11px;
  line-height: 1.35;
  white-space: pre-line;
  pointer-events: none;
}
</style>
