<script setup lang="ts">
import { computed } from 'vue'
import {
  UiTermColorInput,
  UiTermFillSlider,
  UiTermNumberInput,
  UiTermSegmented,
  UiTermSelect,
  UiTermSlider,
  UiTermSwitch,
  UiTermTextInput,
} from '@/shared/ui/terminal'
import type { UiTermSegment, UiTermSelectOption } from '@/shared/ui/terminal'
import {
  COLOR_INPUT_VARS,
  FILL_SLIDER_VARS,
  NUMBER_INPUT_VARS,
  SEGMENTED_VARS,
  SELECT_VARS,
  SLIDER_VARS,
  SWITCH_VARS,
  TEXT_INPUT_VARS,
} from '../model/uiKitVars'
import {
  SEGMENTED_VARIANTS,
  SWITCH_VARIANTS,
  useUiKitState,
} from '../model/useUiKitState'
import UiKitControl from './UiKitControl.vue'
import UiKitSection from './UiKitSection.vue'

const {
  switchState,
  segmented,
  numberInput,
  textInput,
  colorInput,
  select,
  slider,
  fillSlider,
  setSwitchVariant,
  setSegmentedVariant,
} = useUiKitState()

const SEGMENTS: readonly UiTermSegment[] = [
  { value: 'ticks', label: 'Тики' },
  { value: 'percent', label: '%' },
  { value: 'usd', label: '$' },
]

const EXCHANGES: readonly UiTermSelectOption[] = [
  { value: 'binance', label: 'Binance' },
  { value: 'bybit', label: 'Bybit' },
  { value: 'okx', label: 'OKX' },
  { value: 'gate', label: 'Gate', disabled: true },
]

const switchCode = computed<string>(() => `<UiTermSwitch
  v-model="value"
  label="${switchState.label}"${switchState.hint ? `\n  hint="${switchState.hint}"` : ''}
  variant="${switchState.variant}"${switchState.disabled ? '\n  disabled' : ''}
/>`)

const segmentedCode = computed<string>(() => `<UiTermSegmented
  v-model="mode"
  :options="MODES"
  variant="${segmented.variant}"${segmented.block ? '\n  block' : ''}
/>`)

const numberInputCode = computed<string>(() => `<UiTermNumberInput
  v-model="value"
  placeholder="${numberInput.placeholder}"
  width="${numberInput.width}"${numberInput.accented ? '\n  accented' : ''}${numberInput.disabled ? '\n  disabled' : ''}
/>`)

const textInputCode = computed<string>(() => `<UiTermTextInput
  v-model="query"
  placeholder="${textInput.placeholder}"
  width="${textInput.width}"${textInput.accented ? '\n  accented' : ''}${textInput.disabled ? '\n  disabled' : ''}
/>`)

const colorInputCode = computed<string>(() => `<UiTermColorInput v-model="color"${colorInput.disabled ? ' disabled' : ''} />`)

const selectCode = computed<string>(() => `<UiTermSelect
  v-model="exchange"
  :options="EXCHANGES"
  width="${select.width}"${select.disabled ? '\n  disabled' : ''}
/>`)

const sliderCode = computed<string>(() => `<UiTermSlider
  v-model="volume"
  :min="0"
  :max="100"
  :value-label="\`\${volume}%\`"${slider.showValue ? '' : '\n  :show-value="false"'}${slider.disabled ? '\n  disabled' : ''}
/>`)

const fillSliderCode = computed<string>(() => `<UiTermFillSlider
  v-model="minVolume"
  :min="0"
  :max="100"${fillSlider.label ? `\n  label="${fillSlider.label}"` : ''}
  :value-label="format(minVolume)"
  @commit="save"
/>`)
</script>

