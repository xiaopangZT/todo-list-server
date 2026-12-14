import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react'

/** Root font sizes in percent of the browser's default; every size in the CSS is in rem, so these scale everything. */
export const FONT_STEPS = [87.5, 100, 112.5, 125, 137.5, 150] as const
const DEFAULT_STEP = 1
const KEY = 'todolist.fontStep'

function readSaved(): number {
  try {
    const n = Number(localStorage.getItem(KEY))
    if (Number.isInteger(n) && n >= 0 && n < FONT_STEPS.length && localStorage.getItem(KEY) !== null) return n
  } catch {
    // storage may be blocked; fall back to the default
  }
  return DEFAULT_STEP
}

function apply(step: number) {
  document.documentElement.style.fontSize = `${FONT_STEPS[step]}%`
}

/** Call once before the first render so the saved size is in place before anything is painted. */
export function applySavedFontSize() {
  apply(readSaved())
}

interface FontSizeState {
  step: number
  percent: number
  canShrink: boolean
  canGrow: boolean
  shrink: () => void
  grow: () => void
  reset: () => void
}

const Ctx = createContext<FontSizeState | null>(null)

export function FontSizeProvider({ children }: { children: ReactNode }) {
  const [step, setStep] = useState(readSaved)
  const set = useCallback((next: number) => {
    const clamped = Math.min(FONT_STEPS.length - 1, Math.max(0, next))
    setStep(clamped)
    apply(clamped)
    try {
      localStorage.setItem(KEY, String(clamped))
    } catch {
      // not persisted, still applied for this visit
    }
  }, [])
  const value = useMemo<FontSizeState>(
    () => ({
      step,
      percent: FONT_STEPS[step],
      canShrink: step > 0,
      canGrow: step < FONT_STEPS.length - 1,
      shrink: () => set(step - 1),
      grow: () => set(step + 1),
      reset: () => set(DEFAULT_STEP),
    }),
    [step, set],
  )
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}

export function useFontSize(): FontSizeState {
  const ctx = useContext(Ctx)
  if (!ctx) throw new Error('useFontSize must be used inside <FontSizeProvider>')
  return ctx
}

/** The stepper in the header: smaller, current size (click to reset), larger. */
export function FontSizeControl() {
  const { percent, canShrink, canGrow, shrink, grow, reset } = useFontSize()
  return (
    <div className="fs" role="group" aria-label="字号">
      <button type="button" className="btn fs-step" onClick={shrink} disabled={!canShrink} aria-label="减小字号" title="减小字号">
        A−
      </button>
      <button type="button" className="btn fs-value" onClick={reset} aria-label={`当前字号 ${percent}%，点击恢复默认`} title="恢复默认字号">
        {percent}%
      </button>
      <button type="button" className="btn fs-step" onClick={grow} disabled={!canGrow} aria-label="增大字号" title="增大字号">
        A+
      </button>
    </div>
  )
}
