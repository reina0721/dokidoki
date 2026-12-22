import { useState, type ReactNode } from 'react'

export interface SpoilerProps {
  readonly tone?: 'dark' | 'accent'
  readonly title?: string
  readonly defaultRevealed?: boolean
  readonly testId?: string
  readonly children: ReactNode
}

/**
 * Moegirl / KIRAKIRA `Spoiler.vue`-inspired inline spoiler mask:
 * - Reveals smoothly on pointer hover, keyboard focus, or touch/click toggle (`Enter` / `Space`).
 * - Fully preserves nested `<ruby><rt>` furigana annotations.
 */
export function Spoiler({
  tone = 'dark',
  title = '你知道得太多了',
  defaultRevealed = false,
  testId,
  children,
}: SpoilerProps) {
  const [revealed, setRevealed] = useState(defaultRevealed)

  return (
    <span
      role="button"
      tabIndex={0}
      title={revealed ? undefined : title}
      aria-expanded={revealed}
      data-revealed={revealed ? 'true' : 'false'}
      data-testid={testId}
      className={['dkf-spoiler', tone === 'accent' ? 'dkf-spoiler--accent' : null]
        .filter(Boolean)
        .join(' ')}
      onClick={() => setRevealed(prev => !prev)}
      onKeyDown={e => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault()
          setRevealed(prev => !prev)
        }
      }}
    >
      {children}
    </span>
  )
}
