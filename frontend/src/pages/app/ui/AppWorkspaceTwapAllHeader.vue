<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import type { WidgetInstance } from '../model/useWorkspaces'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  remove: []
  'update:config': [patch: Record<string, unknown>]
}>()

const isSettingsOpen = ref(false)

const openSettings = (): void => {
  isSettingsOpen.value = true
}

const closeSettings = (): void => {
  isSettingsOpen.value = false
}

const filterMinNotional = computed<number>(() => {
  const v = props.widget.config?.twapMinNotional
  return typeof v === 'number' && Number.isFinite(v) && v >= 0 ? v : 0
})

const filterMaxMinutes = computed<number>(() => {
  const v = props.widget.config?.twapMaxMinutes
  return typeof v === 'number' && Number.isFinite(v) && v >= 0 ? v : 0
})

const filterActive = computed(() => filterMinNotional.value > 0 || filterMaxMinutes.value > 0)

const onMinNotionalInput = (event: Event): void => {
  const raw = Number((event.target as HTMLInputElement).value)
  emit('update:config', { twapMinNotional: Number.isFinite(raw) && raw >= 0 ? raw : 0 })
}

const onMaxMinutesInput = (event: Event): void => {
  const raw = Number((event.target as HTMLInputElement).value)
  emit('update:config', { twapMaxMinutes: Number.isFinite(raw) && raw >= 0 ? raw : 0 })
}

const resetFilters = (): void => {
  emit('update:config', { twapMinNotional: 0, twapMaxMinutes: 0 })
}

const onDocKeydown = (event: KeyboardEvent): void => {
  if (event.key === 'Escape' && isSettingsOpen.value) closeSettings()
}

onMounted(() => {
  document.addEventListener('keydown', onDocKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onDocKeydown)
})
</script>

