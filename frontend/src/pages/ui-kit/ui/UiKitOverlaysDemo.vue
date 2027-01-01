<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  UiTermButton,
  UiTermMenuItem,
  UiTermModal,
  UiTermPager,
  UiTermPopover,
  UiTermSwitch,
  UiTermTooltip,
} from '@/shared/ui/terminal'
import {
  MENU_VARS,
  MODAL_VARS,
  PAGER_VARS,
  TOOLTIP_VARS,
} from '../model/uiKitVars'
import {
  MODAL_LAYERS,
  TOOLTIP_PLACEMENTS,
  useUiKitState,
} from '../model/useUiKitState'
import UiKitControl from './UiKitControl.vue'
import UiKitSection from './UiKitSection.vue'

const {
  menu,
  tooltip,
  pager,
  modal,
  switchState,
  setTooltipPlacement,
  setModalLayer,
} = useUiKitState()

const MENU_ITEMS = ['Binance', 'Bybit', 'OKX']

const menuAnchor = ref<HTMLElement | null>(null)
const menuPos = ref<{ top: number; left: number }>({ top: 0, left: 0 })

const openMenu = (): void => {
  if (!menuAnchor.value) return
  const rect = menuAnchor.value.getBoundingClientRect()
  menuPos.value = { top: rect.bottom + 4, left: rect.left }
  menu.open = true
}

const pageLabel = computed<string>(() => `${pager.page} / ${pager.total}`)

const menuCode = computed<string>(() => `<UiTermPopover
  :open="isOpen"
  :top="pos.top"
  :left="pos.left"${menu.padded ? '' : '\n  :padded="false"'}
  @close="isOpen = false"
>
  <UiTermMenuItem
    v-for="item in items"
    :active="item === current"
    @click="select(item)"
  >{{ item }}</UiTermMenuItem>
</UiTermPopover>`)

const tooltipCode = computed<string>(() => `<UiTermTooltip
  text="${tooltip.text}"
  placement="${tooltip.placement}"
>
  <button>…</button>
</UiTermTooltip>`)

const pagerCode = computed<string>(() => `<UiTermPager
  :label="pageLabel"
  :can-go-prev="page > 1"
  :can-go-next="page < total"
  @prev="page -= 1"
  @next="page += 1"
/>`)

const modalCode = computed<string>(() => `<UiTermModal
  :open="isOpen"
  title="${modal.title}"
  width="${modal.width}"
  layer="${modal.layer}"${modal.closeOnBackdrop ? '' : '\n  :close-on-backdrop="false"'}
  @close="isOpen = false"
>
  Содержимое${modal.withFooter ? '\n  <template #footer>…</template>' : ''}
</UiTermModal>`)
</script>

