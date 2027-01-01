<script setup lang="ts">
import { computed, inject, ref } from 'vue'
import type { DensityMode } from '@/shared/api/types'
import { useDensityMode } from '@/shared/composables/useDensityMode'
import { UiTermIconButton, UiTermModal } from '@/shared/ui/terminal'
import { parseLegacySettings, type LegacyDensitySettings } from '../model/density/legacySettings'
import { parseSettings, type DensitySettings } from '../model/density/settings'
import { DensityWorkspaceContextKey, widgetDensityMode } from '../model/density/workspaceContext'
import type { WidgetInstance } from '../model/useWorkspaces'
import AppSettingsDensitiesLegacySection from './AppSettingsDensitiesLegacySection.vue'
import AppSettingsDensitiesSection from './AppSettingsDensitiesSection.vue'
import AppSettingsDensityModeSwitch from './AppSettingsDensityModeSwitch.vue'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  remove: []
  'update:config': [patch: Record<string, unknown>]
}>()

const ctx = inject(DensityWorkspaceContextKey)

const settings = computed<DensitySettings>(() => parseSettings(props.widget.config?.densitySettings))

const globalSettings = computed<DensitySettings | undefined>(() => ctx?.globalSettings.value)

const { densityMode: globalMode } = useDensityMode()

const widgetMode = computed<DensityMode>(() => widgetDensityMode(props.widget.config, ctx?.mode.value ?? globalMode.value))

const draftMode = ref<DensityMode>(widgetMode.value)

const isLegacy = computed<boolean>(() => draftMode.value === 'legacy')

const legacySettings = computed<LegacyDensitySettings>(() => parseLegacySettings(props.widget.config?.legacyDensitySettings))

const globalLegacySettings = computed<LegacyDensitySettings | undefined>(() => ctx?.globalLegacySettings.value)

const isSettingsOpen = ref(false)
const densitySectionRef = ref<InstanceType<typeof AppSettingsDensitiesSection> | null>(null)
const legacySectionRef = ref<InstanceType<typeof AppSettingsDensitiesLegacySection> | null>(null)

const openSettings = (): void => {
  draftMode.value = widgetMode.value
  isSettingsOpen.value = true
}

const closeSettings = (): void => {
  isSettingsOpen.value = false
}

const onSectionSave = (next: DensitySettings): void => {
  emit('update:config', { densitySettings: next, densityMode: draftMode.value })
}

const onLegacySectionSave = (next: LegacyDensitySettings): void => {
  emit('update:config', { legacyDensitySettings: next, densityMode: draftMode.value })
}

const saveAndClose = (): void => {
  if (isLegacy.value) legacySectionRef.value?.save()
  else densitySectionRef.value?.save()
  closeSettings()
}
</script>

<template>
  <div class="ws-densities-header">
    <span class="ws-densities-header__title">Плотности</span>
    <span class="ws-densities-header__spacer"></span>
    <UiTermIconButton
      label="Настройки виджета"
      tooltip="Настройки"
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
    </UiTermIconButton>
    <UiTermIconButton
      label="Удалить виджет"
      tooltip="Удалить виджет"
      tooltip-placement="bottom-end"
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
    </UiTermIconButton>

    <UiTermModal
      :open="isSettingsOpen"
      title="Настройки плотностей"
      @close="closeSettings"
    >
      <AppSettingsDensityModeSwitch
        :mode="draftMode"
        @update:mode="draftMode = $event"
      />
      <AppSettingsDensitiesLegacySection
        v-if="isLegacy"
        ref="legacySectionRef"
        :settings="legacySettings"
        :base-assets="ctx?.baseAssets.value ?? []"
        :server-base-sizes="ctx?.serverBaseSizes.value ?? new Map()"
        :server-default-base-size="ctx?.serverDefaultBaseSize.value ?? 0"
        :reset-to="globalLegacySettings"
        @update:settings="onLegacySectionSave"
      />
      <AppSettingsDensitiesSection
        v-else
        ref="densitySectionRef"
        :settings="settings"
        :reset-to="globalSettings"
        @update:settings="onSectionSave"
      />
      <template #footer>
        <button
          type="button"
          class="ws-densities-header__save"
          @click="saveAndClose"
        >
          Сохранить
        </button>
      </template>
    </UiTermModal>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .ws-densities-header {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 100%;
    padding-left: 4px;
  }

  & .ws-densities-header__title {
    font-size: 13px;
    font-weight: 600;
    color: var(--app-text);
    white-space: nowrap;
  }

  & .ws-densities-header__spacer {
    flex: 1;
  }
}

.ws-densities-header__save {
  height: 36px;
  padding: 0 24px;
  border: 1px solid var(--app-accent);
  border-radius: var(--app-radius-sm);
  background: var(--app-accent);
  color: #fff;
  font-size: 0.86rem;
  font-weight: 600;
  cursor: pointer;

  &:hover {
    background: color-mix(in srgb, var(--app-accent), white 12%);
  }
}
</style>
