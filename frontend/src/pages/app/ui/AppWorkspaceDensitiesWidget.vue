<script setup lang="ts">
import { computed, inject } from 'vue'
import type { DensityMode } from '@/shared/api/types'
import { useDensityMode } from '@/shared/composables/useDensityMode'
import { parseLegacySettings, type LegacyDensitySettings } from '../model/density/legacySettings'
import { parseSettings, type DensitySettings } from '../model/density/settings'
import { DensityWorkspaceContextKey, widgetDensityMode, type DensityOpenPayload } from '../model/density/workspaceContext'
import type { WidgetInstance } from '../model/useWorkspaces'
import AppDensities from './AppDensities.vue'

const props = defineProps<{
  widget: WidgetInstance
}>()

const emit = defineEmits<{
  'update:config': [patch: Record<string, unknown>]
  'open-chart': [payload: DensityOpenPayload]
  'open-tigertrade': [payload: DensityOpenPayload]
  'open-vataga': [payload: DensityOpenPayload]
}>()

const ctx = inject(DensityWorkspaceContextKey, null)
const { densityMode } = useDensityMode()

const mode = computed<DensityMode>(() => widgetDensityMode(props.widget.config, ctx?.mode.value ?? densityMode.value))

const settings = computed<DensitySettings>(() => parseSettings(props.widget.config?.densitySettings))

const legacySettings = computed<LegacyDensitySettings>(() => parseLegacySettings(props.widget.config?.legacyDensitySettings))

const onUpdateSettings = (next: DensitySettings): void => {
  emit('update:config', { densitySettings: next })
}

const onUpdateLegacySettings = (next: LegacyDensitySettings): void => {
  emit('update:config', { legacyDensitySettings: next })
}
</script>

<template>
  <AppDensities
    :mode="mode"
    :settings="settings"
    :legacy-settings="legacySettings"
    @update:settings="onUpdateSettings"
    @update:legacy-settings="onUpdateLegacySettings"
    @open-chart="emit('open-chart', $event)"
    @open-tigertrade="emit('open-tigertrade', $event)"
    @open-vataga="emit('open-vataga', $event)"
  />
</template>
