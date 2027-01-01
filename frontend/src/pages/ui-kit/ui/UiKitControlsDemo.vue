<script setup lang="ts">
import { computed } from 'vue'
import {
  UiTermBadge,
  UiTermButton,
  UiTermEmptyState,
  UiTermIconButton,
  UiTermSpinner,
} from '@/shared/ui/terminal'
import {
  BADGE_VARS,
  BUTTON_VARS,
  EMPTY_STATE_VARS,
  ICON_BUTTON_VARS,
  SPINNER_VARS,
} from '../model/uiKitVars'
import {
  BADGE_TONES,
  BUTTON_SIZES,
  BUTTON_TONES,
  EMPTY_VARIANTS,
  useUiKitState,
} from '../model/useUiKitState'
import UiKitControl from './UiKitControl.vue'
import UiKitSection from './UiKitSection.vue'

const {
  iconButton,
  button,
  badge,
  spinner,
  emptyState,
  setBadgeTone,
  setButtonTone,
  setButtonSize,
  setEmptyVariant,
} = useUiKitState()

const iconButtonCode = computed<string>(() => `<UiTermIconButton
  label="Настройки виджета"${iconButton.tooltip ? `\n  tooltip="${iconButton.tooltip}"` : ''}
  :size="${iconButton.size}"
  :icon-size="${iconButton.iconSize}"${iconButton.active ? '\n  active' : ''}${iconButton.disabled ? '\n  disabled' : ''}
  @click="onClick"
>
  <svg …/>
</UiTermIconButton>`)

const buttonCode = computed<string>(() => `<UiTermButton
  tone="${button.tone}"
  size="${button.size}"${button.block ? '\n  block' : ''}${button.disabled ? '\n  disabled' : ''}
  @click="onClick"
>${button.text}</UiTermButton>`)

const badgeCode = computed<string>(() => `<UiTermBadge tone="${badge.tone}"${badge.outlined ? ' outlined' : ''}>${badge.text}</UiTermBadge>`)

const spinnerCode = computed<string>(() => `<UiTermSpinner
  label="${spinner.label}"
  :size="${spinner.size}"${spinner.inline ? '\n  inline' : ''}
/>`)

const emptyStateCode = computed<string>(() => `<UiTermEmptyState
  title="${emptyState.title}"${emptyState.hint ? `\n  hint="${emptyState.hint}"` : ''}
  variant="${emptyState.variant}"${emptyState.boxed ? '\n  boxed' : ''}
/>`)
</script>

