<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { UiTermButton, UiTermModal, UiTermPopover, UiTermSwitch, UiTermTooltip } from '@/shared/ui/terminal'
import type { Workspace, WorkspaceSettings } from '../model/useWorkspaces'

interface Props {
  workspaces: Workspace[]
  activeId: string | null
}

const props = defineProps<Props>()

const emit = defineEmits<{
  select: [id: string]
  create: []
  rename: [id: string, name: string]
  remove: [id: string]
  'update-settings': [id: string, patch: Partial<WorkspaceSettings>]
}>()

const settingsOpenId = ref<string | null>(null)
const settingsPos = ref<{ top: number; left: number } | null>(null)

const settingsWorkspace = computed<Workspace | null>(
  () => props.workspaces.find((w) => w.id === settingsOpenId.value) ?? null
)

const openSettings = (ws: Workspace, event: MouseEvent): void => {
  event.stopPropagation()
  if (settingsOpenId.value === ws.id) {
    settingsOpenId.value = null
    return
  }
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  settingsPos.value = { top: rect.bottom + 6, left: rect.left }
  settingsOpenId.value = ws.id
}

const closeSettings = (): void => {
  settingsOpenId.value = null
}

const onToggleNotifications = (value: boolean): void => {
  if (!settingsOpenId.value) return
  emit('update-settings', settingsOpenId.value, { showNotifications: value })
}

const editingId = ref<string | null>(null)
const editingName = ref('')
const inputRef = ref<HTMLInputElement | HTMLInputElement[] | null>(null)

const beginEdit = (workspace: Workspace): void => {
  editingId.value = workspace.id
  editingName.value = workspace.name
  void nextTick(() => {
    const el = Array.isArray(inputRef.value) ? inputRef.value[0] : inputRef.value
    el?.focus()
    el?.select()
  })
}

const commitEdit = (): void => {
  if (!editingId.value) return
  const trimmed = editingName.value.trim()
  if (trimmed) emit('rename', editingId.value, trimmed)
  editingId.value = null
}

const cancelEdit = (): void => {
  editingId.value = null
}

const pendingDelete = ref<Workspace | null>(null)

const onRemoveClick = (workspace: Workspace, event: MouseEvent): void => {
  event.stopPropagation()
  pendingDelete.value = workspace
}

const cancelDelete = (): void => {
  pendingDelete.value = null
}

const confirmDelete = (): void => {
  const ws = pendingDelete.value
  if (!ws) return
  emit('remove', ws.id)
  pendingDelete.value = null
}

const onEditClick = (workspace: Workspace, event: MouseEvent): void => {
  event.stopPropagation()
  beginEdit(workspace)
}

const onGlobalKeydown = (e: KeyboardEvent): void => {
  if (e.key !== 'Escape') return
  if (settingsOpenId.value) closeSettings()
}

onMounted(() => {
  window.addEventListener('keydown', onGlobalKeydown)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onGlobalKeydown)
})
</script>

