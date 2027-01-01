<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import {
  useHotkeys,
  HOTKEY_ACTIONS,
  HOTKEY_LABELS,
  formatBinding,
  type HotkeyAction,
} from '@/shared/composables'

const { bindings, updateBinding, resetToDefaults } = useHotkeys()

const STATIC_HOTKEYS: { label: string; binding: string }[] = [
  { label: 'Перелистывание графиков в полноэкранном режиме', binding: '← / →' },
  { label: 'Горизонтальный уровень в точке курсора', binding: 'ПКМ' },
  { label: 'Удалить рисунок под курсором', binding: 'Shift + ПКМ' },
  { label: 'Линейка', binding: 'Shift + ЛКМ / СКМ' },
]

const recordingAction = ref<HotkeyAction | null>(null)

const onRecordKeydown = (event: KeyboardEvent): void => {
  event.preventDefault()
  event.stopPropagation()

  if (event.key === 'Escape') {
    stopRecording()
    return
  }

  if (['Control', 'Alt', 'Shift', 'Meta'].includes(event.key)) return

  if (!event.altKey && !event.shiftKey && !event.ctrlKey && !event.metaKey) return

  updateBinding(recordingAction.value!, {
    code: event.code,
    altKey: event.altKey,
    ctrlKey: event.ctrlKey,
    shiftKey: event.shiftKey,
    metaKey: event.metaKey,
  })
  stopRecording()
}

const startRecording = (action: HotkeyAction): void => {
  if (recordingAction.value === action) {
    stopRecording()
    return
  }
  recordingAction.value = action
  window.addEventListener('keydown', onRecordKeydown, true)
}

const stopRecording = (): void => {
  recordingAction.value = null
  window.removeEventListener('keydown', onRecordKeydown, true)
}

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onRecordKeydown, true)
})
</script>

<template>
  <div class="app-page__settings-section">
    <div
      v-for="action in HOTKEY_ACTIONS"
      :key="action"
      class="app-page__settings-row"
    >
      <span class="app-page__settings-label">{{ HOTKEY_LABELS[action] }}</span>
      <button
        type="button"
        class="app-page__hotkey-btn"
        :class="{ 'app-page__hotkey-btn_recording': recordingAction === action }"
        @click="startRecording(action)"
      >
        {{ recordingAction === action ? 'Shift + ...' : formatBinding(bindings[action]) }}
      </button>
    </div>
    <div
      v-for="info in STATIC_HOTKEYS"
      :key="info.label"
      class="app-page__settings-row"
    >
      <span class="app-page__settings-label">{{ info.label }}</span>
      <span class="app-page__hotkey-info">{{ info.binding }}</span>
    </div>
    <div class="app-page__settings-row">
      <span class="app-page__settings-label" />
      <button
        type="button"
        class="app-page__settings-danger-btn"
        @click="resetToDefaults"
      >
        Сбросить
      </button>
    </div>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__hotkey-btn {
    height: 28px;
    padding: 0 8px;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: var(--app-surface-strong);
    color: var(--app-text);
    cursor: pointer;
    font-size: 12px;
    line-height: 1;
    font-family: inherit;
    text-align: center;

    &:hover {
      border-color: var(--app-accent);
    }
  }

  & .app-page__hotkey-btn_recording {
    border-color: var(--app-accent);
    color: var(--app-accent);
    animation: hotkey-pulse 1s ease-in-out infinite;
  }

  & .app-page__hotkey-info {
    height: 28px;
    padding: 0 8px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border: 1px solid var(--grid-separator-color);
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--app-muted);
    font-size: 12px;
    line-height: 1;
    cursor: default;
  }

  @keyframes hotkey-pulse {
    0%, 100% { opacity: 1; }
    50% { opacity: 0.5; }
  }
}
</style>
