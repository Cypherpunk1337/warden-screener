<script setup lang="ts">
import { ref } from 'vue'
import { TOKEN_GROUPS } from '../model/uiKitVars'
import UiKitVarControl from './UiKitVarControl.vue'

const props = defineProps<{
  tokens: Record<string, string>
  css: string
  changedCount: number
}>()

const emit = defineEmits<{
  set: [name: string, value: string]
  reset: [name: string]
  resetAll: []
}>()

const isOpen = ref<boolean>(false)
const copied = ref<boolean>(false)

let copiedTimer: ReturnType<typeof setTimeout> | undefined

const copyCss = async (): Promise<void> => {
  if (!props.css) return
  await navigator.clipboard.writeText(props.css)
  copied.value = true
  clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => {
    copied.value = false
  }, 1600)
}
</script>

<template>
  <section
    class="ui-kit-theme"
    :class="{ 'ui-kit-theme_collapsed': !isOpen }"
  >
    <header class="ui-kit-theme__head">
      <button
        type="button"
        class="ui-kit-theme__toggle"
        @click="isOpen = !isOpen"
      >
        {{ isOpen ? '▾' : '▸' }} Токены
      </button>
      <span
        v-if="changedCount > 0"
        class="ui-kit-theme__counter"
      >изменено: {{ changedCount }}</span>
      <div class="ui-kit-theme__actions">
        <button
          type="button"
          class="ui-kit-theme__action"
          :disabled="changedCount === 0"
          @click="emit('resetAll')"
        >Сбросить всё</button>
        <button
          type="button"
          class="ui-kit-theme__action ui-kit-theme__action_primary"
          :disabled="changedCount === 0"
          @click="copyCss"
        >{{ copied ? 'Скопировано ✓' : 'Скопировать CSS' }}</button>
      </div>
    </header>

    <div
      v-if="isOpen"
      class="ui-kit-theme__body"
    >
      <div
        v-for="group in TOKEN_GROUPS"
        :key="group.key"
        class="ui-kit-theme__group"
      >
        <h3 class="ui-kit-theme__group-title">{{ group.title }}</h3>
        <UiKitVarControl
          v-for="descriptor in group.vars"
          :key="descriptor.name"
          :descriptor="descriptor"
          :value="tokens[descriptor.name]"
          @update="emit('set', descriptor.name, $event)"
          @reset="emit('reset', descriptor.name)"
        />
      </div>
    </div>

    <pre
      v-if="isOpen && css"
      class="ui-kit-theme__css custom-scrollbar"
    >{{ css }}</pre>
  </section>
</template>

<style scoped lang="scss">
.ui-kit-theme {
  position: sticky;
  top: 0;
  z-index: var(--z-sticky);
  margin-bottom: 16px;
  padding: 12px 16px;
  border: 1px solid var(--app-border);
  border-radius: 10px;
  background: var(--app-bg-soft);
  box-shadow: var(--app-shadow-hard);
}

.ui-kit-theme__head {
  display: flex;
  align-items: center;
  gap: 12px;
}

.ui-kit-theme__toggle {
  padding: 0;
  border: none;
  background: transparent;
  color: var(--app-text);
  font-family: inherit;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
}

.ui-kit-theme__counter {
  color: var(--app-accent);
  font-family: var(--app-font-mono);
  font-size: 11px;
}

.ui-kit-theme__actions {
  display: flex;
  gap: 8px;
  margin-left: auto;
}

.ui-kit-theme__action {
  height: 24px;
  padding: 0 10px;
  border: 1px solid var(--app-border);
  border-radius: 4px;
  background: transparent;
  color: var(--app-muted);
  font-family: inherit;
  font-size: 11px;
  cursor: pointer;

  &:hover:not(:disabled) {
    color: var(--app-text);
    background: var(--app-surface-strong);
  }

  &:disabled {
    opacity: 0.4;
    cursor: default;
  }
}

.ui-kit-theme__action_primary:not(:disabled) {
  border-color: var(--app-accent);
  color: var(--app-accent);
}

.ui-kit-theme__body {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 12px 24px;
  margin-top: 12px;
  max-height: 42vh;
  overflow-y: auto;
}

.ui-kit-theme__group {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.ui-kit-theme__group-title {
  margin: 0 0 2px;
  color: var(--app-muted);
  font-size: 11px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.06em;
}

.ui-kit-theme__css {
  max-height: 160px;
  margin: 12px 0 0;
  padding: 10px 12px;
  overflow: auto;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: var(--app-bg);
  color: var(--app-muted);
  font-family: var(--app-font-mono);
  font-size: 11px;
  line-height: 1.5;
}
</style>
