<script setup lang="ts">
import { onBeforeUnmount, provide, watch } from 'vue'
import { UiTermInModalKey } from '../model/modalContext'

provide(UiTermInModalKey, true)

const props = withDefaults(defineProps<{
  open: boolean
  title?: string
  width?: string
  layer?: 'modal' | 'overlay'
  closeOnBackdrop?: boolean
}>(), {
  title: '',
  width: '920px',
  layer: 'modal',
  closeOnBackdrop: true,
})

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
  if (isOpen) document.addEventListener('keydown', onDocKeydown)
}, { immediate: true })

onBeforeUnmount(stopListening)

let pressStartedOnBackdrop = false

const onBackdropMouseDown = (event: MouseEvent): void => {
  pressStartedOnBackdrop = event.target === event.currentTarget
}

const onBackdropClick = (event: MouseEvent): void => {
  if (event.target !== event.currentTarget) return
  if (!pressStartedOnBackdrop) return
  pressStartedOnBackdrop = false
  if (props.closeOnBackdrop) emit('close')
}
</script>

<template>
  <Teleport to="body">
    <Transition name="modal">
      <div
        v-if="open"
        class="ui-term-modal__backdrop"
        :class="`ui-term-modal__backdrop_${layer}`"
        @mousedown="onBackdropMouseDown"
        @click="onBackdropClick"
      >
        <div
          class="ui-term-modal"
          role="dialog"
          aria-modal="true"
          :style="{ maxWidth: width }"
        >
          <header
            v-if="title || $slots.header"
            class="ui-term-modal__head"
          >
            <slot name="header">
              <h3 class="ui-term-modal__title">{{ title }}</h3>
            </slot>
            <button
              type="button"
              class="ui-term-modal__close"
              aria-label="Закрыть"
              @click="emit('close')"
            >
              <svg
                xmlns="http://www.w3.org/2000/svg"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="2.2"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="M6 18L18 6M6 6l12 12" />
              </svg>
            </button>
          </header>
          <div class="ui-term-modal__body custom-scrollbar">
            <slot />
          </div>
          <footer
            v-if="$slots.footer"
            class="ui-term-modal__footer"
          >
            <slot name="footer" />
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped lang="scss">
.ui-term-modal__backdrop {
  position: fixed;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: var(--ui-term-modal-backdrop, color-mix(in srgb, var(--app-backdrop-base), transparent 30%));
  backdrop-filter: blur(var(--ui-term-modal-backdrop-blur, 2px));
}

.ui-term-modal__backdrop_modal {
  z-index: var(--z-modal);
}

.ui-term-modal__backdrop_overlay {
  z-index: var(--z-overlay);
}

.ui-term-modal {
  display: flex;
  flex-direction: column;
  width: 100%;
  max-height: calc(100vh - 80px);
  overflow: hidden;
  border: 1px solid var(--ui-term-modal-border-color, var(--app-border));
  border-radius: var(--ui-term-modal-radius, 12px);
  background: var(--ui-term-modal-bg, var(--app-surface));
  box-shadow: var(--ui-term-modal-shadow, 0 12px 40px rgb(0 0 0 / 50%));
}

.ui-term-modal__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-shrink: 0;
  padding: var(--ui-term-modal-head-padding, 14px 18px);
  border-bottom: 1px solid var(--ui-term-modal-border-color, var(--app-border));
}

.ui-term-modal__title {
  margin: 0;
  color: var(--ui-term-modal-title-color, var(--app-text));
  font-size: var(--ui-term-modal-title-size, 15px);
  font-weight: var(--ui-term-modal-title-weight, 600);
}

.ui-term-modal__close {
  width: 26px;
  height: 26px;
  padding: 0;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--ui-term-modal-close-radius, 6px);
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;

  & > svg {
    width: 16px;
    height: 16px;
  }

  &:hover {
    color: var(--app-text);
    background: rgb(var(--app-overlay-rgb) / 6%);
  }
}

.ui-term-modal__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: var(--ui-term-modal-body-padding, 18px);
  color: var(--app-text);
}

.ui-term-modal__footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  flex-shrink: 0;
  padding: var(--ui-term-modal-head-padding, 14px 18px);
  border-top: 1px solid var(--ui-term-modal-border-color, var(--app-border));
}
</style>
