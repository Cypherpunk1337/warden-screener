export const SETUP_MIN_TOUCHES = 2

export const isSetupLevel = (breakout: boolean, touchCount: number): boolean =>
  !breakout && touchCount >= SETUP_MIN_TOUCHES
