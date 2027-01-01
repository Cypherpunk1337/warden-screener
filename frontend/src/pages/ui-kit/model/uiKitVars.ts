export type VarKind = 'color' | 'length' | 'text' | 'number'

export interface VarDescriptor {
  name: string
  label: string
  kind: VarKind
  fallback: string
  min?: number
  max?: number
  step?: number
}

export interface VarGroup {
  key: string
  title: string
  vars: readonly VarDescriptor[]
}

export const TOKEN_GROUPS: readonly VarGroup[] = [
  {
    key: 'surfaces',
    title: 'Поверхности',
    vars: [
      { name: '--app-bg', label: 'bg', kind: 'color', fallback: '#0a0a0b' },
      { name: '--app-bg-soft', label: 'bg-soft', kind: 'color', fallback: '#141414' },
      { name: '--app-surface', label: 'surface', kind: 'color', fallback: 'rgba(22, 22, 24, 0.94)' },
      { name: '--app-surface-strong', label: 'surface-strong', kind: 'color', fallback: 'rgba(38, 38, 42, 0.95)' },
      { name: '--app-border', label: 'border', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
    ],
  },
  {
    key: 'content',
    title: 'Текст и акценты',
    vars: [
      { name: '--app-text', label: 'text', kind: 'color', fallback: '#d2d2d8' },
      { name: '--app-muted', label: 'muted', kind: 'color', fallback: '#82828a' },
      { name: '--app-accent', label: 'accent', kind: 'color', fallback: '#f59e0b' },
      { name: '--app-accent-strong', label: 'accent-strong', kind: 'color', fallback: '#fbbf24' },
      { name: '--app-success', label: 'success', kind: 'color', fallback: '#22c58a' },
      { name: '--app-danger', label: 'danger', kind: 'color', fallback: '#ef5350' },
    ],
  },
  {
    key: 'metrics',
    title: 'Метрики карточек',
    vars: [
      { name: '--app-metric-natr', label: 'natr', kind: 'color', fallback: '#62a6cf' },
      { name: '--app-metric-natr1m30', label: 'natr1m30', kind: 'color', fallback: '#8090d8' },
      { name: '--app-metric-natr5m14', label: 'natr5m14', kind: 'color', fallback: '#5fb5a6' },
      { name: '--app-metric-range', label: 'range', kind: 'color', fallback: '#93b86a' },
      { name: '--app-metric-correlation', label: 'correlation', kind: 'color', fallback: '#ab8ad0' },
      { name: '--app-metric-trades', label: 'trades', kind: 'color', fallback: '#c9a06a' },
      { name: '--app-metric-volume', label: 'volume', kind: 'color', fallback: '#cc8b74' },
    ],
  },
  {
    key: 'shape',
    title: 'Скругления и тени',
    vars: [
      { name: '--app-radius-sm', label: 'radius-sm', kind: 'length', fallback: '2px', min: 0, max: 24 },
      { name: '--app-radius-md', label: 'radius-md', kind: 'length', fallback: '4px', min: 0, max: 24 },
      { name: '--app-radius-lg', label: 'radius-lg', kind: 'length', fallback: '6px', min: 0, max: 32 },
      { name: '--app-shadow-soft', label: 'shadow-soft', kind: 'text', fallback: '0 2px 8px rgb(0 0 0 / 35%)' },
      { name: '--app-shadow-hard', label: 'shadow-hard', kind: 'text', fallback: '0 4px 16px rgb(0 0 0 / 50%)' },
    ],
  },
  {
    key: 'type',
    title: 'Шрифты',
    vars: [
      { name: '--app-font-terminal', label: 'font-terminal', kind: 'text', fallback: "'Manrope Variable', 'Manrope', var(--app-font-family)" },
      { name: '--app-font-family', label: 'font-family', kind: 'text', fallback: '-apple-system, BlinkMacSystemFont, sans-serif' },
      { name: '--app-font-mono', label: 'font-mono', kind: 'text', fallback: "'SFMono-Regular', Consolas, monospace" },
    ],
  },
]

export interface ComponentStyleGroup {
  key: string
  selector: string
  teleported: boolean
  vars: readonly VarDescriptor[]
}

export const ICON_BUTTON_VARS: ComponentStyleGroup = {
  key: 'iconButton',
  selector: '.ui-term-icon-button',
  teleported: false,
  vars: [
    { name: '--ui-term-icon-button-radius', label: 'radius', kind: 'length', fallback: '6px', min: 0, max: 20 },
    { name: '--ui-term-icon-button-color', label: 'color', kind: 'color', fallback: '#82828a' },
    { name: '--ui-term-icon-button-color-hover', label: 'color-hover', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-icon-button-color-active', label: 'color-active', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-icon-button-bg', label: 'bg', kind: 'color', fallback: 'rgba(0, 0, 0, 0)' },
    { name: '--ui-term-icon-button-bg-hover', label: 'bg-hover', kind: 'color', fallback: 'rgba(38, 38, 42, 0.95)' },
  ],
}

export const BADGE_VARS: ComponentStyleGroup = {
  key: 'badge',
  selector: '.ui-term-badge',
  teleported: false,
  vars: [
    { name: '--ui-term-badge-radius', label: 'radius', kind: 'length', fallback: '2px', min: 0, max: 20 },
    { name: '--ui-term-badge-padding-x', label: 'padding-x', kind: 'length', fallback: '4px', min: 0, max: 20 },
    { name: '--ui-term-badge-font-size', label: 'font-size', kind: 'length', fallback: '9px', min: 7, max: 20 },
    { name: '--ui-term-badge-line-height', label: 'line-height', kind: 'length', fallback: '14px', min: 10, max: 32 },
    { name: '--ui-term-badge-color', label: 'color', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-badge-bg', label: 'bg', kind: 'color', fallback: 'rgba(0, 0, 0, 0)' },
    { name: '--ui-term-badge-letter-spacing', label: 'letter-spacing', kind: 'text', fallback: 'normal' },
    { name: '--ui-term-badge-text-transform', label: 'text-transform', kind: 'text', fallback: 'none' },
  ],
}

export const SWITCH_VARS: ComponentStyleGroup = {
  key: 'switch',
  selector: '.ui-term-switch',
  teleported: false,
  vars: [
    { name: '--ui-term-switch-radius', label: 'radius', kind: 'length', fallback: '6px', min: 0, max: 20 },
    { name: '--ui-term-switch-gap', label: 'gap', kind: 'length', fallback: '10px', min: 0, max: 32 },
    { name: '--ui-term-switch-box-size', label: 'box-size', kind: 'length', fallback: '16px', min: 10, max: 28 },
    { name: '--ui-term-switch-label-size', label: 'label-size', kind: 'length', fallback: '13px', min: 9, max: 20 },
    { name: '--ui-term-switch-hint-size', label: 'hint-size', kind: 'length', fallback: '12px', min: 9, max: 20 },
    { name: '--ui-term-switch-accent', label: 'accent', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-switch-label-color', label: 'label-color', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-switch-hint-color', label: 'hint-color', kind: 'color', fallback: '#82828a' },
    { name: '--ui-term-switch-bg-hover', label: 'bg-hover', kind: 'color', fallback: 'rgba(255, 255, 255, 0.04)' },
    { name: '--ui-term-switch-padding', label: 'padding', kind: 'text', fallback: '8px 10px' },
  ],
}

export const EMPTY_STATE_VARS: ComponentStyleGroup = {
  key: 'emptyState',
  selector: '.ui-term-empty-state',
  teleported: false,
  vars: [
    { name: '--ui-term-empty-state-radius', label: 'radius', kind: 'length', fallback: '12px', min: 0, max: 32 },
    { name: '--ui-term-empty-state-gap', label: 'gap', kind: 'length', fallback: '6px', min: 0, max: 32 },
    { name: '--ui-term-empty-state-title-size', label: 'title-size', kind: 'length', fallback: '14px', min: 10, max: 28 },
    { name: '--ui-term-empty-state-hint-size', label: 'hint-size', kind: 'length', fallback: '12px', min: 9, max: 20 },
    { name: '--ui-term-empty-state-title-weight', label: 'title-weight', kind: 'number', fallback: '600', min: 400, max: 800, step: 100 },
    { name: '--ui-term-empty-state-title-color', label: 'title-color', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-empty-state-hint-color', label: 'hint-color', kind: 'color', fallback: '#82828a' },
    { name: '--ui-term-empty-state-bg', label: 'bg', kind: 'color', fallback: 'rgba(22, 22, 24, 0.94)' },
    { name: '--ui-term-empty-state-border-color', label: 'border-color', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
    { name: '--ui-term-empty-state-padding', label: 'padding', kind: 'text', fallback: '24px 16px' },
  ],
}

export const MODAL_VARS: ComponentStyleGroup = {
  key: 'modal',
  selector: '.ui-term-modal',
  teleported: true,
  vars: [
    { name: '--ui-term-modal-radius', label: 'radius', kind: 'length', fallback: '12px', min: 0, max: 32 },
    { name: '--ui-term-modal-backdrop-blur', label: 'backdrop-blur', kind: 'length', fallback: '2px', min: 0, max: 16 },
    { name: '--ui-term-modal-title-size', label: 'title-size', kind: 'length', fallback: '15px', min: 11, max: 28 },
    { name: '--ui-term-modal-title-weight', label: 'title-weight', kind: 'number', fallback: '600', min: 400, max: 800, step: 100 },
    { name: '--ui-term-modal-bg', label: 'bg', kind: 'color', fallback: 'rgba(22, 22, 24, 0.94)' },
    { name: '--ui-term-modal-border-color', label: 'border-color', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
    { name: '--ui-term-modal-title-color', label: 'title-color', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-modal-backdrop', label: 'backdrop', kind: 'color', fallback: 'rgba(10, 10, 11, 0.7)' },
    { name: '--ui-term-modal-head-padding', label: 'head-padding', kind: 'text', fallback: '14px 18px' },
    { name: '--ui-term-modal-body-padding', label: 'body-padding', kind: 'text', fallback: '18px' },
  ],
}

export const BUTTON_VARS: ComponentStyleGroup = {
  key: 'button',
  selector: '.ui-term-button',
  teleported: false,
  vars: [
    { name: '--ui-term-button-radius', label: 'radius', kind: 'length', fallback: '4px', min: 0, max: 24 },
    { name: '--ui-term-button-font-size', label: 'font-size', kind: 'length', fallback: '13px', min: 9, max: 20 },
    { name: '--ui-term-button-font-weight', label: 'font-weight', kind: 'number', fallback: '500', min: 400, max: 800, step: 100 },
    { name: '--ui-term-button-color', label: 'color', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-button-text-color', label: 'text-color', kind: 'color', fallback: '#0a0a0b' },
    { name: '--ui-term-button-border-color', label: 'border-color', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
    { name: '--ui-term-button-bg-hover', label: 'bg-hover', kind: 'color', fallback: 'rgba(255, 255, 255, 0.06)' },
    { name: '--ui-term-button-padding', label: 'padding', kind: 'text', fallback: '7px 14px' },
  ],
}

export const NUMBER_INPUT_VARS: ComponentStyleGroup = {
  key: 'numberInput',
  selector: '.ui-term-number-input',
  teleported: false,
  vars: [
    { name: '--ui-term-number-input-height', label: 'height', kind: 'length', fallback: '24px', min: 16, max: 48 },
    { name: '--ui-term-number-input-radius', label: 'radius', kind: 'length', fallback: '2px', min: 0, max: 20 },
    { name: '--ui-term-number-input-font-size', label: 'font-size', kind: 'length', fallback: '11px', min: 9, max: 20 },
    { name: '--ui-term-number-input-bg', label: 'bg', kind: 'color', fallback: 'rgba(22, 22, 24, 0.94)' },
    { name: '--ui-term-number-input-color', label: 'color', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-number-input-border-color', label: 'border-color', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
    { name: '--ui-term-number-input-border-focus', label: 'border-focus', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-number-input-padding', label: 'padding', kind: 'text', fallback: '0 6px' },
  ],
}

export const MENU_VARS: ComponentStyleGroup = {
  key: 'menu',
  selector: '.ui-term-popover',
  teleported: true,
  vars: [
    { name: '--ui-term-popover-radius', label: 'popover radius', kind: 'length', fallback: '8px', min: 0, max: 24 },
    { name: '--ui-term-popover-gap', label: 'popover gap', kind: 'length', fallback: '2px', min: 0, max: 16 },
    { name: '--ui-term-popover-bg', label: 'popover bg', kind: 'color', fallback: 'rgba(22, 22, 24, 0.94)' },
    { name: '--ui-term-popover-border-color', label: 'popover border', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
    { name: '--ui-term-popover-padding', label: 'popover padding', kind: 'text', fallback: '6px' },
    { name: '--ui-term-menu-item-radius', label: 'item radius', kind: 'length', fallback: '6px', min: 0, max: 20 },
    { name: '--ui-term-menu-item-gap', label: 'item gap', kind: 'length', fallback: '10px', min: 0, max: 24 },
    { name: '--ui-term-menu-item-font-size', label: 'item font-size', kind: 'length', fallback: '13px', min: 9, max: 20 },
    { name: '--ui-term-menu-item-color', label: 'item color', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-menu-item-color-active', label: 'item active', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-menu-item-bg-hover', label: 'item hover', kind: 'color', fallback: 'rgba(255, 255, 255, 0.06)' },
    { name: '--ui-term-menu-item-padding', label: 'item padding', kind: 'text', fallback: '6px 10px' },
  ],
}

export const TOOLTIP_VARS: ComponentStyleGroup = {
  key: 'tooltip',
  selector: '.ui-term-tooltip',
  teleported: false,
  vars: [
    { name: '--ui-term-tooltip-radius', label: 'radius', kind: 'length', fallback: '2px', min: 0, max: 20 },
    { name: '--ui-term-tooltip-font-size', label: 'font-size', kind: 'length', fallback: '11px', min: 9, max: 18 },
    { name: '--ui-term-tooltip-max-width', label: 'max-width', kind: 'length', fallback: '240px', min: 120, max: 480 },
    { name: '--ui-term-tooltip-bg', label: 'bg', kind: 'color', fallback: 'rgba(38, 38, 42, 0.95)' },
    { name: '--ui-term-tooltip-color', label: 'color', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-tooltip-border-color', label: 'border-color', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
    { name: '--ui-term-tooltip-padding', label: 'padding', kind: 'text', fallback: '4px 8px' },
  ],
}

export const SLIDER_VARS: ComponentStyleGroup = {
  key: 'slider',
  selector: '.ui-term-slider',
  teleported: false,
  vars: [
    { name: '--ui-term-slider-gap', label: 'gap', kind: 'length', fallback: '8px', min: 0, max: 24 },
    { name: '--ui-term-slider-value-width', label: 'value-width', kind: 'length', fallback: '34px', min: 0, max: 80 },
    { name: '--ui-term-slider-value-size', label: 'value-size', kind: 'length', fallback: '11px', min: 9, max: 18 },
    { name: '--ui-term-slider-accent', label: 'accent', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-slider-value-color', label: 'value-color', kind: 'color', fallback: '#82828a' },
  ],
}

export const FILL_SLIDER_VARS: ComponentStyleGroup = {
  key: 'fillSlider',
  selector: '.ui-term-fill-slider',
  teleported: false,
  vars: [
    { name: '--ui-term-fill-slider-height', label: 'height', kind: 'length', fallback: '28px', min: 18, max: 48 },
    { name: '--ui-term-fill-slider-radius', label: 'radius', kind: 'length', fallback: '2px', min: 0, max: 20 },
    { name: '--ui-term-fill-slider-font-size', label: 'font-size', kind: 'length', fallback: '12px', min: 9, max: 18 },
    { name: '--ui-term-fill-slider-bar', label: 'bar', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-fill-slider-bg', label: 'bg', kind: 'color', fallback: 'rgba(18, 18, 20, 0.94)' },
    { name: '--ui-term-fill-slider-border-color', label: 'border-color', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
    { name: '--ui-term-fill-slider-label-color', label: 'label-color', kind: 'color', fallback: '#82828a' },
    { name: '--ui-term-fill-slider-value-color', label: 'value-color', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-fill-slider-padding', label: 'padding', kind: 'text', fallback: '0 8px' },
  ],
}

export const SEGMENTED_VARS: ComponentStyleGroup = {
  key: 'segmented',
  selector: '.ui-term-segmented',
  teleported: false,
  vars: [
    { name: '--ui-term-segmented-radius', label: 'radius', kind: 'length', fallback: '2px', min: 0, max: 20 },
    { name: '--ui-term-segmented-gap', label: 'gap', kind: 'length', fallback: '2px', min: 0, max: 16 },
    { name: '--ui-term-segmented-font-size', label: 'font-size', kind: 'length', fallback: '11px', min: 9, max: 18 },
    { name: '--ui-term-segmented-font-weight', label: 'font-weight', kind: 'number', fallback: '400', min: 400, max: 800, step: 100 },
    { name: '--ui-term-segmented-color', label: 'color', kind: 'color', fallback: '#82828a' },
    { name: '--ui-term-segmented-color-hover', label: 'color-hover', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-segmented-color-active', label: 'color-active', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-segmented-bg-active', label: 'bg-active', kind: 'color', fallback: 'rgba(0, 0, 0, 0)' },
    { name: '--ui-term-segmented-border-color', label: 'border-color', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
    { name: '--ui-term-segmented-padding', label: 'padding', kind: 'text', fallback: '3px 10px' },
  ],
}

export const SELECT_VARS: ComponentStyleGroup = {
  key: 'select',
  selector: '.ui-term-select',
  teleported: false,
  vars: [
    { name: '--ui-term-select-height', label: 'height', kind: 'length', fallback: '24px', min: 18, max: 48 },
    { name: '--ui-term-select-radius', label: 'radius', kind: 'length', fallback: '2px', min: 0, max: 20 },
    { name: '--ui-term-select-font-size', label: 'font-size', kind: 'length', fallback: '12px', min: 9, max: 20 },
    { name: '--ui-term-select-bg', label: 'bg', kind: 'color', fallback: 'rgba(22, 22, 24, 0.94)' },
    { name: '--ui-term-select-bg-hover', label: 'bg-hover', kind: 'color', fallback: 'rgba(38, 38, 42, 0.95)' },
    { name: '--ui-term-select-color', label: 'color', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-select-border-color', label: 'border-color', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
    { name: '--ui-term-select-border-focus', label: 'border-focus', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-select-padding', label: 'padding', kind: 'text', fallback: '0 6px 0 8px' },
  ],
}

export const TEXT_INPUT_VARS: ComponentStyleGroup = {
  key: 'textInput',
  selector: '.ui-term-text-input',
  teleported: false,
  vars: [
    { name: '--ui-term-text-input-height', label: 'height', kind: 'length', fallback: '24px', min: 18, max: 48 },
    { name: '--ui-term-text-input-radius', label: 'radius', kind: 'length', fallback: '2px', min: 0, max: 20 },
    { name: '--ui-term-text-input-font-size', label: 'font-size', kind: 'length', fallback: '12px', min: 9, max: 20 },
    { name: '--ui-term-text-input-bg', label: 'bg', kind: 'color', fallback: 'rgba(22, 22, 24, 0.94)' },
    { name: '--ui-term-text-input-color', label: 'color', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-text-input-border-color', label: 'border-color', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
    { name: '--ui-term-text-input-border-focus', label: 'border-focus', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-text-input-padding', label: 'padding', kind: 'text', fallback: '0 8px' },
  ],
}

export const COLOR_INPUT_VARS: ComponentStyleGroup = {
  key: 'colorInput',
  selector: '.ui-term-color-input',
  teleported: false,
  vars: [
    { name: '--ui-term-color-input-width', label: 'width', kind: 'length', fallback: '26px', min: 16, max: 64 },
    { name: '--ui-term-color-input-height', label: 'height', kind: 'length', fallback: '20px', min: 14, max: 48 },
    { name: '--ui-term-color-input-radius', label: 'radius', kind: 'length', fallback: '2px', min: 0, max: 16 },
    { name: '--ui-term-color-input-border-color', label: 'border-color', kind: 'color', fallback: 'rgba(255, 255, 255, 0.08)' },
  ],
}

export const PAGER_VARS: ComponentStyleGroup = {
  key: 'pager',
  selector: '.ui-term-pager',
  teleported: false,
  vars: [
    { name: '--ui-term-pager-button-size', label: 'button-size', kind: 'length', fallback: '22px', min: 16, max: 40 },
    { name: '--ui-term-pager-icon-size', label: 'icon-size', kind: 'length', fallback: '14px', min: 8, max: 24 },
    { name: '--ui-term-pager-radius', label: 'radius', kind: 'length', fallback: '6px', min: 0, max: 20 },
    { name: '--ui-term-pager-gap', label: 'gap', kind: 'length', fallback: '6px', min: 0, max: 24 },
    { name: '--ui-term-pager-label-width', label: 'label-width', kind: 'length', fallback: '48px', min: 0, max: 120 },
    { name: '--ui-term-pager-font-size', label: 'font-size', kind: 'length', fallback: '11px', min: 9, max: 18 },
    { name: '--ui-term-pager-color', label: 'color', kind: 'color', fallback: '#82828a' },
    { name: '--ui-term-pager-color-hover', label: 'color-hover', kind: 'color', fallback: '#d2d2d8' },
    { name: '--ui-term-pager-label-color', label: 'label-color', kind: 'color', fallback: '#d2d2d8' },
  ],
}

export const SPINNER_VARS: ComponentStyleGroup = {
  key: 'spinner',
  selector: '.ui-term-spinner',
  teleported: false,
  vars: [
    { name: '--ui-term-spinner-gap', label: 'gap', kind: 'length', fallback: '8px', min: 0, max: 24 },
    { name: '--ui-term-spinner-font-size', label: 'font-size', kind: 'length', fallback: '11px', min: 9, max: 20 },
    { name: '--ui-term-spinner-accent', label: 'accent', kind: 'color', fallback: '#f59e0b' },
    { name: '--ui-term-spinner-color', label: 'color', kind: 'color', fallback: '#82828a' },
  ],
}

export const COMPONENT_GROUPS: readonly ComponentStyleGroup[] = [
  ICON_BUTTON_VARS,
  BUTTON_VARS,
  BADGE_VARS,
  SWITCH_VARS,
  SEGMENTED_VARS,
  NUMBER_INPUT_VARS,
  TEXT_INPUT_VARS,
  COLOR_INPUT_VARS,
  SELECT_VARS,
  SLIDER_VARS,
  FILL_SLIDER_VARS,
  MENU_VARS,
  TOOLTIP_VARS,
  PAGER_VARS,
  SPINNER_VARS,
  EMPTY_STATE_VARS,
  MODAL_VARS,
]
