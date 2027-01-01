import { reactive } from 'vue'

export const BADGE_TONES = ['accent', 'success', 'danger', 'muted'] as const
export const SWITCH_VARIANTS = ['row', 'inline'] as const
export const EMPTY_VARIANTS = ['block', 'inline'] as const
export const MODAL_LAYERS = ['modal', 'overlay'] as const
export const BUTTON_TONES = ['primary', 'ghost', 'danger'] as const
export const BUTTON_SIZES = ['sm', 'md'] as const
export const SEGMENTED_VARIANTS = ['outlined', 'underline'] as const
export const TOOLTIP_PLACEMENTS = [
  'top-start', 'top-center', 'top-end',
  'bottom-start', 'bottom-center', 'bottom-end',
  'left', 'right',
] as const

export type BadgeTone = typeof BADGE_TONES[number]
export type SwitchVariant = typeof SWITCH_VARIANTS[number]
export type EmptyVariant = typeof EMPTY_VARIANTS[number]
export type ModalLayer = typeof MODAL_LAYERS[number]
export type ButtonTone = typeof BUTTON_TONES[number]
export type ButtonSize = typeof BUTTON_SIZES[number]
export type SegmentedVariant = typeof SEGMENTED_VARIANTS[number]
export type TooltipPlacement = typeof TOOLTIP_PLACEMENTS[number]

const includes = <T extends string>(list: readonly T[], value: string): value is T =>
  (list as readonly string[]).includes(value)

export interface IconButtonState {
  size: number
  iconSize: number
  tooltip: string
  active: boolean
  disabled: boolean
}

export interface BadgeState {
  text: string
  tone: BadgeTone
  outlined: boolean
}

export interface SwitchState {
  value: boolean
  label: string
  hint: string
  variant: SwitchVariant
  disabled: boolean
}

export interface EmptyStateState {
  title: string
  hint: string
  variant: EmptyVariant
  boxed: boolean
  withAction: boolean
}

export interface ButtonState {
  text: string
  tone: ButtonTone
  size: ButtonSize
  disabled: boolean
  block: boolean
}

export interface NumberInputState {
  value: number | null
  placeholder: string
  width: string
  accented: boolean
  disabled: boolean
}

export interface MenuState {
  open: boolean
  activeIndex: number
  padded: boolean
}

export interface TextInputState {
  value: string
  placeholder: string
  width: string
  accented: boolean
  disabled: boolean
}

export interface SegmentedState {
  value: string
  variant: SegmentedVariant
  block: boolean
}

export interface SelectState {
  value: string
  width: string
  disabled: boolean
}

export interface SliderState {
  value: number
  showValue: boolean
  disabled: boolean
}

export interface FillSliderState {
  value: number
  label: string
  disabled: boolean
}

export interface TooltipState {
  text: string
  placement: TooltipPlacement
}

export interface ColorInputState {
  value: string
  disabled: boolean
}

export interface PagerState {
  page: number
  total: number
}

export interface SpinnerState {
  label: string
  size: number
  inline: boolean
}

export interface ModalState {
  open: boolean
  title: string
  width: string
  layer: ModalLayer
  closeOnBackdrop: boolean
  withFooter: boolean
}

export const useUiKitState = () => {
  const iconButton = reactive<IconButtonState>({
    size: 22,
    iconSize: 14,
    tooltip: 'Настройки',
    active: false,
    disabled: false,
  })

  const badge = reactive<BadgeState>({
    text: 'ICEBERG',
    tone: 'accent',
    outlined: true,
  })

  const switchState = reactive<SwitchState>({
    value: true,
    label: 'Показывать уведомления',
    hint: 'Всплывающие уведомления в этом пространстве.',
    variant: 'row',
    disabled: false,
  })

  const emptyState = reactive<EmptyStateState>({
    title: 'Начните с шаблона',
    hint: 'Или соберите пространство сами — кнопка «+ Виджет» в правом нижнем углу.',
    variant: 'block',
    boxed: true,
    withAction: true,
  })

  const button = reactive<ButtonState>({
    text: 'Сохранить',
    tone: 'primary',
    size: 'md',
    disabled: false,
    block: false,
  })

  const numberInput = reactive<NumberInputState>({
    value: 25,
    placeholder: '—',
    width: '90px',
    accented: false,
    disabled: false,
  })

  const menu = reactive<MenuState>({
    open: false,
    activeIndex: 0,
    padded: true,
  })

  const textInput = reactive<TextInputState>({
    value: 'BTCUSDT',
    placeholder: 'Поиск по монете',
    width: '160px',
    accented: false,
    disabled: false,
  })

  const segmented = reactive<SegmentedState>({
    value: 'ticks',
    variant: 'outlined',
    block: false,
  })

  const select = reactive<SelectState>({
    value: 'binance',
    width: '160px',
    disabled: false,
  })

  const slider = reactive<SliderState>({
    value: 60,
    showValue: true,
    disabled: false,
  })

  const fillSlider = reactive<FillSliderState>({
    value: 40,
    label: '24ч',
    disabled: false,
  })

  const tooltip = reactive<TooltipState>({
    text: 'Перетащите, чтобы задать минимальный объём',
    placement: 'bottom-center',
  })

  const colorInput = reactive<ColorInputState>({
    value: '#f59e0b',
    disabled: false,
  })

  const pager = reactive<PagerState>({
    page: 1,
    total: 7,
  })

  const spinner = reactive<SpinnerState>({
    label: 'Загрузка стакана…',
    size: 14,
    inline: false,
  })

  const modal = reactive<ModalState>({
    open: false,
    title: 'Настройки плотностей',
    width: '520px',
    layer: 'modal',
    closeOnBackdrop: true,
    withFooter: true,
  })

  const setBadgeTone = (value: string): void => {
    if (includes(BADGE_TONES, value)) badge.tone = value
  }

  const setSwitchVariant = (value: string): void => {
    if (includes(SWITCH_VARIANTS, value)) switchState.variant = value
  }

  const setEmptyVariant = (value: string): void => {
    if (includes(EMPTY_VARIANTS, value)) emptyState.variant = value
  }

  const setModalLayer = (value: string): void => {
    if (includes(MODAL_LAYERS, value)) modal.layer = value
  }

  const setButtonTone = (value: string): void => {
    if (includes(BUTTON_TONES, value)) button.tone = value
  }

  const setButtonSize = (value: string): void => {
    if (includes(BUTTON_SIZES, value)) button.size = value
  }

  const setSegmentedVariant = (value: string): void => {
    if (includes(SEGMENTED_VARIANTS, value)) segmented.variant = value
  }

  const setTooltipPlacement = (value: string): void => {
    if (includes(TOOLTIP_PLACEMENTS, value)) tooltip.placement = value
  }

  return {
    iconButton,
    button,
    numberInput,
    menu,
    badge,
    textInput,
    segmented,
    select,
    slider,
    fillSlider,
    tooltip,
    colorInput,
    pager,
    spinner,
    switchState,
    emptyState,
    modal,
    setBadgeTone,
    setSwitchVariant,
    setEmptyVariant,
    setModalLayer,
    setButtonTone,
    setButtonSize,
    setSegmentedVariant,
    setTooltipPlacement,
  }
}