<template>
  <UiKitSection
    title="UiTermPopover + UiTermMenuItem"
    description="Меню по координатам: fixed, свой бэкдроп, Escape. Пункт — отдельный примитив с active и danger."
    usage="Скопировано в 11 файлах до кита"
    :code="menuCode"
    :group="MENU_VARS"
  >
    <button
      ref="menuAnchor"
      type="button"
      class="ui-kit-overlays__button"
      @click="openMenu"
    >Открыть меню</button>
    <span class="ui-kit-overlays__hint">выбрано: {{ MENU_ITEMS[menu.activeIndex] }}</span>

    <template #controls>
      <UiKitControl
        label="padded"
        type="toggle"
        :model-value="menu.padded"
        @update:model-value="menu.padded = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermTooltip"
    description="Подсказка на 8 позиций, чистый CSS без слушателей. Заменил AppTooltip, который сидел на z-index 100 и уезжал под дропдауны."
    usage="Заменил AppTooltip в 7 файлах"
    :code="tooltipCode"
    :group="TOOLTIP_VARS"
  >
    <UiTermTooltip
      :text="tooltip.text"
      :placement="tooltip.placement"
    >
      <UiTermButton>наведи на меня</UiTermButton>
    </UiTermTooltip>

    <template #controls>
      <UiKitControl
        label="text"
        type="text"
        :model-value="tooltip.text"
        @update:model-value="tooltip.text = String($event)"
      />
      <UiKitControl
        label="placement"
        type="select"
        :options="TOOLTIP_PLACEMENTS"
        :model-value="tooltip.placement"
        @update:model-value="setTooltipPlacement(String($event))"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermPager"
    description="Постраничная навигация: две стрелки и подпись между ними. Подсказки — через data-ws-tooltip."
    usage="Пагинация сетки монет"
    :code="pagerCode"
    :group="PAGER_VARS"
  >
    <UiTermPager
      :label="pageLabel"
      :can-go-prev="pager.page > 1"
      :can-go-next="pager.page < pager.total"
      @prev="pager.page -= 1"
      @next="pager.page += 1"
    />

    <template #controls>
      <UiKitControl
        label="страниц"
        type="range"
        :min="1"
        :max="20"
        :model-value="pager.total"
        @update:model-value="pager.total = Number($event)"
      />
    </template>
  </UiKitSection>

  <UiKitSection
    title="UiTermModal"
    description="Модалка: Teleport, бэкдроп, закрытие по клику мимо и по Escape. Слои берутся из токенов z-index."
    usage="Скопирована в 20 файлах, Escape-хендлер — в 12"
    :code="modalCode"
    :group="MODAL_VARS"
  >
    <UiTermButton
      tone="primary"
      @click="modal.open = true"
    >Открыть модалку</UiTermButton>

    <template #controls>
      <UiKitControl
        label="title"
        type="text"
        :model-value="modal.title"
        @update:model-value="modal.title = String($event)"
      />
      <UiKitControl
        label="width"
        type="text"
        :model-value="modal.width"
        @update:model-value="modal.width = String($event)"
      />
      <UiKitControl
        label="layer"
        type="select"
        :options="MODAL_LAYERS"
        :model-value="modal.layer"
        @update:model-value="setModalLayer(String($event))"
      />
      <UiKitControl
        label="closeOnBackdrop"
        type="toggle"
        :model-value="modal.closeOnBackdrop"
        @update:model-value="modal.closeOnBackdrop = Boolean($event)"
      />
      <UiKitControl
        label="футер"
        type="toggle"
        :model-value="modal.withFooter"
        @update:model-value="modal.withFooter = Boolean($event)"
      />
    </template>
  </UiKitSection>

  <UiTermPopover
    :open="menu.open"
    :top="menuPos.top"
    :left="menuPos.left"
    :padded="menu.padded"
    @close="menu.open = false"
  >
    <UiTermMenuItem
      v-for="(item, index) in MENU_ITEMS"
      :key="item"
      :active="index === menu.activeIndex"
      @click="menu.activeIndex = index; menu.open = false"
    >{{ item }}</UiTermMenuItem>
    <UiTermMenuItem
      danger
      @click="menu.open = false"
    >Удалить</UiTermMenuItem>
  </UiTermPopover>

  <UiTermModal
    :open="modal.open"
    :title="modal.title"
    :width="modal.width"
    :layer="modal.layer"
    :close-on-backdrop="modal.closeOnBackdrop"
    @close="modal.open = false"
  >
    <p class="ui-kit-overlays__modal-text">
      Содержимое модалки. Escape и клик по подложке закрывают её без единой строки кода на месте вызова.
    </p>
    <UiTermSwitch
      :model-value="switchState.value"
      label="Вложенный UiTermSwitch"
      @update:model-value="switchState.value = $event"
    />
    <template
      v-if="modal.withFooter"
      #footer
    >
      <UiTermButton @click="modal.open = false">Отмена</UiTermButton>
      <UiTermButton
        tone="primary"
        @click="modal.open = false"
      >Готово</UiTermButton>
    </template>
  </UiTermModal>
</template>

<style scoped lang="scss">
.ui-kit-overlays__hint {
  color: var(--app-muted);
  font-family: var(--app-font-mono);
  font-size: 11px;
}

.ui-kit-overlays__button {
  height: 30px;
  padding: 0 14px;
  border: 1px solid var(--app-accent);
  border-radius: var(--app-radius-sm);
  background: var(--app-accent);
  color: #0a0a0b;
  font-family: inherit;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}

.ui-kit-overlays__modal-text {
  margin: 0 0 12px;
  font-size: 13px;
}
</style>
