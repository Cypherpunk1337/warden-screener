<script setup lang="ts">
import { computed, inject, nextTick, onBeforeUnmount, provide, ref, watch } from 'vue'
import { UiTermInModalKey } from '../../modal/model/modalContext'
import { UiTermPopoverDepthKey } from '../model/popoverContext'

const props = withDefaults(defineProps<{
  open: boolean
  top: number
  left: number
  width?: string
  minWidth?: string
  maxHeight?: string
  padded?: boolean
  dense?: boolean
}>(), {
  width: '',
  minWidth: '140px',
  maxHeight: '',
  padded: true,
  dense: false,
})

defineOptions({ inheritAttrs: false })

const isInModal = inject(UiTermInModalKey, false)
const depth = inject(UiTermPopoverDepthKey, 0)
provide(UiTermPopoverDepthKey, depth + 1)

const VIEWPORT_MARGIN = 8

const menuRef = ref<HTMLElement | null>(null)
const shift = ref<{ top: number; left: number }>({ top: 0, left: 0 })
const fittedHeight = ref<number>(0)

const clampToViewport = (): void => {
  const element = menuRef.value
  if (!element) return
  const { width, height } = element.getBoundingClientRect()
  const available = window.innerHeight - VIEWPORT_MARGIN * 2
  fittedHeight.value = height > available ? available : 0
  const visibleHeight = fittedHeight.value || height
  const maxTop = window.innerHeight - VIEWPORT_MARGIN - visibleHeight
  const maxLeft = window.innerWidth - VIEWPORT_MARGIN - width
  shift.value = {
    top: Math.max(VIEWPORT_MARGIN, Math.min(props.top, maxTop)) - props.top,
    left: Math.max(VIEWPORT_MARGIN, Math.min(props.left, maxLeft)) - props.left,
  }
}

const emit = defineEmits<{
  close: []
}>()

const onDocKeydown = (event: KeyboardEvent): void => {
  if (event.key === 'Escape') emit('close')
}

const stopListening = (): void => {
  document.removeEventListener('keydown', onDocKeydown)
}

watch(() => props.open, (isOpen) => {
  stopListening()
  shift.value = { top: 0, left: 0 }
  if (!isOpen) return
  document.addEventListener('keydown', onDocKeydown)
  void nextTick(clampToViewport)
}, { immediate: true })

watch(() => [props.top, props.left], () => {
  if (!props.open) return
  shift.value = { top: 0, left: 0 }
  fittedHeight.value = 0
  void nextTick(clampToViewport)
})

onBeforeUnmount(stopListening)

const layerStyle = computed(() => ({
  '--ui-term-popover-layer': `calc(${isInModal ? 'var(--z-modal-dropdown)' : 'var(--z-dropdown)'} + ${depth * 2})`,
}))

const style = computed(() => ({
  ...layerStyle.value,
  top: `${props.top + shift.value.top}px`,
  left: `${props.left + shift.value.left}px`,
  width: props.width || undefined,
  minWidth: props.minWidth || undefined,
  maxHeight: props.maxHeight || (fittedHeight.value ? `${fittedHeight.value}px` : undefined),
}))
</script>

<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="ui-term-popover__backdrop"
      :style="layerStyle"
      @click="emit('close')"
      @contextmenu.prevent="emit('close')"
    />
    <div
      v-if="open"
      ref="menuRef"
      v-bind="$attrs"
      class="ui-term-popover custom-scrollbar"
      :class="{ 'ui-term-popover_padded': padded, 'ui-term-popover_dense': dense }"
      :style="style"
    >
      <slot />
    </div>
  </Teleport>
</template>

<style scoped lang="scss">
.ui-term-popover__backdrop {
  position: fixed;
  inset: 0;
  z-index: var(--ui-term-popover-layer, var(--z-dropdown));
}

.ui-term-popover {
  position: fixed;
  box-sizing: border-box;
  z-index: calc(var(--ui-term-popover-layer, var(--z-dropdown)) + 1);
  display: flex;
  flex-direction: column;
  gap: var(--ui-term-popover-gap, 2px);
  overflow: hidden auto;
  border: 1px solid var(--ui-term-popover-border-color, var(--app-border));
  border-radius: var(--ui-term-popover-radius, var(--app-radius-sm));
  background: var(--ui-term-popover-bg, var(--app-surface-solid));
  box-shadow: var(--ui-term-popover-shadow, 0 8px 24px rgb(0 0 0 / 45%));
}

.ui-term-popover::-webkit-scrollbar-thumb {
  background: rgb(var(--app-overlay-rgb) / 24%);
}

.ui-term-popover::-webkit-scrollbar-thumb:hover {
  background: rgb(var(--app-overlay-rgb) / 38%);
}

.ui-term-popover_dense {
  --ui-term-popover-gap: 0;
  --ui-term-menu-item-padding: 4px 8px;
  --ui-term-menu-item-font-size: 11px;
}

.ui-term-popover_padded {
  padding: var(--ui-term-popover-padding, 6px);
}
</style>