<template>
  <UiKitSection
    title="UiTermSwitch"
    description="Ряд с чекбоксом. row — настройки в попапе, inline — подпись слева и чекбокс справа в панелях виджетов."
    usage="Скопирован в 10 файлах под 6 разными именами классов"
    :code="switchCode"
    :group="SWITCH_VARS"
  >
    <div class="ui-kit-forms__stretch">
      <UiTermSwitch
        :model-value="switchState.value"
        :label="switchState.label"
        :hint="switchState.hint"
        :variant="switchState.variant"
        :disabled="switchState.disabled"
        @update:model-value="switchState.value = $event"
      />
    </div>

    <template #controls>
      <UiKitControl
        label="label"
        type="text"
        :model-value="switchState.label"
        @update:model-value="switchState.label = String($event)"
      />
      <UiKitControl
        label="hint"
        type="text"
        :model-value="switchState.hint"
        @update:model-value="switchState.hint = String($event)"
      />
      <UiKitControl
        label="variant"
        type="select"
        :options="SWITCH_VARIANTS"
        :model-value="switchState.variant"
        @update:model-value="setSwitchVariant(String($event))"
      />
      <UiKitControl
        label="disabled"
        type="toggle"
        :model-value="switchState.disabled"
        @update:model-value="switchState.disabled = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermSegmented"
    description="Переключатель из нескольких кнопок. outlined — режимы в панелях, underline — вкладки виджета."
    usage="Заменил сегменты стакана и вкладки TWAP"
    :code="segmentedCode"
    :group="SEGMENTED_VARS"
  >
    <div class="ui-kit-forms__stretch">
      <UiTermSegmented
        :model-value="segmented.value"
        :options="SEGMENTS"
        :variant="segmented.variant"
        :block="segmented.block"
        @update:model-value="segmented.value = $event"
      />
    </div>

    <template #controls>
      <UiKitControl
        label="variant"
        type="select"
        :options="SEGMENTED_VARIANTS"
        :model-value="segmented.variant"
        @update:model-value="setSegmentedVariant(String($event))"
      />
      <UiKitControl
        label="block"
        type="toggle"
        :model-value="segmented.block"
        @update:model-value="segmented.block = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermNumberInput"
    description="Числовое поле: моноширинные цифры, спиннеры убраны, пустая строка возвращает null. Наружу отдаёт focus()."
    usage="Скопировано в 10 файлах до кита"
    :code="numberInputCode"
    :group="NUMBER_INPUT_VARS"
  >
    <UiTermNumberInput
      :model-value="numberInput.value"
      :placeholder="numberInput.placeholder"
      :width="numberInput.width"
      :accented="numberInput.accented"
      :disabled="numberInput.disabled"
      @update:model-value="numberInput.value = $event"
    />
    <span class="ui-kit-forms__hint">modelValue: {{ numberInput.value === null ? 'null' : numberInput.value }}</span>

    <template #controls>
      <UiKitControl
        label="placeholder"
        type="text"
        :model-value="numberInput.placeholder"
        @update:model-value="numberInput.placeholder = String($event)"
      />
      <UiKitControl
        label="width"
        type="text"
        :model-value="numberInput.width"
        @update:model-value="numberInput.width = String($event)"
      />
      <UiKitControl
        label="accented"
        type="toggle"
        :model-value="numberInput.accented"
        @update:model-value="numberInput.accented = Boolean($event)"
      />
      <UiKitControl
        label="disabled"
        type="toggle"
        :model-value="numberInput.disabled"
        @update:model-value="numberInput.disabled = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermTextInput"
    description="Текстовое поле и поиск. Наружу отдаёт focus() и select(), поэтому ref на компоненте работает как на input."
    usage="Скопировано в 15 файлах до кита"
    :code="textInputCode"
    :group="TEXT_INPUT_VARS"
  >
    <UiTermTextInput
      :model-value="textInput.value"
      :placeholder="textInput.placeholder"
      :width="textInput.width"
      :accented="textInput.accented"
      :disabled="textInput.disabled"
      @update:model-value="textInput.value = $event"
    />

    <template #controls>
      <UiKitControl
        label="placeholder"
        type="text"
        :model-value="textInput.placeholder"
        @update:model-value="textInput.placeholder = String($event)"
      />
      <UiKitControl
        label="width"
        type="text"
        :model-value="textInput.width"
        @update:model-value="textInput.width = String($event)"
      />
      <UiKitControl
        label="accented"
        type="toggle"
        :model-value="textInput.accented"
        @update:model-value="textInput.accented = Boolean($event)"
      />
      <UiKitControl
        label="disabled"
        type="toggle"
        :model-value="textInput.disabled"
        @update:model-value="textInput.disabled = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermColorInput"
    description="Нативный пикер с приведённым к терминалу свотчем — вендорные псевдоэлементы уже причёсаны."
    usage="Скопирован в 4 файлах до кита"
    :code="colorInputCode"
    :group="COLOR_INPUT_VARS"
  >
    <UiTermColorInput
      :model-value="colorInput.value"
      :disabled="colorInput.disabled"
      @update:model-value="colorInput.value = $event"
    />
    <span class="ui-kit-forms__hint">{{ colorInput.value }}</span>

    <template #controls>
      <UiKitControl
        label="disabled"
        type="toggle"
        :model-value="colorInput.disabled"
        @update:model-value="colorInput.disabled = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermSelect"
    description="Дропдаун-селект вместо нативного: триггер плюс UiTermPopover со списком. Опция умеет быть disabled."
    usage="Заменил 5 нативных select в редакторе алертов и 2 в настройках ОИ"
    :code="selectCode"
    :group="SELECT_VARS"
  >
    <UiTermSelect
      :model-value="select.value"
      :options="EXCHANGES"
      :width="select.width"
      :disabled="select.disabled"
      @update:model-value="select.value = $event"
    />

    <template #controls>
      <UiKitControl
        label="width"
        type="text"
        :model-value="select.width"
        @update:model-value="select.width = String($event)"
      />
      <UiKitControl
        label="disabled"
        type="toggle"
        :model-value="select.disabled"
        @update:model-value="select.disabled = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermSlider"
    description="Обычный ползунок с подписью значения справа."
    usage="Громкость уведомлений и настройки плотностей"
    :code="sliderCode"
    :group="SLIDER_VARS"
  >
    <div class="ui-kit-forms__stretch">
      <UiTermSlider
        :model-value="slider.value"
        :value-label="`${slider.value}%`"
        :show-value="slider.showValue"
        :disabled="slider.disabled"
        @update:model-value="slider.value = $event"
      />
    </div>

    <template #controls>
      <UiKitControl
        label="showValue"
        type="toggle"
        :model-value="slider.showValue"
        @update:model-value="slider.showValue = Boolean($event)"
      />
      <UiKitControl
        label="disabled"
        type="toggle"
        :model-value="slider.disabled"
        @update:model-value="slider.disabled = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermFillSlider"
    description="Ползунок-заливка: невидимый range поверх залитого бара. Отдельное событие commit — для тех, кто грузит данные только по отпусканию."
    usage="Было 3 копии: тулбар, карточка плотностей, фильтры сайдбара"
    :code="fillSliderCode"
    :group="FILL_SLIDER_VARS"
  >
    <div class="ui-kit-forms__stretch">
      <UiTermFillSlider
        :model-value="fillSlider.value"
        :label="fillSlider.label"
        :value-label="`$${fillSlider.value}M`"
        :disabled="fillSlider.disabled"
        @update:model-value="fillSlider.value = $event"
      />
    </div>

    <template #controls>
      <UiKitControl
        label="label"
        type="text"
        :model-value="fillSlider.label"
        @update:model-value="fillSlider.label = String($event)"
      />
      <UiKitControl
        label="disabled"
        type="toggle"
        :model-value="fillSlider.disabled"
        @update:model-value="fillSlider.disabled = Boolean($event)"
      />
    </template>
  </UiKitSection>
</template>

<style scoped lang="scss">
.ui-kit-forms__stretch {
  width: 100%;
}

.ui-kit-forms__hint {
  color: var(--app-muted);
  font-family: var(--app-font-mono);
  font-size: 11px;
}
</style>