<template>
  <div class="ws-twap-all-header">
    <span class="ws-twap-all-header__title">Все TWAP</span>
    <span class="ws-twap-all-header__spacer"></span>
    <button
      type="button"
      class="ws-twap-all-header__btn"
      :class="{ 'ws-twap-all-header__btn_active': filterActive }"
      data-ws-tooltip="Настройки"
      data-ws-tooltip-placement="bottom-center"
      aria-label="Настройки виджета"
      @mousedown.stop
      @click="openSettings"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M9.594 3.94c.09-.542.56-.94 1.11-.94h2.593c.55 0 1.02.398 1.11.94l.213 1.281c.063.374.313.686.645.87.074.04.147.083.22.127.325.196.72.257 1.075.124l1.217-.456a1.125 1.125 0 0 1 1.37.49l1.296 2.247a1.125 1.125 0 0 1-.26 1.431l-1.003.827c-.293.241-.438.613-.43.992a7.723 7.723 0 0 1 0 .255c-.008.378.137.75.43.991l1.004.827c.424.35.534.955.26 1.43l-1.298 2.247a1.125 1.125 0 0 1-1.369.491l-1.217-.456c-.355-.133-.75-.072-1.076.124a6.47 6.47 0 0 1-.22.128c-.331.183-.581.495-.644.869l-.213 1.281c-.09.543-.56.94-1.11.94h-2.594c-.55 0-1.019-.398-1.11-.94l-.213-1.281c-.062-.374-.312-.686-.644-.87a6.52 6.52 0 0 1-.22-.127c-.325-.196-.72-.257-1.076-.124l-1.217.456a1.125 1.125 0 0 1-1.369-.49l-1.297-2.247a1.125 1.125 0 0 1 .26-1.431l1.004-.827c.292-.24.437-.613.43-.991a6.932 6.932 0 0 1 0-.255c.007-.38-.138-.751-.43-.992l-1.004-.827a1.125 1.125 0 0 1-.26-1.43l1.297-2.247a1.125 1.125 0 0 1 1.37-.491l1.216.456c.356.133.751.072 1.076-.124.072-.044.146-.086.22-.128.332-.183.582-.495.644-.869l.213-1.281Z" />
        <path d="M15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z" />
      </svg>
    </button>
    <button
      type="button"
      class="ws-twap-all-header__btn"
      data-ws-tooltip="Удалить виджет"
      data-ws-tooltip-placement="bottom-end"
      aria-label="Удалить виджет"
      @mousedown.stop
      @click="emit('remove')"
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

    <Teleport to="body">
      <Transition name="modal">
        <div
          v-if="isSettingsOpen"
          class="ws-twap-settings-backdrop"
          @click.self="closeSettings"
        >
          <div class="ws-twap-settings">
            <header class="ws-twap-settings__head">
              <h3 class="ws-twap-settings__title">Настройки</h3>
              <button
                type="button"
                class="ws-twap-settings__close"
                aria-label="Закрыть"
                @click="closeSettings"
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
            <div class="ws-twap-settings__body">
              <label class="ws-twap-settings__field">
                <span class="ws-twap-settings__field-label">Мин. объём, $</span>
                <input
                  type="number"
                  min="0"
                  step="10000"
                  class="ws-twap-settings__input"
                  :value="filterMinNotional || ''"
                  placeholder="0"
                  @input="onMinNotionalInput"
                >
              </label>
              <label class="ws-twap-settings__field">
                <span class="ws-twap-settings__field-label">Макс. длительность, мин</span>
                <input
                  type="number"
                  min="0"
                  step="5"
                  class="ws-twap-settings__input"
                  :value="filterMaxMinutes || ''"
                  placeholder="—"
                  @input="onMaxMinutesInput"
                >
              </label>
              <button
                type="button"
                class="ws-twap-settings__reset"
                :disabled="!filterActive"
                @click="resetFilters"
              >Сбросить фильтры</button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-twap-all-header {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 100%;
    padding-left: 4px;
  }

  & .ws-twap-all-header__title {
    font-size: 13px;
    font-weight: 600;
    color: var(--app-text);
    white-space: nowrap;
  }

  & .ws-twap-all-header__spacer {
    flex: 1;
  }

  & .ws-twap-all-header__btn {
    width: 22px;
    height: 22px;
    padding: 0;
    border: none;
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    border-radius: 6px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    position: relative;
    flex-shrink: 0;

    & > svg {
      width: 14px;
      height: 14px;
      display: block;
    }

    &:hover {
      color: var(--app-text);
      background: var(--app-surface-strong);
    }
  }

  & .ws-twap-all-header__btn_active {
    color: var(--app-accent);
  }
}

.ws-twap-settings-backdrop {
  position: fixed;
  inset: 0;
  z-index: 220;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: color-mix(in srgb, var(--app-backdrop-base), transparent 30%);
  backdrop-filter: blur(2px);
}

.ws-twap-settings {
  width: 100%;
  max-width: 340px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  border-radius: 12px;
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.5);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.ws-twap-settings__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
  border-bottom: 1px solid var(--app-border);
}

.ws-twap-settings__title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--app-text);
}

.ws-twap-settings__close {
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
    background: rgb(var(--app-overlay-rgb) / 0.06);
  }
}

.ws-twap-settings__body {
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.ws-twap-settings__field {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.ws-twap-settings__field-label {
  font-size: 11px;
  color: var(--app-muted);
  text-transform: uppercase;
  letter-spacing: 0.03em;
}

.ws-twap-settings__input {
  padding: 8px 10px;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: var(--app-surface-strong);
  color: var(--app-text);
  font: inherit;
  font-size: 13px;
  appearance: textfield;
  -moz-appearance: textfield;

  &::-webkit-outer-spin-button,
  &::-webkit-inner-spin-button {
    -webkit-appearance: none;
    margin: 0;
  }

  &:focus {
    outline: 1px solid var(--app-accent);
    border-color: var(--app-accent);
  }
}

.ws-twap-settings__reset {
  align-self: flex-start;
  padding: 7px 12px;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: transparent;
  color: var(--app-muted);
  cursor: pointer;
  font: inherit;
  font-size: 12px;

  &:hover:not(:disabled) {
    color: var(--app-text);
    border-color: var(--app-accent);
  }

  &:disabled {
    opacity: 0.4;
    cursor: default;
  }
}
</style>
