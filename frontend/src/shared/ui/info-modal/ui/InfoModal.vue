<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue'
import { useInfoModal } from '@/shared/composables/useInfoModal'

const { content, closeInfoModal } = useInfoModal()

const onKeydown = (e: KeyboardEvent): void => {
  if (e.key === 'Escape' && content.value) {
    closeInfoModal()
  }
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <Transition name="modal">
    <div
      v-if="content"
      class="info-modal-backdrop"
      @click.self="closeInfoModal"
    >
      <div class="info-modal">
        <header class="info-modal__head">
          <h2 class="info-modal__title">{{ content.title }}</h2>
          <button
            type="button"
            class="info-modal__close"
            aria-label="Закрыть"
            @click="closeInfoModal"
          >×</button>
        </header>
        <div class="info-modal__body">{{ content.message }}</div>
        <footer class="info-modal__foot">
          <button
            type="button"
            class="info-modal__ok"
            @click="closeInfoModal"
          >Понятно</button>
        </footer>
      </div>
    </div>
  </Transition>
</template>

<style lang="scss" scoped>
.info-modal-backdrop {
  position: fixed;
  inset: 0;
  z-index: 200;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: color-mix(in srgb, var(--app-backdrop-base), transparent 30%);
  backdrop-filter: blur(2px);
}

.info-modal {
  width: 100%;
  max-width: 480px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-lg);
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.5);
  display: flex;
  flex-direction: column;
}

.info-modal__head {
  display: flex;
  align-items: center;
  padding: 10px 14px;
  border-bottom: 1px solid var(--app-border);
}

.info-modal__title {
  margin: 0;
  flex: 1;
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text);
}

.info-modal__close {
  width: 24px;
  height: 24px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--app-text);
  cursor: pointer;
  font-size: 16px;
  line-height: 1;
  padding: 0;
  display: flex;
  align-items: center;
  justify-content: center;

  &:hover {
    background: var(--app-surface-strong);
  }
}

.info-modal__body {
  padding: 14px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--app-text);
  white-space: pre-line;
}

.info-modal__foot {
  display: flex;
  justify-content: flex-end;
  padding: 10px 14px;
  border-top: 1px solid var(--app-border);
}

.info-modal__ok {
  padding: 6px 14px;
  border: 1px solid var(--app-accent);
  border-radius: var(--app-radius-sm);
  background: var(--app-accent);
  color: #fff;
  font-size: 13px;
  cursor: pointer;

  &:hover {
    background: color-mix(in srgb, var(--app-accent), white 8%);
  }
}
</style>