<template>
  <div
    class="app-workspaces-tabs"
    role="tablist"
    aria-label="Workspace"
  >
    <div
      v-for="ws in workspaces"
      :key="ws.id"
      role="tab"
      tabindex="0"
      class="app-workspaces-tab"
      :class="{ 'app-workspaces-tab_active': ws.id === activeId }"
      :aria-selected="ws.id === activeId"
      @click="emit('select', ws.id)"
      @dblclick="beginEdit(ws)"
      @keydown.enter.self="emit('select', ws.id)"
    >
      <input
        v-if="editingId === ws.id"
        ref="inputRef"
        v-model="editingName"
        class="app-workspaces-tab__input"
        placeholder="Имя пространства"
        title="Enter — сохранить, Esc — отменить"
        @keydown.enter.stop="commitEdit"
        @keydown.escape.stop="cancelEdit"
        @blur="commitEdit"
        @click.stop
      >
      <span
        v-else
        class="app-workspaces-tab__name"
      >{{ ws.name }}</span>
      <template v-if="editingId === ws.id">
        <UiTermTooltip
          text="Сохранить (Enter)"
          placement="bottom-center"
          class="app-workspaces-tab__action app-workspaces-tab__action_right2"
        >
          <button
            type="button"
            class="app-workspaces-tab__save"
            aria-label="Сохранить"
            @mousedown.prevent
            @click.stop="commitEdit"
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
              <path d="M4.5 12.75l6 6 9-13.5" />
            </svg>
          </button>
        </UiTermTooltip>
        <UiTermTooltip
          text="Отменить (Esc)"
          placement="bottom-center"
          class="app-workspaces-tab__action app-workspaces-tab__action_right1"
        >
          <button
            type="button"
            class="app-workspaces-tab__cancel"
            aria-label="Отменить"
            @mousedown.prevent
            @click.stop="cancelEdit"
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
        </UiTermTooltip>
      </template>
      <template v-else>
        <UiTermTooltip
          v-if="ws.id === activeId"
          text="Настройки пространства"
          placement="bottom-center"
          class="app-workspaces-tab__action app-workspaces-tab__action_right3"
        >
          <button
            type="button"
            class="app-workspaces-tab__settings"
            :class="{ 'app-workspaces-tab__settings_active': settingsOpenId === ws.id }"
            aria-label="Настройки пространства"
            @click="openSettings(ws, $event)"
          >
            <svg
              xmlns="http://www.w3.org/2000/svg"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.8"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="M10.343 3.94c.09-.542.56-.94 1.11-.94h1.093c.55 0 1.02.398 1.11.94l.149.894c.07.424.384.764.78.93.398.164.855.142 1.205-.108l.737-.527a1.125 1.125 0 0 1 1.45.12l.773.774c.39.389.44 1.002.12 1.45l-.527.737c-.25.35-.272.806-.107 1.204.165.397.505.71.93.78l.893.15c.543.09.94.56.94 1.109v1.094c0 .55-.397 1.02-.94 1.11l-.893.149c-.425.07-.765.383-.93.78-.165.398-.143.854.107 1.204l.527.738c.32.447.269 1.06-.12 1.45l-.774.773a1.125 1.125 0 0 1-1.449.12l-.738-.527c-.35-.25-.806-.272-1.203-.107-.397.165-.71.505-.781.929l-.149.894c-.09.542-.56.94-1.11.94h-1.094c-.55 0-1.019-.398-1.11-.94l-.148-.894c-.071-.424-.384-.764-.781-.93-.398-.164-.854-.142-1.204.108l-.738.527c-.447.32-1.06.269-1.45-.12l-.773-.774a1.125 1.125 0 0 1-.12-1.45l.527-.737c.25-.35.273-.806.108-1.204-.165-.397-.505-.71-.93-.78l-.894-.15c-.542-.09-.94-.56-.94-1.109v-1.094c0-.55.398-1.02.94-1.11l.894-.149c.424-.07.765-.383.93-.78.165-.398.143-.854-.108-1.204l-.526-.738a1.125 1.125 0 0 1 .12-1.45l.773-.773a1.125 1.125 0 0 1 1.45-.12l.737.527c.35.25.807.272 1.204.107.397-.165.71-.505.78-.929l.15-.894z" />
              <path d="M15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0z" />
            </svg>
          </button>
        </UiTermTooltip>
        <UiTermTooltip
          text="Переименовать"
          placement="bottom-center"
          class="app-workspaces-tab__action app-workspaces-tab__action_right2"
        >
          <button
            type="button"
            class="app-workspaces-tab__edit"
            aria-label="Переименовать пространство"
            @click="onEditClick(ws, $event)"
          >
            <svg
              xmlns="http://www.w3.org/2000/svg"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.8"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="M16.862 4.487l1.687-1.688a1.875 1.875 0 1 1 2.652 2.652L10.582 16.07a4.5 4.5 0 0 1-1.897 1.13L6 18l.8-2.685a4.5 4.5 0 0 1 1.13-1.897l8.932-8.931zm0 0L19.5 7.125M18 14v4.75A2.25 2.25 0 0 1 15.75 21H5.25A2.25 2.25 0 0 1 3 18.75V8.25A2.25 2.25 0 0 1 5.25 6H10" />
            </svg>
          </button>
        </UiTermTooltip>
        <UiTermTooltip
          text="Удалить пространство"
          placement="bottom-center"
          class="app-workspaces-tab__action app-workspaces-tab__action_right1"
        >
          <button
            type="button"
            class="app-workspaces-tab__close"
            aria-label="Удалить пространство"
            @click="onRemoveClick(ws, $event)"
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
        </UiTermTooltip>
      </template>
    </div>
    <UiTermModal
      :open="pendingDelete !== null"
      title="Удалить пространство?"
      width="420px"
      layer="overlay"
      @close="cancelDelete"
    >
      <template v-if="pendingDelete">
        Пространство <strong>«{{ pendingDelete.name }}»</strong> и все его виджеты будут удалены. Действие нельзя отменить.
      </template>
      <template #footer>
        <UiTermButton @click="cancelDelete">Отмена</UiTermButton>
        <UiTermButton
          tone="danger"
          @click="confirmDelete"
        >Удалить</UiTermButton>
      </template>
    </UiTermModal>
    <UiTermPopover
      :open="settingsWorkspace !== null && settingsPos !== null"
      :top="settingsPos?.top ?? 0"
      :left="settingsPos?.left ?? 0"
      width="280px"
      @close="closeSettings"
    >
      <div
        v-if="settingsWorkspace"
        class="app-workspaces-settings__title"
      >Настройки пространства</div>
      <UiTermSwitch
        v-if="settingsWorkspace"
        :model-value="settingsWorkspace.settings.showNotifications"
        label="Показывать уведомления"
        hint="Всплывающие уведомления (импульсы, плотности, TWAP, алерты) в этом пространстве."
        @update:model-value="onToggleNotifications"
      />
    </UiTermPopover>
    <UiTermTooltip
      text="Создать пространство"
      placement="bottom-center"
      class="app-workspaces-tabs__add-wrap"
    >
      <button
        type="button"
        class="app-workspaces-tabs__add"
        aria-label="Создать пространство"
        @click="emit('create')"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M12 4.5v15m7.5-7.5h-15" />
        </svg>
      </button>
    </UiTermTooltip>
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-workspaces-tabs {
    display: flex;
    align-items: stretch;
    gap: 0;
    height: 32px;
    margin: 3px 3px 0;
    padding: 0 12px;
    flex-shrink: 0;
    border: 1px solid var(--app-border);
    border-radius: 3px;
    background: var(--app-surface-solid);
    overflow: visible;
    position: relative;
    z-index: 2;
  }

  & .app-workspaces-tab {
    position: relative;
    height: 100%;
    margin: 0 2px;
    padding: 0 56px 0 14px;
    color: var(--app-muted);
    cursor: pointer;
    white-space: nowrap;
    display: inline-flex;
    align-items: center;
    line-height: 1;
    font-family: inherit;
    font-size: 13px;
    flex-shrink: 0;
    user-select: none;
    border-radius: 8px 8px 0 0;

    &:hover:not(.app-workspaces-tab_active) {
      color: var(--app-text-strong);
      background: rgb(var(--app-overlay-rgb) / 0.03);
    }

    &:focus {
      outline: none;
    }
  }

  & .app-workspaces-tab_active {
    padding-right: 80px;
    background: rgb(var(--app-overlay-rgb) / 0.06);
    color: var(--app-text);
    cursor: default;
    margin: 0 2px;
    height: 100%;
    box-shadow:
      inset 0 1px 0 0 var(--app-border),
      inset 1px 0 0 0 var(--app-border),
      inset -1px 0 0 0 var(--app-border);
    border-radius: 8px 8px 0 0;

    & .app-workspaces-tab__name {
      text-decoration: none;
    }
  }

  & .app-workspaces-tab__name {
    position: relative;
    top: -1px;
  }

  & .app-workspaces-tab__input {
    position: relative;
    top: -1px;
    field-sizing: content;
    min-width: 4px;
    max-width: 240px;
    padding: 0;
    margin: 0;
    border: none;
    background: transparent;
    color: var(--app-text);
    caret-color: var(--app-accent);
    font: inherit;
    font-size: 13px;
    line-height: inherit;

    &:focus {
      outline: none;
    }

    &::selection {
      background: rgba(245, 158, 11, 0.35);
    }
  }

  & .app-workspaces-tab__action {
    position: absolute;
    top: 50%;
    transform: translateY(-50%);
  }

  & .app-workspaces-tab__action_right1 {
    right: 6px;
  }

  & .app-workspaces-tab__action_right2 {
    right: 30px;
  }

  & .app-workspaces-tab__action_right3 {
    right: 54px;
  }

  & .app-workspaces-tab__edit,
  & .app-workspaces-tab__close,
  & .app-workspaces-tab__save,
  & .app-workspaces-tab__cancel,
  & .app-workspaces-tab__settings {
    width: 20px;
    height: 20px;
    padding: 0;
    border: none;
    background: transparent;
    cursor: pointer;
    line-height: 1;
    border-radius: 6px;
    display: inline-flex;
    align-items: center;
    justify-content: center;

    & > svg {
      width: 14px;
      height: 14px;
      display: block;
    }

    &:hover {
      background: rgb(var(--app-overlay-rgb) / 0.08);
    }
  }

  & .app-workspaces-tab__edit {
    color: var(--app-muted);

    &:hover {
      color: var(--app-text);
    }
  }

  & .app-workspaces-tab__close {
    color: var(--app-muted);

    &:hover {
      color: var(--app-text);
    }
  }

  & .app-workspaces-tab__save {
    color: var(--app-accent);

    &:hover {
      color: var(--app-accent-strong);
    }
  }

  & .app-workspaces-tab__cancel {
    color: var(--app-muted);

    &:hover {
      color: var(--app-text);
    }
  }

  & .app-workspaces-tab__settings {
    color: var(--app-muted);

    &:hover {
      color: var(--app-text);
    }
  }

  & .app-workspaces-tab__settings_active {
    color: var(--app-accent);
    background: rgb(var(--app-overlay-rgb) / 0.08);
  }

  & .app-workspaces-tabs__add-wrap {
    height: 100%;
    flex-shrink: 0;
    display: inline-flex;
    align-items: center;
  }

  & .app-workspaces-tabs__add {
    width: 28px;
    height: 24px;
    padding: 0;
    border: none;
    background: transparent;
    color: var(--app-muted);
    cursor: pointer;
    line-height: 1;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: 6px;

    & > svg {
      width: 14px;
      height: 14px;
      display: block;
    }

    &:hover {
      color: var(--app-text);
      background: rgb(var(--app-overlay-rgb) / 0.06);
    }
  }
}






.app-workspaces-settings__title {
  padding: 6px 10px;
  font-size: 12px;
  font-weight: 600;
  color: var(--app-muted);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}




</style>