<template>
  <UiKitSection
    title="UiTermIconButton"
    description="Иконочная кнопка виджетов и шапок. Внутри — mousedown.stop, чтобы клик не утаскивал панель в drag."
    usage="Скопирована в 40 файлах до кита"
    :code="iconButtonCode"
    :group="ICON_BUTTON_VARS"
  >
    <UiTermIconButton
      label="Настройки"
      :size="iconButton.size"
      :icon-size="iconButton.iconSize"
      :tooltip="iconButton.tooltip"
      :active="iconButton.active"
      :disabled="iconButton.disabled"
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
      label="Удалить"
      :size="iconButton.size"
      :icon-size="iconButton.iconSize"
      :active="iconButton.active"
      :disabled="iconButton.disabled"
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

    <template #controls>
      <UiKitControl
        label="size"
        type="range"
        :min="16"
        :max="40"
        :model-value="iconButton.size"
        @update:model-value="iconButton.size = Number($event)"
      />
      <UiKitControl
        label="iconSize"
        type="range"
        :min="8"
        :max="24"
        :model-value="iconButton.iconSize"
        @update:model-value="iconButton.iconSize = Number($event)"
      />
      <UiKitControl
        label="tooltip"
        type="text"
        :model-value="iconButton.tooltip"
        @update:model-value="iconButton.tooltip = String($event)"
      />
      <UiKitControl
        label="active"
        type="toggle"
        :model-value="iconButton.active"
        @update:model-value="iconButton.active = Boolean($event)"
      />
      <UiKitControl
        label="disabled"
        type="toggle"
        :model-value="iconButton.disabled"
        @update:model-value="iconButton.disabled = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermButton"
    description="Текстовая кнопка: primary для подтверждения, ghost для отмены, danger для удаления."
    usage="Скопирована в 19 файлах до кита"
    :code="buttonCode"
    :group="BUTTON_VARS"
  >
    <UiTermButton
      :tone="button.tone"
      :size="button.size"
      :disabled="button.disabled"
      :block="button.block"
    >{{ button.text }}</UiTermButton>
    <UiTermButton
      v-for="tone in BUTTON_TONES"
      :key="tone"
      :tone="tone"
      :size="button.size"
    >{{ tone }}</UiTermButton>

    <template #controls>
      <UiKitControl
        label="текст"
        type="text"
        :model-value="button.text"
        @update:model-value="button.text = String($event)"
      />
      <UiKitControl
        label="tone"
        type="select"
        :options="BUTTON_TONES"
        :model-value="button.tone"
        @update:model-value="setButtonTone(String($event))"
      />
      <UiKitControl
        label="size"
        type="select"
        :options="BUTTON_SIZES"
        :model-value="button.size"
        @update:model-value="setButtonSize(String($event))"
      />
      <UiKitControl
        label="block"
        type="toggle"
        :model-value="button.block"
        @update:model-value="button.block = Boolean($event)"
      />
      <UiKitControl
        label="disabled"
        type="toggle"
        :model-value="button.disabled"
        @update:model-value="button.disabled = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermBadge"
    description="Метка статуса: тип плотности, сторона сделки, требуемый план. Тон задаёт цвет по умолчанию, место вызова перебивает его переменной."
    usage="Скопирован в 14 файлах до кита"
    :code="badgeCode"
    :group="BADGE_VARS"
  >
    <UiTermBadge
      :tone="badge.tone"
      :outlined="badge.outlined"
    >{{ badge.text }}</UiTermBadge>
    <UiTermBadge
      v-for="tone in BADGE_TONES"
      :key="tone"
      :tone="tone"
      :outlined="badge.outlined"
    >{{ tone }}</UiTermBadge>

    <template #controls>
      <UiKitControl
        label="text"
        type="text"
        :model-value="badge.text"
        @update:model-value="badge.text = String($event)"
      />
      <UiKitControl
        label="tone"
        type="select"
        :options="BADGE_TONES"
        :model-value="badge.tone"
        @update:model-value="setBadgeTone(String($event))"
      />
      <UiKitControl
        label="outlined"
        type="toggle"
        :model-value="badge.outlined"
        @update:model-value="badge.outlined = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermSpinner"
    description="Индикатор загрузки с подписью. Уважает prefers-reduced-motion."
    usage="Загрузка стакана"
    :code="spinnerCode"
    :group="SPINNER_VARS"
  >
    <UiTermSpinner
      :label="spinner.label"
      :size="spinner.size"
      :inline="spinner.inline"
    />

    <template #controls>
      <UiKitControl
        label="label"
        type="text"
        :model-value="spinner.label"
        @update:model-value="spinner.label = String($event)"
      />
      <UiKitControl
        label="size"
        type="range"
        :min="10"
        :max="40"
        :model-value="spinner.size"
        @update:model-value="spinner.size = Number($event)"
      />
      <UiKitControl
        label="inline"
        type="toggle"
        :model-value="spinner.inline"
        @update:model-value="spinner.inline = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermEmptyState"
    description="Пустое состояние. block — крупная заглушка с действием, inline — одна строка внутри виджета."
    usage="Скопировано в 18 файлах до кита"
    :code="emptyStateCode"
    :group="EMPTY_STATE_VARS"
  >
    <div class="ui-kit-controls__stretch">
      <UiTermEmptyState
        :title="emptyState.title"
        :hint="emptyState.hint"
        :variant="emptyState.variant"
        :boxed="emptyState.boxed"
      >
        <UiTermButton
          v-if="emptyState.withAction"
          tone="primary"
        >Выбрать шаблон</UiTermButton>
      </UiTermEmptyState>
    </div>

    <template #controls>
      <UiKitControl
        label="title"
        type="text"
        :model-value="emptyState.title"
        @update:model-value="emptyState.title = String($event)"
      />
      <UiKitControl
        label="hint"
        type="text"
        :model-value="emptyState.hint"
        @update:model-value="emptyState.hint = String($event)"
      />
      <UiKitControl
        label="variant"
        type="select"
        :options="EMPTY_VARIANTS"
        :model-value="emptyState.variant"
        @update:model-value="setEmptyVariant(String($event))"
      />
      <UiKitControl
        label="boxed"
        type="toggle"
        :model-value="emptyState.boxed"
        @update:model-value="emptyState.boxed = Boolean($event)"
      />
      <UiKitControl
        label="слот с действием"
        type="toggle"
        :model-value="emptyState.withAction"
        @update:model-value="emptyState.withAction = Boolean($event)"
      />
    </template>
  </UiKitSection>
</template>

<style scoped lang="scss">
.ui-kit-controls__stretch {
  width: 100%;
}
</style>
