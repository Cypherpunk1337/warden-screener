<script setup lang="ts">
import { ref } from 'vue'
import AppWorkspacesTabs from './AppWorkspacesTabs.vue'
import AppWorkspacesCanvas from './AppWorkspacesCanvas.vue'
import AppWorkspaceTemplateModal from './AppWorkspaceTemplateModal.vue'
import AppWorkspaceTemplatePicker from './AppWorkspaceTemplatePicker.vue'
import { UiTermEmptyState } from '@/shared/ui/terminal'
import { useWorkspaces, isDefaultWorkspace, WORKSPACE_GRID_COLUMNS, type WidgetInstance, type WorkspaceSettings } from '../model/useWorkspaces'
import type { WorkspaceTemplate } from '../model/workspace/workspaceTemplates'

const {
  workspaces,
  activeId,
  select,
  create,
  rename,
  remove,
  updateLayout,
  updateSettings,
} = useWorkspaces()

const onTabSelect = (id: string): void => {
  select(id)
}

const isTemplatePickerOpen = ref(false)
const rootRef = ref<HTMLElement | null>(null)

const onTabCreate = (): void => {
  isTemplatePickerOpen.value = true
}

const viewportRows = (): number | undefined => {
  const pane = rootRef.value?.querySelector('.app-workspaces__pane')
  if (!(pane instanceof HTMLElement)) return undefined
  const cellHeight = pane.clientWidth / WORKSPACE_GRID_COLUMNS
  if (cellHeight <= 0) return undefined
  return pane.clientHeight / cellHeight
}

const onTemplateSelect = (template: WorkspaceTemplate): void => {
  isTemplatePickerOpen.value = false
  create('Новое пространство', template.build(viewportRows()))
}

const onEmptyTemplateSelect = (workspaceId: string, template: WorkspaceTemplate): void => {
  updateLayout(workspaceId, template.build(viewportRows()))
}

const onTabRename = (id: string, name: string): void => {
  rename(id, name)
}

const onTabRemove = (id: string): void => {
  remove(id)
}

const onLayoutUpdate = (id: string, layout: WidgetInstance[]): void => {
  updateLayout(id, layout)
}

const onSettingsUpdate = (id: string, patch: Partial<WorkspaceSettings>): void => {
  updateSettings(id, patch)
}
</script>

<template>
  <div
    ref="rootRef"
    class="app-workspaces"
  >
    <AppWorkspacesTabs
      :workspaces="workspaces"
      :active-id="activeId"
      @select="onTabSelect"
      @create="onTabCreate"
      @rename="onTabRename"
      @remove="onTabRemove"
      @update-settings="onSettingsUpdate"
    />
    <div
      v-for="ws in workspaces"
      v-show="ws.id === activeId"
      :key="ws.id"
      class="app-workspaces__pane"
    >
      <AppWorkspacesCanvas
        :workspace-id="ws.id"
        :layout="ws.layout"
        :is-active="ws.id === activeId"
        @update:layout="(l) => onLayoutUpdate(ws.id, l)"
      />
      <div
        v-if="isDefaultWorkspace(ws) && ws.layout.length === 0"
        class="app-workspaces__empty"
      >
        <UiTermEmptyState
          class="app-workspaces__empty-box"
          title="Начните с шаблона"
          hint="Или соберите пространство сами — кнопка «+ Виджет» в правом нижнем углу."
          boxed
        >
          <AppWorkspaceTemplatePicker
            :include-empty="false"
            @select="(template) => onEmptyTemplateSelect(ws.id, template)"
          />
        </UiTermEmptyState>
      </div>
    </div>
    <AppWorkspaceTemplateModal
      :is-open="isTemplatePickerOpen"
      @select="onTemplateSelect"
      @close="isTemplatePickerOpen = false"
    />
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-workspaces {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    overflow: hidden;
  }

  & .app-workspaces__pane {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
  }

  & .app-workspaces__empty {
    position: absolute;
    inset: 0;
    z-index: 5;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px;
    pointer-events: none;
  }

  & .app-workspaces__empty-box {
    width: 100%;
    max-width: 640px;
    pointer-events: auto;
  }


}
</style>
