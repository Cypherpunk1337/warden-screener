<script setup lang="ts">
import { computed, ref } from 'vue'
import { UiTermIconButton } from '@/shared/ui/terminal'

const props = withDefaults(defineProps<{
  title: string
  hint: string
  hasSound: boolean
  hasSettings?: boolean
  settingsOpen?: boolean
  settingsLabel?: string
  soundOn?: boolean
}>(), {
  hasSettings: false,
  settingsOpen: false,
  settingsLabel: 'Настройки ленты',
  soundOn: undefined,
})

const emit = defineEmits<{
  'toggle-settings': []
  'toggle-sound': []
}>()

const localSoundOn = ref(props.hasSound)

const soundOn = computed<boolean>(() => props.soundOn ?? localSoundOn.value)

const toggleSound = (): void => {
  if (props.soundOn === undefined) {
    localSoundOn.value = !localSoundOn.value
    return
  }
  emit('toggle-sound')
}
</script>

<template>
  <section class="scalping-panel">
    <header class="scalping-panel__head">
      <span
        class="scalping-panel__accent"
        aria-hidden="true"
      ></span>
      <span class="scalping-panel__title">{{ title }}</span>
      <span class="scalping-panel__spacer"></span>
      <UiTermIconButton
        v-if="hasSettings"
        class="scalping-panel__action"
        :label="settingsLabel"
        :tooltip="settingsLabel"
        tooltip-placement="bottom-end"
        :active="settingsOpen"
        :size="18"
        :icon-size="12"
        @click="emit('toggle-settings')"
      >
        <svg
          viewBox="0 0 24 24"
          fill="none"
          aria-hidden="true"
        >
          <path
            d="M9.594 3.94c.09-.542.56-.94 1.11-.94h2.593c.55 0 1.02.398 1.11.94l.213 1.281c.063.375.313.687.645.87.074.04.147.083.22.127.325.196.72.257 1.075.124l1.217-.456a1.125 1.125 0 011.37.49l1.296 2.247a1.125 1.125 0 01-.26 1.431l-1.003.827c-.293.241-.438.613-.43.992a7.03 7.03 0 010 .255c-.008.378.137.75.43.991l1.004.828c.424.35.534.954.26 1.43l-1.298 2.247a1.125 1.125 0 01-1.369.491l-1.217-.456c-.355-.133-.75-.072-1.076.124a6.47 6.47 0 01-.22.128c-.331.183-.581.495-.644.869l-.213 1.281c-.09.543-.56.94-1.11.94h-2.594c-.55 0-1.02-.397-1.11-.94l-.213-1.28c-.062-.375-.312-.687-.644-.87a6.52 6.52 0 01-.22-.128c-.325-.196-.72-.257-1.076-.124l-1.217.456a1.125 1.125 0 01-1.369-.49l-1.297-2.247a1.125 1.125 0 01.26-1.431l1.004-.827c.292-.241.437-.613.43-.992a6.932 6.932 0 010-.255c.007-.378-.138-.75-.43-.991l-1.004-.828a1.125 1.125 0 01-.26-1.43l1.297-2.247a1.125 1.125 0 011.37-.491l1.216.456c.356.133.751.072 1.076-.124.072-.044.146-.086.22-.128.332-.183.582-.495.644-.869l.214-1.28z"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
          <path
            d="M15 12a3 3 0 11-6 0 3 3 0 016 0z"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </UiTermIconButton>
      <UiTermIconButton
        class="scalping-panel__action"
        label="Что это за лента"
        :tooltip="hint"
        tooltip-placement="bottom-end"
        :size="18"
        :icon-size="12"
      >
        <svg
          viewBox="0 0 24 24"
          fill="none"
          aria-hidden="true"
        >
          <path
            d="M11.25 11.25l.041-.02a.75.75 0 011.063.852l-.708 2.836a.75.75 0 001.063.853l.041-.021M21 12a9 9 0 11-18 0 9 9 0 0118 0zm-9-3.75h.008v.008H12V8.25z"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </UiTermIconButton>
      <UiTermIconButton
        v-if="hasSound"
        class="scalping-panel__action"
        :label="soundOn ? 'Выключить звук ленты' : 'Включить звук ленты'"
        :tooltip="soundOn ? 'Выключить звук' : 'Включить звук'"
        tooltip-placement="bottom-end"
        :active="soundOn"
        :size="18"
        :icon-size="12"
        @click="toggleSound"
      >
        <svg
          v-if="soundOn"
          viewBox="0 0 24 24"
          fill="none"
          aria-hidden="true"
        >
          <path
            d="M19.114 5.636a9 9 0 010 12.728M16.463 8.288a5.25 5.25 0 010 7.424M6.75 8.25l4.72-4.72a.75.75 0 011.28.53v15.88a.75.75 0 01-1.28.53l-4.72-4.72H4.51c-.88 0-1.704-.507-1.938-1.354A9.01 9.01 0 012.25 12c0-.83.112-1.633.322-2.396C2.806 8.756 3.63 8.25 4.51 8.25H6.75z"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
        <svg
          v-else
          viewBox="0 0 24 24"
          fill="none"
          aria-hidden="true"
        >
          <path
            d="M17.25 9.75L19.5 12m0 0l2.25 2.25M19.5 12l2.25-2.25M19.5 12l-2.25 2.25M6.75 8.25l4.72-4.72a.75.75 0 011.28.53v15.88a.75.75 0 01-1.28.53l-4.72-4.72H4.51c-.88 0-1.704-.507-1.938-1.354A9.01 9.01 0 012.25 12c0-.83.112-1.633.322-2.396C2.806 8.756 3.63 8.25 4.51 8.25H6.75z"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </UiTermIconButton>
    </header>
    <div class="scalping-panel__body custom-scrollbar">
      <slot />
    </div>
  </section>
</template>

<style lang="scss">
.app-page.app-page {
  & .scalping-panel {
    display: flex;
    flex-direction: column;
    min-height: 0;
    height: 100%;
    overflow: hidden;
  }

  & .scalping-panel [data-ws-tooltip]::after {
    max-width: 220px;
  }

  & .scalping-panel__head {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 26px;
    flex-shrink: 0;
    padding: 0 4px 0 6px;
    background: var(--app-header-bg);
    font-family: var(--scalping-head-font);
    font-size: var(--scalping-head-size);
    font-weight: 600;
    color: var(--app-text);
  }

  & .scalping-panel__accent {
    width: 2px;
    height: 13px;
    flex-shrink: 0;
    border-radius: 1px;
    background: var(--scalping-accent);
  }

  & .scalping-panel__title {
    font-size: 13px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  & .scalping-panel__spacer {
    flex: 1;
  }

  & .scalping-panel__action {
    --ui-term-icon-button-radius: var(--app-radius-sm);
  }

  & .scalping-panel__body {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    font-family: var(--app-font-terminal);
    font-variant-numeric: tabular-nums;
    font-size: var(--scalping-head-size);
    line-height: 1.4;
    color: var(--app-text);
  }
}
</style>
