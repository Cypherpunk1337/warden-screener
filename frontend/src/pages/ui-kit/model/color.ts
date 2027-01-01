export interface ParsedColor {
  hex: string
  alpha: number
}

const HEX_SHORT = /^#([0-9a-f])([0-9a-f])([0-9a-f])$/i
const HEX_LONG = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i
const RGB_FN = /^rgba?\(\s*([\d.]+)[\s,]+([\d.]+)[\s,]+([\d.]+)(?:[\s,/]+([\d.]+%?))?\s*\)$/i

const toHexPart = (value: number): string =>
  Math.max(0, Math.min(255, Math.round(value))).toString(16).padStart(2, '0')

export const parseColor = (value: string): ParsedColor => {
  const input = value.trim()

  const short = HEX_SHORT.exec(input)
  if (short) return { hex: `#${short[1]}${short[1]}${short[2]}${short[2]}${short[3]}${short[3]}`, alpha: 1 }

  const long = HEX_LONG.exec(input)
  if (long) return { hex: input.toLowerCase(), alpha: 1 }

  const rgb = RGB_FN.exec(input)
  if (rgb) {
    const raw = rgb[4]
    const alpha = raw === undefined
      ? 1
      : raw.endsWith('%') ? Number.parseFloat(raw) / 100 : Number.parseFloat(raw)
    return {
      hex: `#${toHexPart(Number(rgb[1]))}${toHexPart(Number(rgb[2]))}${toHexPart(Number(rgb[3]))}`,
      alpha: Number.isFinite(alpha) ? alpha : 1,
    }
  }

  return { hex: '#000000', alpha: 1 }
}

export const formatColor = ({ hex, alpha }: ParsedColor): string => {
  if (alpha >= 1) return hex
  const long = HEX_LONG.exec(hex)
  if (!long) return hex
  const parts = [long[1], long[2], long[3]].map((part) => Number.parseInt(part, 16))
  return `rgba(${parts[0]}, ${parts[1]}, ${parts[2]}, ${Number(alpha.toFixed(2))})`
}

export const isColorParsable = (value: string): boolean => {
  const input = value.trim()
  return HEX_SHORT.test(input) || HEX_LONG.test(input) || RGB_FN.test(input)
}
