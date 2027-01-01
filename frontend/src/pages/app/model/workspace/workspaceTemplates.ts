import { newId, WORKSPACE_GRID_COLUMNS, type WidgetInstance } from '../useWorkspaces'

export interface WorkspaceTemplate {
  id: string
  label: string
  description: string
  build: (rows?: number) => WidgetInstance[]
}

export const TEMPLATE_DEFAULT_ROWS = 24
const MIN_ROWS = 12
const MAX_ROWS = 48
const LIST_WIDTH = 12

const normalizeRows = (rows: number): number => {
  if (!Number.isFinite(rows)) return TEMPLATE_DEFAULT_ROWS
  const even = Math.round(rows / 2) * 2
  return Math.min(MAX_ROWS, Math.max(MIN_ROWS, even))
}

const makeWidget = (
  widget: Omit<WidgetInstance, 'id' | 'config' | 'linkedTo'> & {
    config?: Record<string, unknown>
    linkedTo?: string | null
  },
): WidgetInstance => ({
  id: newId(),
  config: {},
  linkedTo: null,
  ...widget,
})

const buildSymbolListWithCharts = (rows = TEMPLATE_DEFAULT_ROWS): WidgetInstance[] => {
  const fullHeight = normalizeRows(rows)
  const halfHeight = fullHeight / 2
  const list = makeWidget({ type: 'symbol_list', x: 0, y: 0, w: LIST_WIDTH, h: fullHeight })
  const chartWidth = (WORKSPACE_GRID_COLUMNS - LIST_WIDTH) / 2
  const timeframes = ['1m', '15m', '1h', '4h']
  const charts = timeframes.map((timeframe, index) =>
    makeWidget({
      type: 'chart',
      x: LIST_WIDTH + (index % 2) * chartWidth,
      y: index < 2 ? 0 : halfHeight,
      w: chartWidth,
      h: halfHeight,
      config: { timeframe },
      linkedTo: list.id,
    }),
  )
  return [list, ...charts]
}

const buildSymbolListChartOrderBook = (rows = TEMPLATE_DEFAULT_ROWS): WidgetInstance[] => {
  const fullHeight = normalizeRows(rows)
  const list = makeWidget({ type: 'symbol_list', x: 0, y: 0, w: LIST_WIDTH, h: fullHeight })
  const orderBookWidth = 10
  const chartWidth = WORKSPACE_GRID_COLUMNS - LIST_WIDTH - orderBookWidth
  const chart = makeWidget({
    type: 'chart',
    x: LIST_WIDTH,
    y: 0,
    w: chartWidth,
    h: fullHeight,
    config: { timeframe: '1m' },
    linkedTo: list.id,
  })
  const orderBook = makeWidget({
    type: 'order_book',
    x: LIST_WIDTH + chartWidth,
    y: 0,
    w: orderBookWidth,
    h: fullHeight,
    config: { baseAsset: 'BTC', exchange: 'binance_futures' },
    linkedTo: list.id,
  })
  return [list, chart, orderBook]
}

export const WORKSPACE_TEMPLATES: WorkspaceTemplate[] = [
  {
    id: 'empty',
    label: 'Пустое',
    description: 'Чистое пространство — виджеты добавите сами.',
    build: () => [],
  },
  {
    id: 'list_with_charts',
    label: 'Список + 4 графика',
    description: 'Список монет и четыре графика (1м, 15м, 1ч, 4ч), привязанные к списку.',
    build: buildSymbolListWithCharts,
  },
  {
    id: 'list_chart_order_book',
    label: 'Список + график + стакан',
    description: 'Список монет, минутный график и стакан, привязанные к списку.',
    build: buildSymbolListChartOrderBook,
  },
]
