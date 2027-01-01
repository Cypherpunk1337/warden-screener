<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue'
import AppWorkspaceTemplatePicker from './AppWorkspaceTemplatePicker.vue'
import type { WorkspaceTemplate } from '../model/workspace/workspaceTemplates'

const props = defineProps<{
  isOpen: boolean
}>()

const emit = defineEmits<{
  select: [template: WorkspaceTemplate]
  close: []
}>()

const onKeydown = (event: KeyboardEvent): void => {
  if (event.key === 'Escape' && props.isOpen) emit('close')
}

onMounted(() => {
  document.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <Teleport to="body">
    <Transition name="modal">
      <div
        v-if="props.isOpen"
        class="ws-template-backdrop"
        @click.self="emit('close')"
      >
        <div class="ws-template">
          <header class="ws-template__head">
            <h3 class="ws-template__title">Новое пространство</h3>
            <button
              type="button"
              class="ws-template__close"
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
          <div class="ws-template__body">
            <AppWorkspaceTemplatePicker @select="(template) => emit('select', template)" />
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped lang="scss">
.ws-template-backdrop {
  position: fixed;
  inset: 0;
  z-index: 240;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: color-mix(in srgb, var(--app-backdrop-base), transparent 30%);
  backdrop-filter: blur(2px);
}

.ws-template {
  width: 100%;
  max-width: 720px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: 12px;
  box-shadow: 0 12px 40px rgb(0 0 0 / 50%);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.ws-template__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
  border-bottom: 1px solid var(--app-border);
}

.ws-template__title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text);
}

.ws-template__close {
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;

  & > svg {
    width: 14px;
    height: 14px;
  }

  &:hover {
    color: var(--app-text);
    background: rgb(var(--app-overlay-rgb) / 6%);
  }
}

.ws-template__body {
  padding: 14px;
}
</style>
